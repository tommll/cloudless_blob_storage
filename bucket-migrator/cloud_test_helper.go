package migrator

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// MinIOClient implements CloudClient for MinIO (S3-compatible)
type MinIOClient struct {
	client   *s3.Client
	endpoint string
}

func newMinIOClient(endpoint, accessKey, secretKey, region string) (*MinIOClient, error) {
	// Create custom HTTP client that bypasses proxy for localhost
	httpClient := &http.Client{
		Transport: &http.Transport{
			Proxy: nil, // Disable proxy completely for local testing
		},
	}

	// Create custom endpoint resolver for MinIO
	customResolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL:               endpoint,
			HostnameImmutable: true,
			SigningRegion:     region,
		}, nil
	})

	// Load config with custom credentials, endpoint, and HTTP client
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(region),
		config.WithEndpointResolverWithOptions(customResolver),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithHTTPClient(httpClient),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// Create S3 client with path-style addressing (required for MinIO)
	s3Client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true
	})

	return &MinIOClient{
		client:   s3Client,
		endpoint: endpoint,
	}, nil
}

func (m *MinIOClient) GetObject(ctx context.Context, bucket, key string) (*ObjectResult, error) {
	output, err := m.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get object: %w", err)
	}

	result := &ObjectResult{
		Body:     output.Body,
		Size:     *output.ContentLength,
		Metadata: output.Metadata,
	}

	return result, nil
}

func (m *MinIOClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, metadata map[string]string) (*PutResult, error) {
	output, err := m.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          body,
		ContentLength: aws.Int64(size),
		Metadata:      metadata,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to put object: %w", err)
	}

	result := &PutResult{
		ETag: aws.ToString(output.ETag),
	}

	return result, nil
}

func (m *MinIOClient) ListObjects(ctx context.Context, bucket, prefix, marker string, maxKeys int) ([]*ObjectInfo, string, error) {
	input := &s3.ListObjectsV2Input{
		Bucket:  aws.String(bucket),
		MaxKeys: aws.Int32(int32(maxKeys)),
	}

	if prefix != "" {
		input.Prefix = aws.String(prefix)
	}

	if marker != "" {
		input.ContinuationToken = aws.String(marker)
	}

	output, err := m.client.ListObjectsV2(ctx, input)
	if err != nil {
		return nil, "", fmt.Errorf("failed to list objects: %w", err)
	}

	objects := make([]*ObjectInfo, 0, len(output.Contents))
	for _, obj := range output.Contents {
		objects = append(objects, &ObjectInfo{
			Key:  aws.ToString(obj.Key),
			Size: *obj.Size,
			ETag: aws.ToString(obj.ETag),
		})
	}

	nextMarker := ""
	if output.NextContinuationToken != nil {
		nextMarker = *output.NextContinuationToken
	}

	return objects, nextMarker, nil
}

// AzuriteClient wraps AzureClient for Azurite testing
type AzuriteClient struct {
	client      *azblob.Client
	accountName string
}

func newAzuriteClient(endpoint, accountName, accountKey string) (*AzuriteClient, error) {
	// Create credential
	credential, err := azblob.NewSharedKeyCredential(accountName, accountKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create credential: %w", err)
	}

	// Create client with custom endpoint
	serviceURL := endpoint
	if !strings.HasPrefix(serviceURL, "http") {
		serviceURL = "http://" + serviceURL
	}

	client, err := azblob.NewClientWithSharedKeyCredential(serviceURL, credential, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create azurite client: %w", err)
	}

	return &AzuriteClient{
		client:      client,
		accountName: accountName,
	}, nil
}

func (a *AzuriteClient) GetObject(ctx context.Context, bucket, key string) (*ObjectResult, error) {
	blobClient := a.client.ServiceClient().NewContainerClient(bucket).NewBlobClient(key)

	downloadResponse, err := blobClient.DownloadStream(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to download blob: %w", err)
	}

	metadata := make(map[string]string)
	if downloadResponse.Metadata != nil {
		for k, v := range downloadResponse.Metadata {
			if v != nil {
				metadata[k] = *v
			}
		}
	}

	result := &ObjectResult{
		Body:     downloadResponse.Body,
		Size:     *downloadResponse.ContentLength,
		Metadata: metadata,
	}

	return result, nil
}

func (a *AzuriteClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, metadata map[string]string) (*PutResult, error) {
	blobClient := a.client.ServiceClient().NewContainerClient(bucket).NewBlockBlobClient(key)

	azureMetadata := make(map[string]*string)
	for k, v := range metadata {
		val := v
		azureMetadata[k] = &val
	}

	uploadResponse, err := blobClient.UploadStream(ctx, body, &blockblob.UploadStreamOptions{
		Metadata: azureMetadata,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upload blob: %w", err)
	}

	result := &PutResult{
		ETag: getString((*string)(uploadResponse.ETag)),
	}

	return result, nil
}

func (a *AzuriteClient) ListObjects(ctx context.Context, bucket, prefix, marker string, maxKeys int) ([]*ObjectInfo, string, error) {
	containerClient := a.client.ServiceClient().NewContainerClient(bucket)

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

	pager := containerClient.NewListBlobsFlatPager(listOptions)

	objects := make([]*ObjectInfo, 0)
	nextMarker := ""

	if pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, "", fmt.Errorf("failed to list blobs: %w", err)
		}

		for _, blobItem := range page.Segment.BlobItems {
			if blobItem.Name == nil || blobItem.Properties == nil {
				continue
			}

			objects = append(objects, &ObjectInfo{
				Key:  *blobItem.Name,
				Size: *blobItem.Properties.ContentLength,
				ETag: getString((*string)(blobItem.Properties.ETag)),
			})
		}

		if page.NextMarker != nil && *page.NextMarker != "" {
			nextMarker = *page.NextMarker
		}
	}

	return objects, nextMarker, nil
}

func getString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
