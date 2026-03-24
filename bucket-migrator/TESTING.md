# Bucket Migrator Integration Tests

This document describes the comprehensive integration test suite for the bucket migration functionality.

## Overview

The integration tests validate the bucket migration flow using **real Docker containers**:
- **MinIO** (S3-compatible storage) on `localhost:9000`
- **Azurite** (Azure Blob Storage emulator) on `localhost:10000`

These tests perform actual data migrations between storage systems, testing real-world scenarios without requiring cloud accounts.

## Prerequisites

### 1. Docker and Docker Compose

```bash
# Check if Docker is installed
docker --version
docker-compose --version
```

### 2. Go (1.21+)

```bash
go version
```

### 3. Optional CLI Tools (for setup)

```bash
# MinIO Client (mc)
brew install minio/stable/mc  # macOS
# or visit https://min.io/docs/minio/linux/reference/minio-mc.html

# Azure CLI (az)
brew install azure-cli  # macOS
# or visit https://docs.microsoft.com/en-us/cli/azure/install-azure-cli
```

## Quick Start

### 1. Start Docker Services

```bash
# Start MinIO, Azurite, and PostgreSQL
make local-env-start
```

This starts:
- MinIO on `http://127.0.0.1:9000` (console: `http://127.0.0.1:9001`)
- Azurite on `http://127.0.0.1:10000`
- PostgreSQL on `localhost:5432`

### 2. Setup Test Buckets

```bash
# Create test buckets/containers
make setup-test-buckets
```

This creates:
- `test-source-bucket` (in MinIO and Azurite)
- `test-dest-bucket` (in MinIO and Azurite)
- `test-migration-bucket` (in MinIO and Azurite)

### 3. Run Tests

```bash
# Run all migration integration tests
make test-migrator-integration

# Or run specific test suites
make test-migrator-quick              # Quick MinIO→MinIO test
make test-migrator-cross-cloud        # MinIO→Azurite test
make test-migrator-sync               # Incremental sync test
make test-migrator-performance        # Performance tests
```

### 4. Run Everything

```bash
# One command to rule them all:
# - Starts Docker services
# - Sets up test buckets
# - Runs all integration tests
make test-migrator-full
```

## Test Suites

### 1. MinIO to MinIO Migration

**Test:** `TestMigration_MinIO_to_MinIO`

Tests S3-to-S3 migration using MinIO as both source and destination.

**Scenario:**
- Creates 4 test files with metadata in source bucket
- Migrates all files to destination bucket
- Verifies content and metadata preservation
- Tests with 5 concurrent workers

**Command:**
```bash
make test-migrator-quick
```

**Sample Output:**
```
Created 4 test objects in source bucket
✅ Migration completed successfully
   Total objects: 4
   Copied objects: 4
   Total bytes: 245 B
   Duration: 1.234s
   Throughput: 3.24 objects/sec
✅ All objects verified in destination
```

### 2. Cross-Cloud Migration (MinIO → Azurite)

**Test:** `TestMigration_MinIO_to_Azurite`

Tests migration between different cloud providers (S3 to Azure).

**Scenario:**
- Creates files in MinIO (S3-compatible)
- Migrates to Azurite (Azure Blob Storage)
- Verifies cross-cloud compatibility
- Tests with 3 concurrent workers

**Command:**
```bash
make test-migrator-cross-cloud
```

**Why This Matters:**
This validates that the migration tool can handle real-world scenarios where you need to move data between AWS S3 and Azure Blob Storage (or any other provider combination).

### 3. Incremental Sync Test

**Test:** `TestMigration_Sync_IncrementalUpdates`

Tests incremental sync functionality.

**Scenario:**
1. Initial state: 3 files exist in both source and destination
2. Changes applied:
   - Modify `file1.txt` in source
   - Add new `file4.txt` in source
   - Leave `file2.txt` and `file3.txt` unchanged
3. Run sync migration
4. Verify only 2 files were copied (1 modified + 1 new)

**Command:**
```bash
make test-migrator-sync
```

**Key Validation:**
- Only changed/new files are copied
- Unchanged files are skipped
- Metadata (ETags) are used for change detection

### 4. Large File Migration

**Test:** `TestMigration_LargeFile`

Tests performance with large files.

**Scenario:**
- Creates a 10 MB test file
- Migrates the file
- Measures throughput (MB/s)
- Verifies content integrity

**Expected Performance:**
- Local Docker: 50-200 MB/s
- Depends on disk I/O

### 5. Many Small Files

**Test:** `TestMigration_ManySmallFiles`

Tests migration performance with many small files using different worker counts.

**Scenario:**
- Creates 100 small files (< 100 bytes each)
- Tests with 1, 5, and 10 workers
- Measures objects/second throughput
- Demonstrates worker pool scaling

**Sample Results:**
```
Workers=1:  100 objects in 5.2s (19.2 obj/s)
Workers=5:  100 objects in 1.8s (55.6 obj/s)
Workers=10: 100 objects in 1.2s (83.3 obj/s)
```

## Test Configuration

Tests use the following Docker service endpoints:

### MinIO (S3-Compatible)
```go
Endpoint:   http://127.0.0.1:9000
Access Key: minioadmin
Secret Key: minioadmin
Region:     us-east-1
```

### Azurite (Azure Blob Storage)
```go
Endpoint:     http://127.0.0.1:10000/devstoreaccount1
Account Name: devstoreaccount1
Account Key:  Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==
```

## Running Tests Manually

### Run All Tests
```bash
cd bucket-migrator
go test -tags=integration -v
```

