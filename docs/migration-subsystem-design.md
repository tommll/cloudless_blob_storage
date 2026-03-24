# Migration Subsystem Design

## Overview

The Migration subsystem orchestrates zero-downtime bucket migrations between cloud providers, enabling transparent data movement while maintaining service availability.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                   Bucket-Operator                            │
│                 (Migration Controller)                       │
│                                                               │
│  Watches Migration CRs                                       │
│  Orchestrates: Copy → Sync → Cutover                        │
└──────────────┬──────────────────────────────────────────────┘
               │
               │ Creates Jobs
               ▼
┌─────────────────────────────────────────────────────────────┐
│                  Kubernetes Jobs                             │
│                                                               │
│  ┌──────────────────┐         ┌─────────────────┐           │
│  │   Copy Job       │         │   Sync Job      │           │
│  │                  │         │                 │           │
│  │  - List source   │         │  - Compare ETags│           │
│  │  - Copy all      │         │  - Copy delta   │           │
│  │  - Parallel      │         │  - Final sync   │           │
│  └──────────────────┘         └─────────────────┘           │
└─────────────────────────────────────────────────────────────┘
               │                          │
               │ Uses                     │
               ▼                          ▼
┌─────────────────────────────────────────────────────────────┐
│                    Bucket-Migrator                           │
│                     (Worker Binary)                          │
│                                                               │
│  - Server-side copy (when possible)                          │
│  - Client-side copy (cross-cloud)                            │
│  - Progress tracking                                         │
│  - Checkpointing & resume                                    │
└─────────────────────────────────────────────────────────────┘
```

## Migration Phases

### Phase 1: COPYING

**Goal:** Transfer all existing objects from source to destination

```
State: Source (read-write) → Dest (write-only, hidden)

Actions:
1. List all objects in source bucket
2. Spawn worker pool (10-100 workers)
3. For each object:
   - Check if already exists in dest (ETag match)
   - Skip if exists and matches
   - Copy if missing or different
4. Update progress every 1000 objects
5. Save checkpoint every 10,000 objects
```

**Code Flow:**
```go
func (m *Migrator) Copy(ctx context.Context) (*MigrationResult, error) {
    // List source objects
    marker := m.progress.LastProcessedKey
    for {
        objects, nextMarker, _ := m.sourceClient.ListObjects(
            ctx, sourceBucket, "", marker, 1000,
        )

        // Enqueue for workers
        for _, obj := range objects {
            objectsChan <- obj
        }

        // Checkpoint
        if len(processed) % 10000 == 0 {
            m.saveCheckpoint(nextMarker)
        }

        if nextMarker == "" {
            break
        }
        marker = nextMarker
    }
}
```

### Phase 2: SYNCING

**Goal:** Catch up with changes made during copy phase

```
State: Source (READ-ONLY) → Dest (write-only, hidden)

Actions:
1. Set source bucket to read-only
2. List both source and destination
3. Build diff (new/modified objects)
4. Copy delta objects
5. Verify consistency (object counts, total size)
6. Repeat until delta < threshold (e.g., < 1000 objects)
```

**Code Flow:**
```go
func (m *Migrator) Sync(ctx context.Context) (*MigrationResult, error) {
    // Build object maps
    sourceObjs := m.listAll(m.sourceClient, sourceBucket)
    destObjs := m.listAll(m.destClient, destBucket)

    // Find differences
    toCopy := []ObjectInfo{}
    for key, srcObj := range sourceObjs {
        destObj, exists := destObjs[key]
        if !exists || srcObj.ETag != destObj.ETag {
            toCopy = append(toCopy, srcObj)
        }
    }

    log.Printf("Found %d objects to sync", len(toCopy))

    // Copy delta
    m.copyObjects(ctx, toCopy)
}
```

### Phase 3: CUTOVER

**Goal:** Atomically switch traffic to destination bucket

```
State: Source (deprecated) → Dest (read-write, active)

Actions:
1. Final verification sync (should be < 100 objects)
2. Update routing table atomically:
   - Change physical_name to destination
   - Change provider to destination provider
   - Set read_only = false
3. Invalidate routing cache globally
4. Monitor error rates for 5 minutes
5. If errors spike > 1%, rollback

