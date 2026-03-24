package migrator

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tungle/logical_bucket/cloud_provider"
)

type (
	CloudClient    = cloud_provider.CloudClient
	ObjectResult   = cloud_provider.ObjectResult
	PutResult      = cloud_provider.PutResult
	ObjectInfo     = cloud_provider.ObjectInfo
	ObjectMetadata = cloud_provider.ObjectMetadata
)

// Migrator handles bucket migration operations
type Migrator struct {
	config *Config

	sourceClient CloudClient
	destClient   CloudClient

	progress *Progress
	stats    *MigrationStats
}

// MigrationResult represents the outcome of a migration
type MigrationResult struct {
	TotalObjects   int64
	CopiedObjects  int64
	SkippedObjects int64
	FailedObjects  int64
	TotalBytes     int64
	CopiedBytes    int64
	Duration       time.Duration
	Failures       []ObjectFailure
}

// ObjectFailure represents a failed object copy
type ObjectFailure struct {
	Key   string
	Error string
}

// Progress tracks migration progress
type Progress struct {
	mu sync.RWMutex

	LastProcessedKey string            `json:"last_processed_key"`
	ProcessedObjects int64             `json:"processed_objects"`
	CopiedBytes      int64             `json:"copied_bytes"`
	Checkpoints      map[string]string `json:"checkpoints"`
}

// MigrationStats tracks real-time statistics
type MigrationStats struct {
	totalObjects   atomic.Int64
	copiedObjects  atomic.Int64
	skippedObjects atomic.Int64
	failedObjects  atomic.Int64
	totalBytes     atomic.Int64
	copiedBytes    atomic.Int64

	failures   []ObjectFailure
	failuresMu sync.Mutex
}

func NewMigrator(config *Config) (*Migrator, error) {
	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config.SourceProviderConfig, config.DestProviderConfig})

	// Create source client
	sourceClient, err := manager.GetClient(config.SourceProviderConfig.Provider)
	if err != nil {
		return nil, fmt.Errorf("failed to create source client: %w", err)
	}

	// Create destination client
	destClient, err := manager.GetClient(config.DestProviderConfig.Provider)
	if err != nil {
		return nil, fmt.Errorf("failed to create dest client: %w", err)
	}

	// Load or create progress
	progress, err := loadProgress(config.ProgressFile)
	if err != nil {
		log.Printf("Could not load progress file, starting fresh: %v", err)
		progress = &Progress{
			Checkpoints: make(map[string]string),
		}
	}

	return &Migrator{
		config:       config,
		sourceClient: sourceClient,
		destClient:   destClient,
		progress:     progress,
		stats:        &MigrationStats{},
	}, nil
}

// Copy performs initial bulk copy
func (m *Migrator) Copy(ctx context.Context) (*MigrationResult, error) {
	log.Println("Starting copy phase...")
	startTime := time.Now()

	// Create worker pool
	objectsChan := make(chan *ObjectInfo, m.config.Workers*2)
	// errChan := make(chan error, m.config.Workers)

	// Start workers
	var wg sync.WaitGroup
	for i := 0; i < m.config.Workers; i++ {
		wg.Add(1)
		go m.copyWorker(ctx, i, objectsChan, &wg)
	}

	// Start progress reporter
	stopProgress := make(chan bool)
	go m.reportProgress(stopProgress)

	// List and enqueue objects
	marker := m.progress.LastProcessedKey
	for {
		res, err := m.sourceClient.ListObjects(
			ctx,
			m.config.SourceBucket,
			m.config.Prefix,
			marker,
			m.config.BatchSize,
		)
		if err != nil {
			close(objectsChan)
			return nil, fmt.Errorf("failed to list objects: %w", err)
		}

		// Enqueue objects
		for _, obj := range res.Objects {
			m.stats.totalObjects.Add(1)
			m.stats.totalBytes.Add(obj.Size)
			objectsChan <- &obj
		}

		if res.NextMarker == "" {
			break
		}
		marker = res.NextMarker

		// Save checkpoint
		m.saveCheckpoint(marker)
	}

	// Close objects channel and wait for workers
	close(objectsChan)
	wg.Wait()

	// Stop progress reporter
	stopProgress <- true

	// Collect results
	duration := time.Since(startTime)
	result := &MigrationResult{
		TotalObjects:   m.stats.totalObjects.Load(),
		CopiedObjects:  m.stats.copiedObjects.Load(),
		SkippedObjects: m.stats.skippedObjects.Load(),
		FailedObjects:  m.stats.failedObjects.Load(),
		TotalBytes:     m.stats.totalBytes.Load(),
		CopiedBytes:    m.stats.copiedBytes.Load(),
		Duration:       duration,
		Failures:       m.stats.failures,
	}

	return result, nil
}

