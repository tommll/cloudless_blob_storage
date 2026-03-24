package cloud_provider

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/service"
)

// AzureClient implements CloudClient for Azure Blob Storage
type AzureClient struct {
	serviceClient *azblob.Client
	accountName   string
}

func newAzureClient(config CloudConfig) *AzureClient {
	// Create credential from account key
	credential, err := azblob.NewSharedKeyCredential(config.AzureAccountName, config.AzureAccountKey)
	if err != nil {
		// Log error but don't fail initialization
		// In production, use proper logging
		fmt.Printf("Failed to create Azure credential: %v\n", err)
		return &AzureClient{accountName: config.AzureAccountName}
	}

	// Determine service URL (Azurite vs production Azure)
	var serviceURL string
	if config.AzureAccountName == "devstoreaccount1" {
		// Azurite local emulator endpoint
		serviceURL = "http://127.0.0.1:10000/devstoreaccount1"
	} else {
		// Production Azure Blob Storage endpoint
		serviceURL = fmt.Sprintf("https://%s.blob.core.windows.net/", config.AzureAccountName)
	}

	// Create service client
	serviceClient, err := azblob.NewClientWithSharedKeyCredential(serviceURL, credential, nil)
	if err != nil {
		fmt.Printf("Failed to create Azure service client: %v\n", err)
		return &AzureClient{accountName: config.AzureAccountName}
	}

	return &AzureClient{
		serviceClient: serviceClient,
		accountName:   config.AzureAccountName,
	}
}

func (c *AzureClient) IsConnected(ctx context.Context) bool {
	if c.serviceClient == nil {
		return false
	}

	_, err := c.serviceClient.ServiceClient().GetAccountInfo(ctx, &service.GetAccountInfoOptions{})
	return err == nil
}

// CreateBucket creates a new container (bucket)
func (c *AzureClient) CreateBucket(ctx context.Context, bucket string) error {
	if c.serviceClient == nil {
		return errors.New("azure client not initialized")
	}

	_, err := c.serviceClient.CreateContainer(ctx, bucket, nil)
	if err != nil {
		return fmt.Errorf("failed to create container: %w", err)
	}
	return nil
}

func (c *AzureClient) DeleteBucket(ctx context.Context, bucket string) error {
	if c.serviceClient == nil {
		return errors.New("azure client not initialized")
	}

	_, err := c.serviceClient.DeleteContainer(ctx, bucket, nil)
	if err != nil {
		return fmt.Errorf("failed to delete container: %w", err)
	}
	return nil
}

// GetObject retrieves an object from the bucket
func (c *AzureClient) GetObject(ctx context.Context, bucket, key string) (*ObjectResult, error) {
	if c.serviceClient == nil {
		return nil, errors.New("azure client not initialized")
	}

	// Get blob client
	blobClient := c.serviceClient.ServiceClient().NewContainerClient(bucket).NewBlobClient(key)

	// Download blob
	downloadResponse, err := blobClient.DownloadStream(ctx, nil)
	if err != nil {
		if bloberror.HasCode(err, bloberror.BlobNotFound) {
			return nil, fmt.Errorf("blob not found: %s/%s", bucket, key)
		}
		return nil, fmt.Errorf("failed to download blob: %w", err)
	}

	// Extract metadata
	metadata := make(map[string]string)
	if downloadResponse.Metadata != nil {
		for k, v := range downloadResponse.Metadata {
			if v != nil {
				metadata[k] = *v
			}
		}
	}

	// Build result
	result := &ObjectResult{
		Body:        downloadResponse.Body,
		Size:        *downloadResponse.ContentLength,
		ContentType: getString(downloadResponse.ContentType),
		ETag:        getString((*string)(downloadResponse.ETag)),
		ContentMD5:  hex.EncodeToString(downloadResponse.BlobContentMD5),
		Metadata:    metadata,
	}

	if downloadResponse.LastModified != nil {
		result.LastModified = *downloadResponse.LastModified
	}

	return result, nil
}

// PutObject uploads an object to the bucket
func (c *AzureClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, metadata map[string]string) (*PutResult, error) {
	if c.serviceClient == nil {
		return nil, errors.New("azure client not initialized")
	}

	// Get block blob client
	blobClient := c.serviceClient.ServiceClient().NewContainerClient(bucket).NewBlockBlobClient(key)

	// Convert metadata to Azure format
	// Azure metadata keys must be valid C# identifiers (no hyphens allowed)
	// Replace hyphens with underscores for compatibility
	azureMetadata := make(map[string]*string)
	for k, v := range metadata {
		val := v
		// Normalize key: replace hyphens with underscores
		normalizedKey := normalizeAzureMetadataKey(k)
		azureMetadata[normalizedKey] = &val
	}

	// Read body content to calculate MD5
	// Note: We need to consume the entire body to calculate MD5
	bodyBytes, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	// Calculate MD5 hash
	contentHash := md5.Sum(bodyBytes)
	contentMD5 := contentHash[:]

	// Upload blob
	uploadOptions := &blockblob.UploadStreamOptions{
		Metadata: azureMetadata,
		HTTPHeaders: &blob.HTTPHeaders{
			BlobContentMD5: contentMD5,
		},
	}

	uploadResponse, err := blobClient.UploadStream(ctx, bytes.NewReader(bodyBytes), uploadOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to upload blob: %w", err)
	}

	result := &PutResult{
		ETag:       getString((*string)(uploadResponse.ETag)),
		ContentMD5: hex.EncodeToString(contentMD5[:]),
	}

	if uploadResponse.LastModified != nil {
		result.LastModified = *uploadResponse.LastModified
	}

	return result, nil
}

