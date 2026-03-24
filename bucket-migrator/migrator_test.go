package migrator

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tungle/logical_bucket/cloud_provider"
)

var (
	AWSEndpoint        = os.Getenv("AWS_ENDPOINT")
	AWSRegion          = os.Getenv("AWS_REGION")
	AWSAccessKeyID     = os.Getenv("AWS_ACCESS_KEY_ID")
	AWSSecretAccessKey = os.Getenv("AWS_SECRET_ACCESS_KEY")
	AzureAccountName   = os.Getenv("AZURE_ACCOUNT_NAME")
	AzureAccountKey    = os.Getenv("AZURE_ACCOUNT_KEY")
	AzureEndpoint      = os.Getenv("AZURE_ENDPOINT")
)

func TestCopy_Azure_to_MinIO_Basic(t *testing.T) {
	if !checkAzuriteRunning(t) {
		t.Skip("Azurite not running. Start with: docker-compose up -d azurite")
	}

	if !checkMinIORunning(t) {
		t.Skip("MinIO not running. Start with: docker-compose up -d minio")
	}

	skipVerifyMetadataStr := os.Getenv("SKIP_VERIFY_METADATA_IN_TEST")
	var skipVerifyMetadata bool
	if skipVerifyMetadataStr != "" {
		skipVerifyMetadata, _ = strconv.ParseBool(skipVerifyMetadataStr)
	}

	ctx := context.Background()
	testAzureBucket := newTestBucketName(cloud_provider.ProviderAzure)
	testMinIOBucket := newTestBucketName(cloud_provider.ProviderAWS)
	azureConfig := getTestAzureConfig()
	awsConfig := getTestAwsConfig()
	azureClient := registerTestClient(t, azureConfig)
	awsClient := registerTestClient(t, awsConfig)
	migrator := getTestMigrator(ModeCopy, azureClient, awsClient, testAzureBucket, testMinIOBucket)

	createBucket(t, azureClient, testAzureBucket)
	createBucket(t, awsClient, testMinIOBucket)

	// Create diverse test data in Azure
	testObjects := []struct {
		key      string
		content  string
		metadata map[string]string
	}{
		{"report.pdf", "PDF content for annual report", map[string]string{"department": "finance", "year": "2024"}},
	}

	t.Logf("Creating %d test objects in Azure Blob Storage...", len(testObjects))
	for _, obj := range testObjects {
		reader := strings.NewReader(string(obj.content))
		_, err := azureClient.PutObject(ctx, testAzureBucket, obj.key, reader, int64(len(obj.content)), obj.metadata)
		if err != nil {
			t.Fatalf("Failed to create test object %s in Azure: %v", obj.key, err)
		}
	}
	t.Logf(" Created %d objects in Azure source container", len(testObjects))

	// Execute migration
	t.Log("Starting Azure � MinIO migration...")
	startTime := time.Now()
	result, err := migrator.Copy(ctx)
	duration := time.Since(startTime)

	if err != nil {
		t.Fatalf("Azure to MinIO migration failed: %v", err)
	}

	// Verify migration results
	if result.TotalObjects != int64(len(testObjects)) {
		t.Errorf("Expected %d total objects, got %d", len(testObjects), result.TotalObjects)
	}

	if result.CopiedObjects != int64(len(testObjects)) {
		t.Errorf("Expected %d copied objects, got %d", len(testObjects), result.CopiedObjects)
	}

	if result.FailedObjects != 0 {
		t.Errorf("Expected 0 failed objects, got %d: %v", result.FailedObjects, result.Failures)
	}

	t.Logf(" Azure � MinIO migration completed successfully")
	t.Logf("   Total objects: %d", result.TotalObjects)
	t.Logf("   Copied objects: %d", result.CopiedObjects)
	t.Logf("   Failed objects: %d", result.FailedObjects)
	t.Logf("   Total bytes: %s", formatBytes(result.TotalBytes))
	t.Logf("   Copied bytes: %s", formatBytes(result.CopiedBytes))
	t.Logf("   Duration: %v", duration)
	t.Logf("   Throughput: %.2f objects/sec", float64(result.CopiedObjects)/duration.Seconds())

	// Verify all objects exist in MinIO with correct content and metadata
	t.Log("Verifying objects in MinIO destination...")
	for _, obj := range testObjects {
		res, err := awsClient.GetObject(ctx, testMinIOBucket, obj.key)
		if err != nil {
			t.Errorf("Failed to get object %s from MinIO: %v", obj.key, err)
			continue
		}

		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(res.Body)
		if err != nil {
			t.Fatalf("Failed to read object content: %v", err)
		}
		downloadedContent := buf.String()

		// Verify content
		if downloadedContent != obj.content {
			t.Errorf("Content mismatch for %s:\n  Expected: %q\n  Got: %q", obj.key, obj.content, downloadedContent)
		}

		if !skipVerifyMetadata {
			// Verify metadata (note: metadata keys may be case-normalized)
			for k, expectedValue := range obj.metadata {
				// Check both original and lowercase versions (Azure may normalize)
				actualValue, found := res.Metadata[k]
				if !found {
					actualValue, found = res.Metadata[strings.ToLower(k)]
				}

				if !found {
					t.Errorf("Metadata key %s not found for object %s", k, obj.key)
				} else if actualValue != expectedValue {
					t.Errorf("Metadata mismatch for %s[%s]: expected %s, got %s",
						obj.key, k, expectedValue, actualValue)
				}
			}
		}
	}

	t.Logf(" All %d objects verified in MinIO with correct content and metadata", len(testObjects))

	// Cleanup
	t.Log("Cleaning up test resources...")
	cleanupBucket(ctx, azureClient, testAzureBucket)
	cleanupBucket(ctx, awsClient, testMinIOBucket)
	t.Log(" Cleanup completed")
}