// Sync performs incremental sync of changed objects
func (m *Migrator) Sync(ctx context.Context) (*MigrationResult, error) {
	log.Println("Starting sync phase...")
	startTime := time.Now()

	// List objects from source
	sourceObjects := make(map[string]*ObjectInfo)
	marker := ""
	for {
		res, err := m.sourceClient.ListObjects(
			ctx,
			m.config.SourceBucket,
			m.config.Prefix,
			marker,
			m.config.BatchSize,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to list source objects: %w", err)
		}

		for _, obj := range res.Objects {
			sourceObjects[obj.Key] = &obj
		}

		if res.NextMarker == "" {
			break
		}
		marker = res.NextMarker
	}

	log.Printf("Found %d objects in source", len(sourceObjects))

	// List objects from destination
	destObjects := make(map[string]*ObjectInfo)
	marker = ""
	for {
		res, err := m.destClient.ListObjects(
			ctx,
			m.config.DestBucket,
			m.config.Prefix,
			marker,
			m.config.BatchSize,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to list dest objects: %w", err)
		}

		for _, obj := range res.Objects {
			destObjects[obj.Key] = &obj
		}

		if res.NextMarker == "" {
			break
		}
		marker = res.NextMarker
	}

	log.Printf("Found %d objects in destination", len(destObjects))

	// Find objects to sync (new or modified)
	objectsToSync := make([]*ObjectInfo, 0)
	for key, sourceObj := range sourceObjects {
		destObj, exists := destObjects[key]
		if !exists {
			// Object doesn't exist in destination
			objectsToSync = append(objectsToSync, sourceObj)
		} else if sourceObj.ContentMD5 != destObj.ContentMD5 {
			// Object has been modified
			objectsToSync = append(objectsToSync, sourceObj)
		}
	}

	log.Printf("Need to sync %d objects", len(objectsToSync))

	// Copy objects that need syncing
	objectsChan := make(chan *ObjectInfo, m.config.Workers*2)
	var wg sync.WaitGroup
	for i := 0; i < m.config.Workers; i++ {
		wg.Add(1)
		go m.copyWorker(ctx, i, objectsChan, &wg)
	}

	for _, obj := range objectsToSync {
		m.stats.totalObjects.Add(1)
		m.stats.totalBytes.Add(obj.Size)
		objectsChan <- obj
	}

	close(objectsChan)
	wg.Wait()

	duration := time.Since(startTime)
	result := &MigrationResult{
		TotalObjects:   m.stats.totalObjects.Load(),
		CopiedObjects:  m.stats.copiedObjects.Load(),
		SkippedObjects: m.stats.skippedObjects.Load(),
		FailedObjects:  m.stats.failedObjects.Load(),
		TotalBytes:     m.stats.totalBytes.Load(),
		CopiedBytes:    m.stats.copiedBytes.Load(),
		Duration:       duration,
		Failures:       m.stats.failures,
	}

	return result, nil
}

// copyWorker processes objects from the queue
func (m *Migrator) copyWorker(ctx context.Context, id int, objects <-chan *ObjectInfo, wg *sync.WaitGroup) {
	defer wg.Done()

	for obj := range objects {
		log.Printf("Worker %d: Starting to copy %s (%d bytes)", id, obj.Key, obj.Size)
		if err := m.copyObject(ctx, obj); err != nil {
			log.Printf("Worker %d: Failed to copy %s: %v", id, obj.Key, err)
			m.stats.failedObjects.Add(1)
			m.recordFailure(obj.Key, err.Error())
		} else {
			log.Printf("Worker %d: Successfully copied %s", id, obj.Key)
			m.stats.copiedObjects.Add(1)
			m.stats.copiedBytes.Add(obj.Size)
		}
	}
}