Rollback:
1. Update routing table back to source
2. Set source read_only = false
3. Invalidate cache
```

**Code Flow:**
```go
func (r *MigrationReconciler) handleCutover(ctx context.Context, migration *Migration) error {
    // Final sync
    finalDelta, _ := r.getFinalDelta(migration)
    if len(finalDelta) > 100 {
        return errors.New("too many changes, retry sync")
    }

    // Atomic routing update
    tx := db.Begin()
    tx.Exec(`
        UPDATE bucket_routes
        SET physical_name = $1,
            provider = $2,
            region = $3,
            read_only = false,
            updated_at = NOW()
        WHERE logical_name = $4
    `, migration.Spec.Destination.PhysicalName,
       migration.Spec.Destination.Provider,
       migration.Spec.Destination.Region,
       migration.Spec.BucketRef.Name)

    tx.Commit()

    // Invalidate cache
    r.notifyRoutingChange(migration.Spec.BucketRef.Name)

    // Monitor
    time.Sleep(5 * time.Minute)
    if r.getErrorRate() > 0.01 {
        return r.rollback(migration)
    }
}
```

## Migration Strategies

### 1. Server-Side Copy (Same Provider)

**Use Case:** AWS → AWS, Azure → Azure, GCP → GCP

**Advantages:**
- No data egress charges
- Much faster (100x)
- No bandwidth limits

**Implementation:**
```go
func (m *Migrator) serverSideCopy(ctx context.Context, obj *ObjectInfo) error {
    switch m.config.SourceProvider {
    case "aws":
        // Use S3 CopyObject API
        _, err := s3Client.CopyObject(ctx, &s3.CopyObjectInput{
            CopySource: fmt.Sprintf("%s/%s", sourceBucket, obj.Key),
            Bucket:     &destBucket,
            Key:        &obj.Key,
        })
        return err

    case "azure":
        // Use Azure Copy Blob API
        sourceURL := fmt.Sprintf("https://%s.blob.core.windows.net/%s/%s",
            sourceAccount, sourceBucket, obj.Key)

        _, err := destBlobClient.StartCopyFromURL(ctx, sourceURL, nil)
        return err

    case "gcp":
        // Use GCS Compose API
        src := gcsClient.Bucket(sourceBucket).Object(obj.Key)
        dst := gcsClient.Bucket(destBucket).Object(obj.Key)

        _, err := dst.CopierFrom(src).Run(ctx)
        return err
    }
}
```

### 2. Client-Side Copy (Cross-Provider)

**Use Case:** AWS → Azure, GCP → AWS, etc.

**Challenges:**
- Egress charges
- Slower (network bound)
- Requires streaming through migrator

**Implementation:**
```go
func (m *Migrator) clientSideCopy(ctx context.Context, obj *ObjectInfo) error {
    // Get from source
    result, err := m.sourceClient.GetObject(ctx, sourceBucket, obj.Key)
    if err != nil {
        return err
    }
    defer result.Body.Close()

    // Put to destination
    _, err = m.destClient.PutObject(
        ctx, destBucket, obj.Key,
        result.Body, obj.Size, result.Metadata,
    )
    return err
}
```

### 3. Optimized Multipart Copy

**For Large Objects (> 100 MB):**
```go
func (m *Migrator) multipartCopy(ctx context.Context, obj *ObjectInfo) error {
    const partSize = 100 * 1024 * 1024 // 100 MB

    // Initiate multipart upload
    uploadID, _ := m.destClient.InitiateMultipart(ctx, destBucket, obj.Key)

    // Copy parts in parallel
    numParts := (obj.Size + partSize - 1) / partSize
    partResults := make([]PartInfo, numParts)

    var wg sync.WaitGroup
    for i := 0; i < int(numParts); i++ {
        wg.Add(1)
        go func(partNum int) {
            defer wg.Done()

            start := int64(partNum) * partSize
            end := start + partSize
            if end > obj.Size {
                end = obj.Size
            }

            // Download part
            partData, _ := m.sourceClient.GetObjectRange(
                ctx, sourceBucket, obj.Key, start, end,
            )

            // Upload part
            etag, _ := m.destClient.UploadPart(
                ctx, destBucket, obj.Key, uploadID,
                partNum+1, partData,
            )

            partResults[partNum] = PartInfo{PartNumber: partNum+1, ETag: etag}
        }(i)
    }
    wg.Wait()

    // Complete multipart
    return m.destClient.CompleteMultipart(ctx, destBucket, obj.Key, uploadID, partResults)
}
```

## Progress Tracking

### Progress State

```go
type Progress struct {
    LastProcessedKey string            `json:"last_processed_key"`
    ProcessedObjects int64             `json:"processed_objects"`
    CopiedBytes      int64             `json:"copied_bytes"`
    Checkpoints      map[string]string `json:"checkpoints"`
}
```

### Checkpointing

**Write checkpoint every:**
- 10,000 objects processed
- 10 GB transferred
- 5 minutes elapsed

```go
func (m *Migrator) saveCheckpoint(marker string) {
    m.progress.mu.Lock()
    m.progress.LastProcessedKey = marker
    m.progress.ProcessedObjects = m.stats.copiedObjects.Load()
    m.progress.CopiedBytes = m.stats.copiedBytes.Load()
    m.progress.mu.Unlock()

    // Persist to file or ConfigMap
    data, _ := json.Marshal(m.progress)
    os.WriteFile(m.config.ProgressFile, data, 0644)
}
```

### Resume from Checkpoint

```go
func (m *Migrator) Resume(ctx context.Context) error {
    // Load progress
    progress, _ := loadProgress(m.config.ProgressFile)

    // Resume from last marker
    marker := progress.LastProcessedKey
    log.Printf("Resuming from marker: %s", marker)

    // Continue listing from marker
    return m.Copy(ctx)
}
```

## Error Handling

### Retry Strategy

```go
type RetryPolicy struct {
    MaxAttempts int
    Backoff     time.Duration
}

