package cloud_provider

import (
	"context"
	"errors"
	"io"
	"time"
)

// CloudProvider represents supported cloud providers
type CloudProvider string

const (
	ProviderAWS   CloudProvider = "aws"
	ProviderAzure CloudProvider = "azure"
	ProviderGCP   CloudProvider = "gcp"
)

// CloudManager manages connections to multiple cloud providers
type CloudManager struct {
	clients map[CloudProvider]CloudClient
}

// CloudClient interface for cloud storage operations
type CloudClient interface {
	IsConnected(ctx context.Context) bool
	CreateBucket(ctx context.Context, bucket string) error
	GetObject(ctx context.Context, bucket, key string) (*ObjectResult, error)
	PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, metadata map[string]string) (*PutResult, error)
	DeleteObject(ctx context.Context, bucket, key string) error
	DeleteBucket(ctx context.Context, bucket string) error
	ListObjects(ctx context.Context, bucket, prefix, marker string, maxKeys int) (*ListResult, error)
	HeadObject(ctx context.Context, bucket, key string) (*ObjectMetadata, error)
}

// ObjectResult represents a retrieved object
type ObjectResult struct {
	Body         io.ReadCloser
	Size         int64
	ContentType  string
	ETag         string
	ContentMD5   string
	Metadata     map[string]string
	LastModified time.Time
}

// PutResult represents upload result
type PutResult struct {
	ContentMD5   string
	ETag         string
	VersionID    string
	LastModified time.Time
}

// ListResult represents list operation result
type ListResult struct {
	Objects        []ObjectInfo
	IsTruncated    bool
	NextMarker     string
	CommonPrefixes []string
}

// ObjectInfo represents object metadata in list
type ObjectInfo struct {
	Key          string
	Size         int64
	ETag         string
	ContentMD5   string
	LastModified time.Time
}

// ObjectMetadata represents object metadata
type ObjectMetadata struct {
	Size         int64
	ContentType  string
	ETag         string
	LastModified time.Time
	Metadata     map[string]string
}

// CloudConfig represents configuration for a cloud provider
type CloudConfig struct {
	Provider CloudProvider `yaml:"provider"`

	// Azure-specific configuration
	AzureAccountName string `yaml:"azureAccountName,omitempty"`
	AzureAccountKey  string `yaml:"azureAccountKey,omitempty"`
	AzureEndpoint    string `yaml:"azureEndpoint,omitempty"`

	// AWS-specific configuration
	AWSEndpoint        string `yaml:"awsEndpoint,omitempty"`
	AWSRegion          string `yaml:"awsRegion,omitempty"`
	AWSAccessKeyID     string `yaml:"awsAccessKeyID,omitempty"`
	AWSSecretAccessKey string `yaml:"awsSecretAccessKey,omitempty"`

	// GCP-specific configuration
	GCPProjectID       string `yaml:"gcpProjectID,omitempty"`
	GCPCredentialsFile string `yaml:"gcpCredentialsFile,omitempty"`
}

// NewCloudManager creates a new CloudManager with the given configurations
func NewCloudManager(configs []CloudConfig) *CloudManager {
	cm := &CloudManager{
		clients: make(map[CloudProvider]CloudClient),
	}

	for _, config := range configs {
		switch config.Provider {
		case ProviderAWS:
			cm.clients[ProviderAWS] = newAWSClient(config)
		case ProviderAzure:
			cm.clients[ProviderAzure] = newAzureClient(config)
		case ProviderGCP:
			cm.clients[ProviderGCP] = newGCPClient(config)
		}
	}

	return cm
}

// GetClient returns the cloud client for the specified provider
func (cm *CloudManager) GetClient(provider CloudProvider) (CloudClient, error) {
	client, ok := cm.clients[provider]
	if !ok {
		return nil, errors.New("unsupported cloud provider")
	}
	return client, nil
}

// Helper function to safely dereference string pointers
func getString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