// copyObject copies a single object
func (m *Migrator) copyObject(ctx context.Context, obj *ObjectInfo) error {
	if m.config.DryRun {
		log.Printf("DRY RUN: Would copy %s (%d bytes)", obj.Key, obj.Size)
		return nil
	}

	// Use server-side copy if same provider
	if m.config.SourceProviderConfig.Provider == m.config.DestProviderConfig.Provider {
		return m.serverSideCopy(ctx, obj)
	}

	// Otherwise, download and upload
	return m.clientSideCopy(ctx, obj)
}

// serverSideCopy uses cloud provider's copy API
func (m *Migrator) serverSideCopy(ctx context.Context, obj *ObjectInfo) error {
	// TODO: Implement server-side copy using cloud provider APIs
	// AWS: CopyObject
	// Azure: Copy Blob
	// GCP: Compose/Rewrite
	return m.clientSideCopy(ctx, obj)
}

// clientSideCopy downloads and uploads
func (m *Migrator) clientSideCopy(ctx context.Context, obj *ObjectInfo) error {
	log.Printf("  Getting object %s from source...", obj.Key)
	// Get object from source
	result, err := m.sourceClient.GetObject(ctx, m.config.SourceBucket, obj.Key)
	if err != nil {
		return fmt.Errorf("failed to get object: %w", err)
	}
	defer result.Body.Close()

	log.Printf("  Reading object %s data...", obj.Key)
	// Read body into buffer to make it seekable (required for AWS SDK checksums)
	data, err := io.ReadAll(result.Body)
	if err != nil {
		return fmt.Errorf("failed to read object body: %w", err)
	}

	// Create a new reader from the buffered data
	reader := strings.NewReader(string(data))

	log.Printf("  Putting object %s to destination (%d bytes)...", obj.Key, len(data))
	// Put object to destination
	_, err = m.destClient.PutObject(
		ctx,
		m.config.DestBucket,
		obj.Key,
		reader,
		int64(len(data)),
		result.Metadata,
	)
	if err != nil {
		return fmt.Errorf("failed to put object: %w", err)
	}

	log.Printf("  Successfully copied object %s", obj.Key)
	return nil
}

// reportProgress periodically reports migration progress
func (m *Migrator) reportProgress(stop <-chan bool) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			total := m.stats.totalObjects.Load()
			copied := m.stats.copiedObjects.Load()
			failed := m.stats.failedObjects.Load()
			bytes := m.stats.copiedBytes.Load()

			percent := float64(0)
			if total > 0 {
				percent = float64(copied) / float64(total) * 100
			}

			log.Printf("Progress: %d/%d objects (%.1f%%), %s copied, %d failed",
				copied, total, percent, formatBytes(bytes), failed)

		case <-stop:
			return
		}
	}
}

// saveCheckpoint saves migration checkpoint
func (m *Migrator) saveCheckpoint(marker string) {
	m.progress.mu.Lock()
	m.progress.LastProcessedKey = marker
	m.progress.ProcessedObjects = m.stats.copiedObjects.Load()
	m.progress.CopiedBytes = m.stats.copiedBytes.Load()
	m.progress.mu.Unlock()

	// Save to file
	if err := saveProgress(m.config.ProgressFile, m.progress); err != nil {
		log.Printf("Failed to save progress: %v", err)
	}
}

func (m *Migrator) recordFailure(key, errMsg string) {
	m.stats.failuresMu.Lock()
	m.stats.failures = append(m.stats.failures, ObjectFailure{
		Key:   key,
		Error: errMsg,
	})
	m.stats.failuresMu.Unlock()
}

// Helper functions for progress persistence
func loadProgress(filename string) (*Progress, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var progress Progress
	if err := json.Unmarshal(data, &progress); err != nil {
		return nil, err
	}

	return &progress, nil
}

func saveProgress(filename string, progress *Progress) error {
	progress.mu.RLock()
	defer progress.mu.RUnlock()

	data, err := json.MarshalIndent(progress, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filename, data, 0644)
}
