# Migration Tests - Quick Reference

## TL;DR

```bash
# 1. Start Docker services (MinIO + Azurite)
make local-env-start

# 2. Setup test buckets
make setup-test-buckets

# 3. Run all migration tests
make test-migrator-integration
```

## Available Test Commands

| Command | Description |
|---------|-------------|
| `make test-migrator-full` | 🔥 Run complete test suite (starts services + runs all tests) |
| `make test-migrator-integration` | Run all integration tests |
| `make test-migrator-quick` | Quick test (MinIO→MinIO migration) |
| `make test-migrator-cross-cloud` | Cross-cloud test (MinIO→Azurite) |
| `make test-migrator-sync` | Incremental sync test |
| `make test-migrator-performance` | Performance tests (large files, many files) |
| `make setup-test-buckets` | Create test buckets in MinIO and Azurite |
| `make local-env-start` | Start Docker services |
| `make local-env-stop` | Stop Docker services |
| `make local-env-logs` | View Docker service logs |

## Test Coverage

### ✅ Test Scenarios

| Test | What It Tests | Cloud Providers |
|------|---------------|----------------|
| **MinIO to MinIO** | Basic S3-to-S3 migration | MinIO (S3) → MinIO (S3) |
| **MinIO to Azurite** | Cross-cloud migration | MinIO (S3) → Azurite (Azure) |
| **Incremental Sync** | Sync only changed files | MinIO → MinIO |
| **Large Files** | 10MB+ file migration | MinIO → MinIO |
| **Many Small Files** | 100+ files with worker pools | MinIO → MinIO |

### ✅ Features Tested

- ✅ Bulk copy (initial migration)
- ✅ Incremental sync (changed files only)
- ✅ Metadata preservation
- ✅ Concurrent workers (1, 5, 10)
- ✅ Large file handling
- ✅ Cross-cloud compatibility
- ✅ Progress tracking
- ✅ Error handling

## Docker Services

Services started by `make local-env-start`:

| Service | Port | Credentials |
|---------|------|-------------|
| **MinIO** | 9000 (API)<br>9001 (Console) | Access: `minioadmin`<br>Secret: `minioadmin` |
| **Azurite** | 10000 (Blob) | Account: `devstoreaccount1`<br>Key: (well-known test key) |
| **PostgreSQL** | 5432 | User: `routing`<br>Pass: `password` |

### Access Services

```bash
# MinIO Console
open http://127.0.0.1:9001

# Check MinIO health
curl http://127.0.0.1:9000/minio/health/live

# Check Azurite
curl http://127.0.0.1:10000/devstoreaccount1?comp=list
```

## Example Test Run

```bash
$ make test-migrator-quick

Running quick migration test (MinIO to MinIO)...
=== RUN   TestMigration_MinIO_to_MinIO
Created 4 test objects in source bucket
✅ Migration completed successfully
   Total objects: 4
   Copied objects: 4
   Total bytes: 245 B
   Duration: 1.234s
   Throughput: 3.24 objects/sec
✅ All objects verified in destination
✅ Metadata preserved: 3 custom fields per object
--- PASS: TestMigration_MinIO_to_MinIO (1.45s)
PASS
```

## Troubleshooting

### Services not running?

```bash
# Check Docker
docker ps | grep cloudless-blob

# If nothing shows up:
make local-env-start

# View logs
make local-env-logs
```

### Test failures?

```bash
# Run with verbose output
cd bucket-migrator
go test -tags=integration -v -run TestMigration_MinIO_to_MinIO

# Run with race detector
go test -tags=integration -v -race
```

### Clean slate?

```bash
# Stop everything and clean up
make local-env-stop
docker-compose down -v

# Start fresh
make local-env-start
make setup-test-buckets
```

## Dependencies

```bash
# Install Go dependencies
cd bucket-migrator
go mod download
```

Required packages:
- `github.com/aws/aws-sdk-go-v2/*` (AWS S3 / MinIO)
- `github.com/Azure/azure-sdk-for-go/sdk/storage/azblob` (Azure / Azurite)

## File Structure

```
bucket-migrator/
├── migrator.go                      # Main migrator implementation
├── main.go                          # CLI entry point
├── cloud_test_helper.go             # MinIO & Azurite client wrappers
├── migrator_integration_test.go     # Integration tests (real Docker)
├── TESTING.md                       # Detailed test documentation
└── README_TESTS.md                  # This quick reference
```

## Performance Expectations

### Local Docker (Typical MacBook/Linux)

| Test | Files | Size | Workers | Time | Throughput |
|------|-------|------|---------|------|------------|
| Quick test | 4 | ~1 KB | 5 | ~1-2s | 2-4 obj/s |
| Large file | 1 | 10 MB | 1 | ~0.5-2s | 50-200 MB/s |
| Many small | 100 | ~50 B | 10 | ~1-3s | 50-100 obj/s |

*Actual performance depends on your hardware and Docker configuration.*

## Need Help?

1. **Check detailed docs:** `cat TESTING.md`
2. **View available commands:** `make help`
3. **Check Docker logs:** `make local-env-logs`
4. **Verify services:** `docker ps`

## Common Workflows

### Development

```bash
# 1. Start services (once)
make local-env-start

# 2. Make code changes
vim migrator.go

# 3. Run tests
make test-migrator-integration

# 4. Debug specific test
cd bucket-migrator
go test -tags=integration -v -run TestMigration_Sync
```

### CI/CD

```bash
# Single command for CI pipeline
make test-migrator-full
```

### Performance Testing

```bash
# Run performance tests only
make test-migrator-performance

# Or manually
cd bucket-migrator
go test -tags=integration -v -run TestMigration_LargeFile
go test -tags=integration -v -run TestMigration_ManySmallFiles
```

## What's Next?

After tests pass:
1. ✅ Tests validate migration functionality
2. ➡️ Deploy migrator to Kubernetes
3. ➡️ Run real migrations between cloud providers
4. ➡️ Monitor with observability tools

---

**Quick Start Again:**
```bash
make local-env-start && make setup-test-buckets && make test-migrator-integration
```