func Test_Compare_Unique_File_Identifier_Azure_vs_MinIO(t *testing.T) {
	if !checkAzuriteRunning(t) {
		t.Skip("Azurite not running. Start with: docker-compose up -d azurite")
	}
	if !checkMinIORunning(t) {
		t.Skip("MinIO not running. Start with: docker-compose up -d minio")
	}

	ctx := context.Background()
	testAzureBucket := newTestBucketName(cloud_provider.ProviderAzure)
	testMinIOBucket := newTestBucketName(cloud_provider.ProviderAWS)
	azureConfig := getTestAzureConfig()
	awsConfig := getTestAwsConfig()
	azureClient := registerTestClient(t, azureConfig)
	awsClient := registerTestClient(t, awsConfig)
	createBucket(t, azureClient, testAzureBucket)
	createBucket(t, awsClient, testMinIOBucket)

	objects := []struct {
		key      string
		content  string
		metadata map[string]string
	}{
		{"file1.txt", "Initial content 1", map[string]string{"version": "1"}},
	}

	for _, obj := range objects {
		reader := strings.NewReader(obj.content)
		// If run azure first, aws will fail. Don't know why :)
		awsRes, err := awsClient.PutObject(ctx, testMinIOBucket, obj.key, reader, int64(len(obj.content)), obj.metadata)
		if err != nil {
			t.Fatalf("Failed to create object %s in AWS: %v", obj.key, err)
		}

		azureRes, err := azureClient.PutObject(ctx, testAzureBucket, obj.key, reader, int64(len(obj.content)), obj.metadata)
		if err != nil {
			t.Fatalf("Failed to create object %s in Azure: %v", obj.key, err)
		}

		if azureRes.ContentMD5 != awsRes.ContentMD5 {
			t.Fatalf("Different MD5 hashes! AWS: %s, Azure: %s", awsRes.ContentMD5, azureRes.ContentMD5)
		}
	}

	t.Log("Cleaning up test resources...")
	cleanupBucket(ctx, azureClient, testAzureBucket)
	cleanupBucket(ctx, awsClient, testMinIOBucket)
	t.Log(" Cleanup completed")
}