func (m *Migrator) copyWithRetry(ctx context.Context, obj *ObjectInfo) error {
    policy := RetryPolicy{MaxAttempts: 3, Backoff: 1 * time.Second}

    for attempt := 1; attempt <= policy.MaxAttempts; attempt++ {
        err := m.copyObject(ctx, obj)
        if err == nil {
            return nil
        }

        if attempt < policy.MaxAttempts {
            time.Sleep(policy.Backoff * time.Duration(attempt))
        }
    }

    // Record failure after exhausting retries
    m.recordFailure(obj.Key, "max retries exceeded")
    return err
}
```

### Failure Recovery

```go
// After migration completes, retry failed objects
func (m *Migrator) RetryFailures(ctx context.Context) error {
    for _, failure := range m.stats.failures {
        log.Printf("Retrying failed object: %s", failure.Key)

        obj := &ObjectInfo{Key: failure.Key}
        if err := m.copyWithRetry(ctx, obj); err != nil {
            log.Errorf("Failed again: %s", failure.Key)
        }
    }
}
```

## Monitoring & Observability

### Metrics

```go
migrationObjectsTotal := prometheus.NewGaugeVec(...)
migrationObjectsCopied := prometheus.NewGaugeVec(...)
migrationBytesCopied := prometheus.NewGaugeVec(...)
migrationDuration := prometheus.NewGaugeVec(...)
migrationThroughput := prometheus.NewGaugeVec(...) // bytes/sec
```

### Progress Dashboard

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: migration-analytics-data
data:
  phase: "syncing"
  total_objects: "1000000"
  copied_objects: "950000"
  percent_complete: "95.0"
  throughput_mbps: "150"
  eta_minutes: "30"
```

### Alerts

```yaml
- alert: MigrationStalled
  expr: rate(migration_objects_copied[5m]) == 0
  for: 10m
  annotations:
    summary: "Migration {{ $labels.migration }} has stalled"

- alert: MigrationHighFailureRate
  expr: rate(migration_failures[5m]) > 100
  annotations:
    summary: "Migration {{ $labels.migration }} failure rate high"
```

## Example Migration Workflow

### 1. Create Migration CR

```yaml
apiVersion: storage.atoms.co/v1alpha1
kind: Migration
metadata:
  name: analytics-aws-to-azure
spec:
  bucketRef:
    name: analytics-data
  source:
    provider: aws
    region: us-east-1
    physicalName: atoms-analytics-data-us
  destination:
    provider: azure
    region: eastus
    physicalName: atoms-analytics-data-az
  strategy:
    copyWorkers: 50
    syncBeforeCutover: true
    deleteSourceAfter: false
```

### 2. Operator Reconciles

```bash
# Phase 1: Copying
kubectl get migration analytics-aws-to-azure
# NAME                      PHASE     PROGRESS
# analytics-aws-to-azure    Copying   45.0%

# Phase 2: Syncing
kubectl get migration analytics-aws-to-azure
# NAME                      PHASE     PROGRESS
# analytics-aws-to-azure    Syncing   98.0%

# Phase 3: Cutover
kubectl get migration analytics-aws-to-azure
# NAME                      PHASE     PROGRESS
# analytics-aws-to-azure    Cutover   100.0%

# Phase 4: Completed
kubectl get migration analytics-aws-to-azure
# NAME                      PHASE       PROGRESS
# analytics-aws-to-azure    Completed   100.0%
```

### 3. Monitor Progress

```bash
# View migration logs
kubectl logs -f job/migration-analytics-data-copy

# Check metrics
curl http://bucket-migrator:9090/metrics | grep migration_
```

## Cost Optimization

### Egress Charges

```
AWS to Azure transfer:
- 1 PB data
- $90/TB egress from AWS
- Total: $90,000

Optimization:
- Use AWS Direct Connect to Azure ExpressRoute
- Reduced cost: ~$10,000
```

### Compute Costs

```
Kubernetes Job:
- 50 workers × 2 vCPU × $0.04/hour
- Duration: 48 hours
- Total: $192

vs. Manual transfer tool running 24/7: $1,000+/month
```
