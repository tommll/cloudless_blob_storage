# Azure Blob Storage Client Implementation

## Overview

The Azure client provides full integration with Azure Blob Storage, implementing all CloudClient interface methods with production-ready features.

## Features Implemented

✅ **GetObject** - Download blobs with metadata
✅ **PutObject** - Upload blobs with streaming support
✅ **DeleteObject** - Idempotent blob deletion
✅ **ListObjects** - S3-compatible listing with pagination
✅ **HeadObject** - Get blob metadata without downloading

## Architecture

```go
type AzureClient struct {
    serviceClient *azblob.Client      // Azure Blob Service Client
    accountName   string               // Storage account name
}
```

### Key Components

1. **Service Client** - `azblob.Client`
   - Single client for all container operations
   - Uses shared key authentication
   - Supports connection pooling

2. **Container Client** - Per-container operations
   - Created on-demand from service client
   - Represents Azure Blob container (S3 bucket equivalent)

3. **Blob Client** - Per-blob operations
   - Block blob client for uploads
   - Blob client for downloads and metadata

## Configuration

### Environment Variables (Preferred)

```bash
export AZURE_STORAGE_ACCOUNT=atomsstorageaccount
export AZURE_STORAGE_KEY=base64encodedkey==
```

### Programmatic Configuration

```go
config := CloudConfig{
    Provider:         ProviderAzure,
    AzureAccountName: "atomsstorageaccount",
    AzureAccountKey:  "base64encodedkey==",
}

client := newAzureClient(config)
```

## Usage Examples

### 1. Download a Blob (GetObject)

```go
ctx := context.Background()
result, err := azureClient.GetObject(ctx, "my-container", "path/to/file.txt")
if err != nil {
    log.Fatalf("Download failed: %v", err)
}
defer result.Body.Close()

// Read blob content
data, _ := io.ReadAll(result.Body)
fmt.Printf("Downloaded %d bytes\n", result.Size)
fmt.Printf("Content-Type: %s\n", result.ContentType)
fmt.Printf("ETag: %s\n", result.ETag)
fmt.Printf("Last Modified: %s\n", result.LastModified)

// Access custom metadata
for key, value := range result.Metadata {
    fmt.Printf("Metadata[%s]: %s\n", key, value)
}
```

### 2. Upload a Blob (PutObject)

```go
data := strings.NewReader("Hello, Azure Blob Storage!")
size := int64(len("Hello, Azure Blob Storage!"))

metadata := map[string]string{
    "author":      "bucket-gateway",
    "environment": "production",
    "version":     "1.0",
}

result, err := azureClient.PutObject(
    ctx,
    "my-container",
    "uploads/hello.txt",
    data,
    size,
    metadata,
)

if err != nil {
    log.Fatalf("Upload failed: %v", err)
}

fmt.Printf("Uploaded successfully!\n")
fmt.Printf("ETag: %s\n", result.ETag)
fmt.Printf("Last Modified: %s\n", result.LastModified)
```

### 3. List Blobs (ListObjects)

```go
result, err := azureClient.ListObjects(
    ctx,
    "my-container",
    "logs/2024/",  // prefix
    "",            // marker (for pagination)
    1000,          // maxKeys
)

if err != nil {
    log.Fatalf("List failed: %v", err)
}

fmt.Printf("Found %d objects\n", len(result.Objects))

for _, obj := range result.Objects {
    fmt.Printf("- %s (%d bytes, %s)\n",
        obj.Key,
        obj.Size,
        obj.LastModified.Format(time.RFC3339))
}

// Handle pagination
if result.IsTruncated {
    fmt.Printf("More results available. Next marker: %s\n", result.NextMarker)

    // Fetch next page
    nextPage, _ := azureClient.ListObjects(
        ctx,
        "my-container",
        "logs/2024/",
        result.NextMarker,  // Use marker from previous result
        1000,
    )
}
```

### 4. Delete a Blob (DeleteObject)

```go
err := azureClient.DeleteObject(ctx, "my-container", "temp/old-file.txt")
if err != nil {
    log.Fatalf("Delete failed: %v", err)
}

fmt.Println("Blob deleted successfully")

// Deleting again is idempotent (no error)
err = azureClient.DeleteObject(ctx, "my-container", "temp/old-file.txt")
// err == nil (blob already deleted)
```