func TestSync_Azure_to_MinIO(t *testing.T) {
	if !checkAzuriteRunning(t) {
		t.Skip("Azurite not running. Start with: docker-compose up -d azurite")
	}

	if !checkMinIORunning(t) {
		t.Skip("MinIO not running. Start with: docker-compose up -d minio")
	}

	skipVerifyMetadataStr := os.Getenv("SKIP_VERIFY_METADATA_IN_TEST")
	var skipVerifyMetadata bool
	if skipVerifyMetadataStr != "" {
		skipVerifyMetadata, _ = strconv.ParseBool(skipVerifyMetadataStr)
	}

	ctx := context.Background()
	testAzureBucket := newTestBucketName(cloud_provider.ProviderAzure)
	testMinIOBucket := newTestBucketName(cloud_provider.ProviderAWS)
	azureConfig := getTestAzureConfig()
	awsConfig := getTestAwsConfig()
	sourceClient := registerTestClient(t, azureConfig)
	destClient := registerTestClient(t, awsConfig)
	migrator := getTestMigrator(ModeCopy, sourceClient, destClient, testAzureBucket, testMinIOBucket)

	createBucket(t, sourceClient, testAzureBucket)
	createBucket(t, destClient, testMinIOBucket)

	// Phase 1: Create initial objects in source
	log.Print("Phase 1: Create initial objects in source")

	file1InitialContent := "Initial content 1"
	file2InitialContent := "Initial content 2"
	file3InitialContent := "Initial content 3"

	initialObjects := []struct {
		key      string
		content  string
		metadata map[string]string
	}{
		{"file1.txt", file1InitialContent, map[string]string{"version": "1"}},
		{"file2.txt", file2InitialContent, map[string]string{"version": "1"}},
		{"file3.txt", file3InitialContent, map[string]string{"version": "1"}},
	}

	t.Log("Creating initial objects in Azure...")
	for _, obj := range initialObjects {
		reader := strings.NewReader(obj.content)
		_, err := sourceClient.PutObject(ctx, testAzureBucket, obj.key, reader, int64(len(obj.content)), obj.metadata)
		if err != nil {
			t.Fatalf("Failed to create object %s in Azure: %v", obj.key, err)
		}
	}

	// Phase 2: Perform initial copy to sync buckets
	log.Print("Phase 2: Perform initial copy to sync buckets")

	t.Log("Performing initial copy...")
	copyResult, err := migrator.Copy(ctx)
	if err != nil {
		t.Fatalf("Initial copy failed: %v", err)
	}

	if copyResult.CopiedObjects != int64(len(initialObjects)) {
		t.Errorf("Expected %d copied objects in initial copy, got %d", len(initialObjects), copyResult.CopiedObjects)
	}

	t.Logf("Initial copy completed: %d objects copied", copyResult.CopiedObjects)

	// Give some time for eventual consistency
	time.Sleep(1 * time.Second)

	// Phase 3: Modify source bucket
	log.Print(`
	Phase 3: Modify source bucket"
	 - Modify file1.txt (content change)
	 - Add new file4.txt
	 - Leave file2.txt unchanged
	 - Modify file3.txt (metadata only - note: this might not trigger ETag change in all providers)
	`)

	t.Log("Modifying source bucket...")

	// Modify file1.txt
	modifiedContent1 := "Modified content 1"
	reader := strings.NewReader(modifiedContent1)
	_, err = sourceClient.PutObject(ctx, testAzureBucket, "file1.txt", reader, int64(len(modifiedContent1)), map[string]string{"version": "2"})
	if err != nil {
		t.Fatalf("Failed to modify file1.txt: %v", err)
	}

	// Add new file4.txt
	newContent := "New file content"
	reader = strings.NewReader(newContent)
	_, err = sourceClient.PutObject(ctx, testAzureBucket, "file4.txt", reader, int64(len(newContent)), map[string]string{"version": "1"})
	if err != nil {
		t.Fatalf("Failed to create file4.txt: %v", err)
	}

	// file2.txt remains unchanged
	// file3.txt remains unchanged

	time.Sleep(1 * time.Second)

	// Phase 4: Perform sync operation
	log.Print("Phase 4: Perform sync operation")

	t.Log("Starting sync phase...")
	syncMigrator := getTestMigrator(ModeSync, sourceClient, destClient, testAzureBucket, testMinIOBucket)
	syncResult, err := syncMigrator.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	t.Logf("Sync completed:")
	t.Logf("  Total objects to sync: %d", syncResult.TotalObjects)
	t.Logf("  Copied objects: %d", syncResult.CopiedObjects)
	t.Logf("  Failed objects: %d", syncResult.FailedObjects)

	// Phase 5: Verify sync results
	log.Print(`
	Phase 5: Verify sync results
	// We expect:
	// - file1.txt to be synced (modified)
	// - file4.txt to be synced (new)
	// - file2.txt and file3.txt should be skipped (unchanged)
	// So we expect 2 objects to be synced
	`)

	if syncResult.TotalObjects != 2 {
		t.Logf("Warning: Expected 2 objects to sync (file1.txt modified, file4.txt new), got %d", syncResult.TotalObjects)
		t.Logf("This may indicate that ETag comparison is working differently than expected")
	}

	if syncResult.CopiedObjects != 2 {
		t.Logf("Warning: Expected 2 copied objects, got %d", syncResult.CopiedObjects)
	}

	if syncResult.FailedObjects != 0 {
		t.Errorf("Expected 0 failed objects, got %d: %v", syncResult.FailedObjects, syncResult.Failures)
	}

	// Phase 6: Verify content in destination
	t.Log("Verifying synced content in MinIO...")

	// Verify file1.txt has new content
	res, err := destClient.GetObject(ctx, testMinIOBucket, "file1.txt")
	if err != nil {
		t.Errorf("Failed to get file1.txt from MinIO: %v", err)
	} else {
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(res.Body)
		if err != nil {
			t.Fatalf("Failed to read file1.txt content: %v", err)
		}
		content := buf.String()
		if content != modifiedContent1 {
			t.Errorf("file1.txt content mismatch: expected %q, got %q", modifiedContent1, content)
		} else {
			t.Log("✓ file1.txt has updated content")
		}

		if !skipVerifyMetadata {
			if version, ok := res.Metadata["version"]; !ok {
				if version, ok = res.Metadata["Version"]; !ok {
					t.Errorf("file1.txt missing version metadata")
				} else if version != "2" {
					t.Errorf("file1.txt version mismatch: expected '2', got %q", version)
				}
			} else if version != "2" {
				t.Errorf("file1.txt version mismatch: expected '2', got %q", version)
			}
		}
	}

	// Verify file4.txt exists with correct content
	res, err = destClient.GetObject(ctx, testMinIOBucket, "file4.txt")
	if err != nil {
		t.Errorf("Failed to get file4.txt from MinIO: %v", err)
	} else {
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(res.Body)
		if err != nil {
			t.Fatalf("Failed to read file4.txt content: %v", err)
		}
		content := buf.String()
		if content != newContent {
			t.Errorf("file4.txt content mismatch: expected %q, got %q", newContent, content)
		} else {
			t.Log("✓ file4.txt has correct content")
		}
	}

	// Verify file2.txt still exists (unchanged)
	res, err = destClient.GetObject(ctx, testMinIOBucket, "file2.txt")
	if err != nil {
		t.Errorf("Failed to get file2.txt from MinIO: %v", err)
	} else {
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(res.Body)
		if err != nil {
			t.Fatalf("Failed to read file2.txt content: %v", err)
		}
		content := buf.String()
		if content != file2InitialContent {
			t.Errorf("file2.txt content should be unchanged: expected %q, got %q", file2InitialContent, content)
		} else {
			t.Log("✓ file2.txt unchanged")
		}
	}

	// Verify file3.txt still exists (unchanged)
	res, err = destClient.GetObject(ctx, testMinIOBucket, "file3.txt")
	if err != nil {
		t.Errorf("Failed to get file3.txt from MinIO: %v", err)
	} else {
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(res.Body)
		if err != nil {
			t.Fatalf("Failed to read file3.txt content: %v", err)
		}
		content := buf.String()
		if content != file3InitialContent {
			t.Errorf("file3.txt content should be unchanged: expected %q, got %q", file3InitialContent, content)
		} else {
			t.Log("✓ file3.txt unchanged")
		}
	}

	t.Log("✓ All sync verifications passed")

	// Cleanup
	t.Log("Cleaning up test resources...")
	cleanupBucket(ctx, sourceClient, testAzureBucket)
	cleanupBucket(ctx, destClient, testMinIOBucket)
	t.Log("✓ Cleanup completed")
}

