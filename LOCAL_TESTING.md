# Local Testing with Azurite

## Overview

You can test the Azure Blob Storage client locally without needing real Azure credentials using **Azurite**, Microsoft's official Azure Storage emulator.

## What is Azurite?

Azurite is a free, open-source emulator that provides:
- **Blob Storage** - Azure Blob Storage API
- **Queue Storage** - Azure Queue Storage API
- **Table Storage** - Azure Table Storage API

Perfect for:
- ✅ Local development
- ✅ Integration testing
- ✅ CI/CD pipelines
- ✅ No cloud costs
- ✅ No internet required

## Quick Start

### Option 1: Using Make (Recommended)

```bash
# Start Azurite and create test container
make azurite-setup

# Run integration tests
make test-azure

# View Azurite logs
make azurite-logs

# Stop Azurite
make azurite-stop
```

### Option 2: Manual Docker Commands

```bash
# Start Azurite
docker run -d -p 10000:10000 -p 10001:10001 -p 10002:10002 \
  --name cloudless-blob-azurite \
  mcr.microsoft.com/azure-storage/azurite

# Create test container (using Azure CLI)
az storage container create \
  --name test-container \
  --connection-string "DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"

# Run tests
cd bucket-gateway
go test -v -run TestAzureClient
```

### Option 3: Docker Compose (All Services)

```bash
# Start Azurite + PostgreSQL + MinIO
make local-env-start

# Run tests
make test-azure

# Stop all services
make local-env-stop
```

## Azurite Credentials

Azurite uses **well-known test credentials** (same for everyone):

```bash
# Account Name
AZURE_STORAGE_ACCOUNT=devstoreaccount1

# Account Key (hard-coded in Azurite)
AZURE_STORAGE_KEY=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==

# Connection String
AZURE_STORAGE_CONNECTION_STRING="DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"
```

**Note:** These are **public test credentials** - never use in production!

## Endpoints

```
Blob Service:  http://127.0.0.1:10000/devstoreaccount1
Queue Service: http://127.0.0.1:10001/devstoreaccount1
Table Service: http://127.0.0.1:10002/devstoreaccount1
```

## Running Tests

### All Azure Tests

```bash
# Start Azurite first
make azurite-setup

# Run all Azure integration tests
make test-azure
```

### Specific Tests

```bash
cd bucket-gateway

# Run single test
go test -v -run TestAzureClient_GetObject

# Run tests matching pattern
go test -v -run TestAzureClient_Put

# Run with verbose output
go test -v -run TestAzureClient
```

### Test Coverage

```bash
cd bucket-gateway

# Run tests with coverage
go test -v -cover -run TestAzureClient

# Generate coverage report
go test -coverprofile=coverage.out -run TestAzureClient
go tool cover -html=coverage.out
```

### Benchmarks

```bash
# Run Azure client benchmarks
make benchmark-azure

# Or manually
cd bucket-gateway
go test -bench=BenchmarkAzureClient -benchmem
```

## Available Tests

Our integration test suite includes:

| Test | Description |
|------|-------------|
| `TestAzureClient_PutObject` | Upload blob with metadata |
| `TestAzureClient_GetObject` | Download blob and verify content |
| `TestAzureClient_HeadObject` | Get metadata without download |
| `TestAzureClient_ListObjects` | List blobs with prefix filter |
| `TestAzureClient_ListObjects_Pagination` | Test pagination with markers |
| `TestAzureClient_DeleteObject` | Delete blob and verify |
| `TestAzureClient_GetObject_NotFound` | Error handling for missing blobs |
| `TestAzureClient_LargeFile` | Upload/download 10MB file |
| `BenchmarkAzureClient_PutObject_1KB` | Upload performance |
| `BenchmarkAzureClient_GetObject_1KB` | Download performance |

## Testing Against Real Azure

To test against actual Azure Blob Storage:

```bash
# Set real Azure credentials
export AZURE_STORAGE_ACCOUNT=your-account-name
export AZURE_STORAGE_KEY=your-account-key

# Run tests with real Azure
make test-azure-real

# Or manually
cd bucket-gateway
USE_REAL_AZURE=true go test -v -run TestAzureClient
```

**Warning:** Tests will create/delete real blobs in your Azure account!

## Using Azure CLI with Azurite

```bash
# Set connection string
export AZURE_STORAGE_CONNECTION_STRING="DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"

# Create container
az storage container create --name my-container

# Upload file
az storage blob upload \
  --container-name my-container \
  --name test.txt \
  --file /path/to/test.txt

# Download file
az storage blob download \
  --container-name my-container \
  --name test.txt \
  --file /tmp/downloaded.txt

# List blobs
az storage blob list \
  --container-name my-container \
  --output table

# Delete blob
az storage blob delete \
  --container-name my-container \
  --name test.txt
```

## Using Azure Storage Explorer

Azure Storage Explorer can connect to Azurite:

1. Open Azure Storage Explorer
2. Click "Connect to Azure Storage"
3. Select "Attach to a local emulator"
4. Use default settings:
   - Display name: Local Storage Emulator
   - Blob endpoint: `http://127.0.0.1:10000/devstoreaccount1`
   - Queue endpoint: `http://127.0.0.1:10001/devstoreaccount1`
   - Table endpoint: `http://127.0.0.1:10002/devstoreaccount1`
5. Click "Next" → "Connect"

## Troubleshooting

### Azurite won't start

```bash
# Check if port is already in use
lsof -i :10000

# Kill existing process
docker stop cloudless-blob-azurite
docker rm cloudless-blob-azurite

# Restart
make azurite-start
```

### Tests fail with "connection refused"

```bash
# Verify Azurite is running
docker ps | grep azurite

# Check Azurite logs
make azurite-logs

# Ensure port 10000 is accessible
curl http://127.0.0.1:10000/devstoreaccount1
```

### Container creation fails

```bash
# Create container manually using curl
curl -X PUT "http://127.0.0.1:10000/devstoreaccount1/test-container?restype=container" \
  -H "x-ms-date: $(date -u +"%a, %d %b %Y %H:%M:%S GMT")" \
  -H "x-ms-version: 2021-08-06"
```

### Tests fail with "blob not found"

The test creates blobs on the fly, but if you're running individual tests:

```bash
# Ensure test container exists
./scripts/setup-test-container.sh

# Or create manually
az storage container create --name test-container \
  --connection-string "$AZURE_STORAGE_CONNECTION_STRING"
```

## CI/CD Integration

### GitHub Actions

```yaml
name: Test

on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest

    services:
      azurite:
        image: mcr.microsoft.com/azure-storage/azurite
        ports:
          - 10000:10000
          - 10001:10001
          - 10002:10002

    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'

      - name: Setup test container
        run: ./scripts/setup-test-container.sh

      - name: Run Azure tests
        run: make test-azure
```

### GitLab CI

```yaml
test:
  image: golang:1.21
  services:
    - name: mcr.microsoft.com/azure-storage/azurite
      alias: azurite
  variables:
    AZURE_STORAGE_ACCOUNT: devstoreaccount1
    AZURE_STORAGE_KEY: Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==
  script:
    - ./scripts/setup-test-container.sh
    - make test-azure
```

## Azurite vs Real Azure

| Feature | Azurite | Real Azure |
|---------|---------|-----------|
| **Cost** | Free | Pay per use |
| **Speed** | Fast (local) | Network latency |
| **Setup** | 1 command | Account creation |
| **Offline** | Works offline | Requires internet |
| **Features** | Most APIs | All APIs |
| **Limitations** | Some advanced features | None |

### Azurite Limitations

Azurite supports **most** Azure Blob Storage APIs, but some advanced features are not available:

- ❌ Blob versioning
- ❌ Blob lifecycle management
- ❌ Change feed
- ❌ Point-in-time restore
- ❌ Blob index tags
- ✅ Basic CRUD operations
- ✅ Metadata
- ✅ Block blobs
- ✅ Page blobs
- ✅ Append blobs
- ✅ Container operations
- ✅ SAS tokens

For our use case (basic blob CRUD), Azurite is **perfect**!

## Best Practices

1. **Always use Azurite for local development**
   - No costs
   - Fast iteration
   - Deterministic behavior

2. **Run integration tests in CI with Azurite**
   - No credentials needed
   - Fast builds
   - Reliable

3. **Use real Azure for staging/production validation**
   - Test actual performance
   - Verify advanced features
   - Production parity

4. **Clean up test data**
   ```bash
   # Tests create/delete blobs, but containers persist
   # Clean up containers after testing
   az storage container delete --name test-container \
     --connection-string "$AZURE_STORAGE_CONNECTION_STRING"
   ```

## Example Workflow

```bash
# 1. Start local development environment
make local-env-start

# 2. Develop feature
vim bucket-gateway/cloud.go

# 3. Run tests locally
make test-azure

# 4. Benchmark performance
make benchmark-azure

# 5. Test against real Azure (optional)
export AZURE_STORAGE_ACCOUNT=myaccount
export AZURE_STORAGE_KEY=mykey
make test-azure-real

# 6. Clean up
make local-env-stop
```

## Resources

- [Azurite Documentation](https://learn.microsoft.com/en-us/azure/storage/common/storage-use-azurite)
- [Azurite GitHub](https://github.com/Azure/Azurite)
- [Azure Storage REST API](https://learn.microsoft.com/en-us/rest/api/storageservices/)
- [Azure CLI Documentation](https://learn.microsoft.com/en-us/cli/azure/storage)

## Summary

✅ **Azurite is perfect for:**
- Local development
- Integration testing
- CI/CD pipelines
- Learning Azure Blob Storage

✅ **Our tests work with:**
- Azurite (default)
- Real Azure (with `USE_REAL_AZURE=true`)
- Both using the same code!

Get started in seconds:
```bash
make azurite-setup && make test-azure
```