### 5. Get Blob Metadata (HeadObject)

```go
metadata, err := azureClient.HeadObject(ctx, "my-container", "data/file.csv")
if err != nil {
    log.Fatalf("Head failed: %v", err)
}

fmt.Printf("Size: %d bytes\n", metadata.Size)
fmt.Printf("Content-Type: %s\n", metadata.ContentType)
fmt.Printf("ETag: %s\n", metadata.ETag)
fmt.Printf("Last Modified: %s\n", metadata.LastModified)

// Check if blob exists without downloading
if metadata.Size > 0 {
    fmt.Println("Blob exists")
}
```

## Error Handling

### Blob Not Found

```go
result, err := azureClient.GetObject(ctx, "my-container", "nonexistent.txt")
if err != nil {
    if strings.Contains(err.Error(), "blob not found") {
        fmt.Println("Blob does not exist")
    } else {
        log.Fatalf("Unexpected error: %v", err)
    }
}
```

### Container Not Found

```go
// Azure automatically handles container-not-found errors
result, err := azureClient.ListObjects(ctx, "nonexistent-container", "", "", 100)
if err != nil {
    // Error will indicate container doesn't exist
    log.Printf("Container error: %v", err)
}
```

### Authentication Errors

```go
// If credentials are invalid, operations will fail with auth error
_, err := azureClient.GetObject(ctx, "my-container", "file.txt")
if err != nil {
    if strings.Contains(err.Error(), "authentication") {
        fmt.Println("Check AZURE_STORAGE_ACCOUNT and AZURE_STORAGE_KEY")
    }
}
```

## Azure-Specific Features

### 1. Container Naming (vs S3 Buckets)

Azure uses **containers** (equivalent to S3 buckets):

```go
// In S3 terminology:
// Bucket: "my-bucket"
// Key: "folder/file.txt"

// In Azure terminology:
// Container: "my-bucket"
// Blob: "folder/file.txt"

// Our implementation abstracts this:
azureClient.GetObject(ctx, "container-name", "blob-name")
```

### 2. Metadata Handling

Azure metadata keys:
- Are case-insensitive
- Must be valid HTTP headers
- Are prefixed with `x-ms-meta-` internally (SDK handles this)

```go
metadata := map[string]string{
    "Author": "John Doe",  // Stored as x-ms-meta-author
    "Version": "1.0",      // Stored as x-ms-meta-version
}
```

### 3. ETag Format

Azure ETags include quotes:
```
AWS S3:    abc123def456
Azure:     "0x8DBF123456789AB"
```

Our implementation strips quotes for consistency.

### 4. Blob Types

Azure supports three blob types:
- **Block Blob** - General purpose (our implementation)
- **Page Blob** - For VHD files
- **Append Blob** - For log files

We use **Block Blob** for S3 compatibility.

## Performance Optimizations

### 1. Streaming Uploads

```go
// UploadStream automatically handles large files
// Chunks data into blocks and uploads in parallel
reader := openLargeFile()
result, err := azureClient.PutObject(ctx, container, key, reader, size, nil)
```

### 2. Connection Pooling

The Azure SDK automatically:
- Reuses HTTP connections
- Pools connections across requests
- Implements exponential backoff

### 3. Pagination Efficiency

```go
// Only fetch what you need
result, _ := azureClient.ListObjects(ctx, container, prefix, marker, 100)

// Process incrementally
for _, obj := range result.Objects {
    processObject(obj)
}
```

## Comparison: Azure vs S3

| Feature | Azure Blob | AWS S3 | Our Implementation |
|---------|-----------|---------|-------------------|
| **Container/Bucket** | Container | Bucket | "bucket" parameter |
| **Object/Blob** | Blob | Object | "key" parameter |
| **Metadata** | x-ms-meta-* | x-amz-meta-* | Abstracted |
| **ETag Format** | Quoted | Unquoted | Normalized |
| **List Pagination** | NextMarker | NextMarker | Compatible |
| **Auth** | Shared Key / SAS | Access Key / SigV4 | Shared Key |