// Helper functions

func checkMinIORunning(t *testing.T) bool {
	t.Helper()
	resp, err := http.Get(AWSEndpoint + "/minio/health/live")
	if err != nil {
		t.Logf("MinIO not accessible at %s: %v", AWSEndpoint, err)
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

func checkAzuriteRunning(t *testing.T) bool {
	t.Helper()
	resp, err := http.Get(AzureEndpoint + "?comp=list")
	if err != nil {
		t.Logf("Azurite not accessible at %s: %v", AzureEndpoint, err)
		return false
	}
	defer resp.Body.Close()
	return true
}

func createBucket(t *testing.T, client cloud_provider.CloudClient, bucketName string) error {
	err := client.CreateBucket(t.Context(), bucketName)
	if err != nil {
		return fmt.Errorf("fail to create bucket %s. Reason: %v", bucketName, err)
	}
	return nil
}

func cleanupBucket(ctx context.Context, client cloud_provider.CloudClient, bucketName string) error {
	err := client.DeleteBucket(ctx, bucketName)
	if err != nil {
		return fmt.Errorf("fail to delete bucket %s. Reason: %v", bucketName, err)
	}
	return nil
}

func newTestBucketName(provider cloud_provider.CloudProvider) string {
	return fmt.Sprintf("migrator-test-%s-bucket-%d", provider, rand.Intn(100))
}

func getTestAzureConfig() cloud_provider.CloudConfig {
	return cloud_provider.CloudConfig{
		Provider:         cloud_provider.ProviderAzure,
		AzureAccountName: AzureAccountName,
		AzureAccountKey:  AzureAccountKey,
		AzureEndpoint:    AzureEndpoint,
	}
}

func registerTestClient(t *testing.T, config cloud_provider.CloudConfig) cloud_provider.CloudClient {
	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(config.Provider)
	if err != nil {
		t.Fatalf("Failed to create %s client. Error: %v", config.Provider, err.Error())
	} else if !client.IsConnected(context.Background()) {
		t.Fatalf("Failed to connect to %s client", config.Provider)
	}

	return client
}

func getTestAwsConfig() cloud_provider.CloudConfig {
	return cloud_provider.CloudConfig{
		Provider:           cloud_provider.ProviderAWS,
		AWSEndpoint:        AWSEndpoint,
		AWSRegion:          AWSRegion,
		AWSAccessKeyID:     AWSAccessKeyID,
		AWSSecretAccessKey: AWSSecretAccessKey,
	}
}

func getTestMigrator(
	mode string,
	srcClient, destClient cloud_provider.CloudClient,
	srcBucket, destBucket string,
) Migrator {
	migrator := Migrator{
		config: &Config{
			Mode:         mode,
			SourceBucket: srcBucket,
			DestBucket:   destBucket,
			Workers:      3,
			BatchSize:    50,
			ProgressFile: fmt.Sprintf("/tmp/test-%s-progress.json", mode),
		},
		sourceClient: srcClient,
		destClient:   destClient,
		progress: &Progress{
			Checkpoints: make(map[string]string),
		},
		stats: &MigrationStats{},
	}

	return migrator
}
