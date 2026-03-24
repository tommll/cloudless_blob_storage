package cloud_provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// AWSClient implements CloudClient for AWS S3 and MinIO
type AWSClient struct {
	minioClient *minio.Client
	region      string
	endpoint    string
}

func newAWSClient(config CloudConfig) *AWSClient {
	// Parse endpoint to get host and determine SSL
	var endpointHost string
	var useSSL bool

	if config.AWSEndpoint != "" {
		// Remove protocol from endpoint
		endpointHost = strings.TrimPrefix(config.AWSEndpoint, "http://")
		endpointHost = strings.TrimPrefix(endpointHost, "https://")
		useSSL = strings.HasPrefix(config.AWSEndpoint, "https://")
	} else {
		// Default to AWS S3
		endpointHost = "s3.amazonaws.com"
		useSSL = true
	}

	// Create MinIO client
	minioClient, err := minio.New(endpointHost, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AWSAccessKeyID, config.AWSSecretAccessKey, ""),
		Secure: useSSL,
		Region: config.AWSRegion,
	})
	if err != nil {
		fmt.Printf("Error creating MinIO client: %v\n", err)
		return &AWSClient{region: config.AWSRegion, endpoint: config.AWSEndpoint}
	}

	return &AWSClient{
		minioClient: minioClient,
		region:      config.AWSRegion,
		endpoint:    config.AWSEndpoint,
	}
}

func (c *AWSClient) IsConnected(ctx context.Context) bool {
	if c.minioClient == nil {
		return false
	}

	return c.minioClient.IsOnline()
}

// CreateBucket creates a new bucket
func (c *AWSClient) CreateBucket(ctx context.Context, bucket string) error {
	if c.minioClient == nil {
		return errors.New("MinIO client not initialized")
	}

	err := c.minioClient.MakeBucket(ctx, bucket, minio.MakeBucketOptions{
		Region: c.region,
	})
	return err
}

func (c *AWSClient) DeleteBucket(ctx context.Context, bucket string) error {
	if c.minioClient == nil {
		return errors.New("MinIO client not initialized")
	}

	err := c.minioClient.RemoveBucket(ctx, bucket)
	return err
}

// GetObject retrieves an object from the bucket
func (c *AWSClient) GetObject(ctx context.Context, bucket, key string) (*ObjectResult, error) {
	if c.minioClient == nil {
		return nil, errors.New("MinIO client not initialized")
	}

	object, err := c.minioClient.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get object: %w", err)
	}

	// Get object info for metadata
	stat, err := object.Stat()
	if err != nil {
		object.Close()
		return nil, fmt.Errorf("failed to stat object: %w", err)
	}

	return &ObjectResult{
		Body:         object,
		Size:         stat.Size,
		ContentType:  stat.ContentType,
		ETag:         stat.ETag,
		ContentMD5:   stat.ETag,
		Metadata:     stat.UserMetadata,
		LastModified: stat.LastModified,
	}, nil
}

// PutObject uploads an object to the bucket
func (c *AWSClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, metadata map[string]string) (*PutResult, error) {
	if c.minioClient == nil {
		return nil, errors.New("MinIO client not initialized")
	}

	uploadInfo, err := c.minioClient.PutObject(ctx, bucket, key, body, size, minio.PutObjectOptions{
		UserMetadata: metadata,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to put object: %w", err)
	}

	return &PutResult{
		ContentMD5:   uploadInfo.ETag,
		ETag:         uploadInfo.ETag,
		VersionID:    uploadInfo.VersionID,
		LastModified: time.Now(),
	}, nil
}

// DeleteObject deletes an object from the bucket
func (c *AWSClient) DeleteObject(ctx context.Context, bucket, key string) error {
	if c.minioClient == nil {
		return errors.New("MinIO client not initialized")
	}

	err := c.minioClient.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete object: %w", err)
	}
	return nil
}

// ListObjects lists objects in the bucket
func (c *AWSClient) ListObjects(ctx context.Context, bucket, prefix, marker string, maxKeys int) (*ListResult, error) {
	if c.minioClient == nil {
		return nil, errors.New("MinIO client not initialized")
	}

	opts := minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: false,
	}

	if maxKeys > 0 {
		opts.MaxKeys = maxKeys
	}

	if marker != "" {
		opts.StartAfter = marker
	}

	objects := make([]ObjectInfo, 0)
	objectCh := c.minioClient.ListObjects(ctx, bucket, opts)

	for object := range objectCh {
		if object.Err != nil {
			return nil, fmt.Errorf("failed to list objects: %w", object.Err)
		}

		objects = append(objects, ObjectInfo{
			Key:          object.Key,
			Size:         object.Size,
			ETag:         object.ETag,
			ContentMD5:   object.ETag,
			LastModified: object.LastModified,
		})
	}

	// Note: MinIO Go client doesn't directly expose IsTruncated and NextMarker
	// in the same way as AWS SDK. For pagination, you'd need to check if
	// the number of results equals maxKeys.
	isTruncated := false
	nextMarker := ""
	if maxKeys > 0 && len(objects) == maxKeys {
		isTruncated = true
		if len(objects) > 0 {
			nextMarker = objects[len(objects)-1].Key
		}
	}

	return &ListResult{
		Objects:        objects,
		IsTruncated:    isTruncated,
		NextMarker:     nextMarker,
		CommonPrefixes: []string{},
	}, nil
}

// HeadObject retrieves object metadata
func (c *AWSClient) HeadObject(ctx context.Context, bucket, key string) (*ObjectMetadata, error) {
	if c.minioClient == nil {
		return nil, errors.New("MinIO client not initialized")
	}

	stat, err := c.minioClient.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to head object: %w", err)
	}

	return &ObjectMetadata{
		Size:         stat.Size,
		ContentType:  stat.ContentType,
		ETag:         stat.ETag,
		LastModified: stat.LastModified,
		Metadata:     stat.UserMetadata,
	}, nil
}
