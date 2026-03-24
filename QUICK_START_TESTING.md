# Quick Start: Testing Azure Client Locally

## 1️⃣ Start Azurite (30 seconds)

```bash
make azurite-setup
```

**Output:**
```
✅ Azurite is running!
✅ Test container 'test-container' is ready
```

## 2️⃣ Run Tests (1 second)

```bash
make test-azure
```

**Output:**
```
PASS: TestAzureClient_PutObject
PASS: TestAzureClient_GetObject
PASS: TestAzureClient_HeadObject
PASS: TestAzureClient_ListObjects
PASS: TestAzureClient_DeleteObject
PASS: TestAzureClient_LargeFile
```

## 3️⃣ Done! 🎉

That's it. You're testing Azure Blob Storage locally without any cloud resources!

---

## Common Commands

```bash
# Start Azurite
make azurite-start

# Run tests
make test-azure

# Run specific test
cd bucket-gateway
go test -v -run TestAzureClient_GetObject

# Run benchmarks
make benchmark-azure

# View Azurite logs
make azurite-logs

# Stop Azurite
make azurite-stop
```

---

## Full Local Environment

```bash
# Start Azurite + PostgreSQL + MinIO
make local-env-start

# Run tests
make test-azure

# Stop everything
make local-env-stop
```

---

## Test Against Real Azure

```bash
# Set credentials
export AZURE_STORAGE_ACCOUNT=your-account
export AZURE_STORAGE_KEY=your-key

# Run tests
make test-azure-real
```

---

## What Gets Tested?

✅ Upload blobs with metadata
✅ Download blobs
✅ List blobs with pagination
✅ Delete blobs (idempotent)
✅ Get metadata without download
✅ Error handling (not found, etc.)
✅ Large file performance (10MB)
✅ Benchmarks (throughput, latency)

---

## Azurite Credentials (Public Test Account)

```bash
Account: devstoreaccount1
Key: Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==
Endpoint: http://127.0.0.1:10000/devstoreaccount1
```

---

## Troubleshooting

**Problem:** Tests fail with "connection refused"

**Solution:**
```bash
# Check if Azurite is running
docker ps | grep azurite

# Restart if needed
make azurite-stop
make azurite-start
```

**Problem:** Port 10000 already in use

**Solution:**
```bash
# Find what's using it
lsof -i :10000

# Stop Azurite
make azurite-stop
```

---

## More Information

- Full guide: `LOCAL_TESTING.md`
- Azure client docs: `bucket-gateway/AZURE_CLIENT.md`
- Setup details: `TESTING_SETUP.md`