## Integration with Gateway

The Azure client integrates seamlessly with the bucket-gateway:

```go
// In handler.go
func (h *GatewayHandler) GetObject(w http.ResponseWriter, r *http.Request) {
    // 1. Get route (logical → physical mapping)
    route, _ := h.routing.GetRoute(ctx, logicalBucket)

    // 2. Get cloud client (AWS, Azure, or GCP)
    client, _ := h.cloudManager.GetClient(route.Provider)

    // 3. Fetch object (same interface for all clouds!)
    obj, _ := client.GetObject(ctx, route.PhysicalName, key)

    // 4. Stream to client
    io.Copy(w, obj.Body)
}
```

## Testing

### Manual Testing

```bash
# Set credentials
export AZURE_STORAGE_ACCOUNT=atomsstorageaccount
export AZURE_STORAGE_KEY=your-key-here

# Run gateway
cd bucket-gateway
go run main.go

# Test with curl (S3 API!)
curl http://localhost:8083/my-container/test.txt
```

### Unit Testing

```go
func TestAzureClientGetObject(t *testing.T) {
    client := newAzureClient(CloudConfig{
        Provider:         ProviderAzure,
        AzureAccountName: "testaccount",
        AzureAccountKey:  "testkey",
    })

    result, err := client.GetObject(context.Background(), "test", "file.txt")
    // Assert result...
}
```

## Troubleshooting

### Issue: "Failed to create Azure credential"

**Cause:** Invalid account name or key

**Solution:**
```bash
# Verify credentials
az storage account keys list \
    --account-name atomsstorageaccount \
    --query '[0].value' -o tsv
```

### Issue: "Blob not found"

**Cause:** Container or blob doesn't exist

**Solution:**
```bash
# List containers
az storage container list --account-name atomsstorageaccount

# List blobs
az storage blob list \
    --container-name my-container \
    --account-name atomsstorageaccount
```

### Issue: "Authentication failed"

**Cause:** Expired SAS token or incorrect key

**Solution:**
- Use Shared Key (account key), not SAS token
- Regenerate account key if compromised
- Check firewall rules on storage account

### Issue: "Container access denied"

**Cause:** Network security rules

**Solution:**
```bash
# Allow access from your IP
az storage account network-rule add \
    --account-name atomsstorageaccount \
    --ip-address $(curl -s ifconfig.me)
```

## Security Best Practices

1. **Use Managed Identity** (when running in Azure)
   ```go
   // Future implementation
   credential, _ := azidentity.NewDefaultAzureCredential(nil)
   serviceClient, _ := azblob.NewClient(serviceURL, credential, nil)
   ```

2. **Rotate Keys Regularly**
   ```bash
   az storage account keys renew \
       --account-name atomsstorageaccount \
       --key primary
   ```

3. **Enable HTTPS Only**
   ```bash
   az storage account update \
       --name atomsstorageaccount \
       --https-only true
   ```

4. **Use Private Endpoints**
   - Disable public access
   - Access via VNet only

5. **Enable Soft Delete**
   ```bash
   az storage blob service-properties delete-policy update \
       --account-name atomsstorageaccount \
       --enable true \
       --days-retained 7
   ```

## Migration Considerations

When migrating from S3 to Azure:

1. **ETags Change** - Don't rely on ETag format
2. **Metadata Keys** - Case-insensitive in Azure
3. **Max Upload Size** - 5 TB (vs 5 GB in S3 single PUT)
4. **Throughput Limits** - 20,000 req/s per container

Our implementation handles these automatically!

## Next Steps

- [ ] Implement AWS S3 client
- [ ] Implement GCP Storage client
- [ ] Add Managed Identity support
- [ ] Add SAS token support
- [ ] Implement server-side copy for migrations
- [ ] Add multipart upload support
- [ ] Add blob versioning support

## Resources

- [Azure Blob Storage SDK for Go](https://pkg.go.dev/github.com/Azure/azure-sdk-for-go/sdk/storage/azblob)
- [Azure Storage Documentation](https://learn.microsoft.com/en-us/azure/storage/)
- [Azure Blob REST API](https://learn.microsoft.com/en-us/rest/api/storageservices/blob-service-rest-api)