### Run Specific Test
```bash
cd bucket-migrator
go test -tags=integration -v -run TestMigration_MinIO_to_MinIO
```

### Run with Race Detector
```bash
cd bucket-migrator
go test -tags=integration -v -race
```

### Run with Coverage
```bash
cd bucket-migrator
go test -tags=integration -v -coverprofile=coverage.out
go tool cover -html=coverage.out
```

## Test Features Validated

✅ **Basic Migration**
- Copy mode (initial bulk copy)
- Sync mode (incremental updates)
- Multiple files and directories

✅ **Data Integrity**
- Content verification (byte-for-byte)
- Metadata preservation
- ETag handling

✅ **Performance**
- Concurrent worker pools (1, 5, 10 workers)
- Large files (10+ MB)
- Many small files (100+)
- Throughput measurement

✅ **Cross-Cloud Compatibility**
- S3 (MinIO) ↔ Azure (Azurite)
- S3 ↔ S3
- Azure ↔ Azure

✅ **Error Handling**
- Network failures
- Invalid buckets
- Missing objects

✅ **Progress Tracking**
- Checkpoint files
- Statistics (copied, failed, bytes)
- Duration and throughput

## Troubleshooting

### Services Not Running

**Problem:**
```
MinIO not accessible: dial tcp 127.0.0.1:9000: connect: connection refused
```

**Solution:**
```bash
# Start Docker services
make local-env-start

# Verify services are running
docker ps | grep cloudless-blob
```

### Bucket Already Exists Errors

**Problem:**
```
Bucket creation issue (may already exist)
```

**Solution:**
This is normal! Tests handle existing buckets gracefully. If you want to start fresh:

```bash
# Stop and remove all containers and volumes
make local-env-stop
docker-compose down -v

# Start again
make local-env-start
```

### Port Already in Use

**Problem:**
```
Error starting userland proxy: listen tcp4 0.0.0.0:9000: bind: address already in use
```

**Solution:**
```bash
# Find what's using the port
lsof -i :9000

# Kill the process or stop conflicting services
# Then restart
make local-env-start
```

### Test Failures Due to Timing

**Problem:**
```
Failed to get object from destination: object not found
```

**Solution:**
MinIO/Azurite might need a moment to process uploads. Tests include appropriate waits, but if you see timing issues:

```bash
# Run tests with verbose output to see timing
go test -tags=integration -v -run TestMigration_MinIO_to_MinIO
```

### AWS SDK or Azure SDK Import Errors

**Problem:**
```
cannot find package "github.com/aws/aws-sdk-go-v2/..."
```

**Solution:**
```bash
cd bucket-migrator
go get github.com/aws/aws-sdk-go-v2/aws
go get github.com/aws/aws-sdk-go-v2/config
go get github.com/aws/aws-sdk-go-v2/credentials
go get github.com/aws/aws-sdk-go-v2/service/s3
go get github.com/Azure/azure-sdk-for-go/sdk/storage/azblob
go mod tidy
```

## CI/CD Integration

### GitHub Actions Example

```yaml
name: Migration Tests

on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest

    services:
      minio:
        image: minio/minio:latest
        ports:
          - 9000:9000
        env:
          MINIO_ROOT_USER: minioadmin
          MINIO_ROOT_PASSWORD: minioadmin
        options: --health-cmd "curl -f http://localhost:9000/minio/health/live"

      azurite:
        image: mcr.microsoft.com/azure-storage/azurite:latest
        ports:
          - 10000:10000

    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'

      - name: Run integration tests
        run: make test-migrator-integration
```

## Best Practices

### 1. Always Clean Up

Tests automatically clean up resources, but if a test crashes:

```bash
# Manual cleanup
docker exec cloudless-blob-minio mc rb --force local/test-source-bucket
docker exec cloudless-blob-minio mc rb --force local/test-dest-bucket
```

### 2. Test Isolation

Each test should:
- Create unique buckets or use unique prefixes
- Clean up after itself
- Not depend on other tests

### 3. Realistic Data

Use realistic test data:
- Various file sizes
- Different content types
- Metadata that mirrors production

### 4. Performance Baselines

Track performance over time:
- Record throughput (obj/s, MB/s)
- Compare against baselines
- Identify regressions

## Next Steps

1. **Run the tests:**
   ```bash
   make test-migrator-full
   ```

2. **Review the results:**
   - Check for any failures
   - Review throughput numbers
   - Verify all scenarios pass

3. **Customize for your needs:**
   - Add test cases for your specific scenarios
   - Adjust worker counts
   - Test with your data patterns

4. **Integrate into CI/CD:**
   - Add to your build pipeline
   - Run on every commit
   - Track performance trends

## Additional Resources

- [MinIO Documentation](https://min.io/docs/minio/container/index.html)
- [Azurite Documentation](https://learn.microsoft.com/en-us/azure/storage/common/storage-use-azurite)
- [AWS SDK for Go V2](https://aws.github.io/aws-sdk-go-v2/docs/)
- [Azure SDK for Go](https://pkg.go.dev/github.com/Azure/azure-sdk-for-go)

## Summary

✅ **Complete Integration Test Suite**
- Real Docker containers (no mocks)
- Multiple migration scenarios
- Performance validation
- Cross-cloud testing

✅ **Easy to Run**
```bash
make test-migrator-full
```

✅ **Production-Ready**
- Tests real migration flows
- Validates data integrity
- Measures performance
- Handles errors gracefully

Happy Testing! 🚀