// DeleteObject deletes an object from the bucket
func (c *AzureClient) DeleteObject(ctx context.Context, bucket, key string) error {
	if c.serviceClient == nil {
		return errors.New("azure client not initialized")
	}

	// Get blob client
	blobClient := c.serviceClient.ServiceClient().NewContainerClient(bucket).NewBlobClient(key)

	// Delete blob
	_, err := blobClient.Delete(ctx, nil)
	if err != nil {
		if bloberror.HasCode(err, bloberror.BlobNotFound) {
			// Already deleted - idempotent
			return nil
		}
		return fmt.Errorf("failed to delete blob: %w", err)
	}

	return nil
}

// ListObjects lists objects in the bucket
func (c *AzureClient) ListObjects(ctx context.Context, bucket, prefix, marker string, maxKeys int) (*ListResult, error) {
	if c.serviceClient == nil {
		return nil, errors.New("azure client not initialized")
	}

	// Get container client
	containerClient := c.serviceClient.ServiceClient().NewContainerClient(bucket)

	// Set up list options
	maxResults := int32(maxKeys)
	listOptions := &container.ListBlobsFlatOptions{
		MaxResults: &maxResults,
	}

	if prefix != "" {
		listOptions.Prefix = &prefix
	}

	if marker != "" {
		listOptions.Marker = &marker
	}

	// List blobs
	pager := containerClient.NewListBlobsFlatPager(listOptions)

	result := &ListResult{
		Objects: make([]ObjectInfo, 0),
	}

	// Get first page only (S3-compatible behavior)
	if pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list blobs: %w", err)
		}

		// Convert blob items to ObjectInfo
		for _, blobItem := range page.Segment.BlobItems {
			if blobItem.Name == nil || blobItem.Properties == nil {
				continue
			}

			objInfo := ObjectInfo{
				Key:        *blobItem.Name,
				Size:       *blobItem.Properties.ContentLength,
				ETag:       getString((*string)(blobItem.Properties.ETag)),
				ContentMD5: hex.EncodeToString(blobItem.Properties.ContentMD5),
			}

			if blobItem.Properties.LastModified != nil {
				objInfo.LastModified = *blobItem.Properties.LastModified
			}

			result.Objects = append(result.Objects, objInfo)
		}

		// Check if truncated
		if page.NextMarker != nil && *page.NextMarker != "" {
			result.IsTruncated = true
			result.NextMarker = *page.NextMarker
		}
	}

	return result, nil
}

// HeadObject retrieves object metadata
func (c *AzureClient) HeadObject(ctx context.Context, bucket, key string) (*ObjectMetadata, error) {
	if c.serviceClient == nil {
		return nil, errors.New("azure client not initialized")
	}

	// Get blob client
	blobClient := c.serviceClient.ServiceClient().NewContainerClient(bucket).NewBlobClient(key)

	// Get blob properties
	props, err := blobClient.GetProperties(ctx, nil)
	if err != nil {
		if bloberror.HasCode(err, bloberror.BlobNotFound) {
			return nil, fmt.Errorf("blob not found: %s/%s", bucket, key)
		}
		return nil, fmt.Errorf("failed to get blob properties: %w", err)
	}

	// Extract metadata
	metadata := make(map[string]string)
	if props.Metadata != nil {
		for k, v := range props.Metadata {
			if v != nil {
				metadata[k] = *v
			}
		}
	}

	result := &ObjectMetadata{
		Size:        *props.ContentLength,
		ContentType: getString(props.ContentType),
		ETag:        getString((*string)(props.ETag)),
		Metadata:    metadata,
	}

	if props.LastModified != nil {
		result.LastModified = *props.LastModified
	}

	return result, nil
}

// normalizeAzureMetadataKey converts metadata keys to be Azure-compatible
// Azure metadata keys must be valid C# identifiers (letters, digits, underscores only)
// This function replaces hyphens with underscores for cross-provider compatibility
func normalizeAzureMetadataKey(key string) string {
	// Replace hyphens with underscores
	normalized := ""
	for _, ch := range key {
		if ch == '-' {
			normalized += "_"
		} else {
			normalized += string(ch)
		}
	}
	return normalized
}
