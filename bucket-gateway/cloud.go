package main

import (
	"github.com/tungle/logical_bucket/cloud_provider"
)

// Re-export types from cloud_provider module for backward compatibility
type (
	CloudManager   = cloud_provider.CloudManager
	CloudClient    = cloud_provider.CloudClient
	ObjectResult   = cloud_provider.ObjectResult
	PutResult      = cloud_provider.PutResult
	ListResult     = cloud_provider.ListResult
	ObjectInfo     = cloud_provider.ObjectInfo
	ObjectMetadata = cloud_provider.ObjectMetadata
)

// NewCloudManager creates a new CloudManager using the cloud_provider module
func NewCloudManager(configs []cloud_provider.CloudConfig) *CloudManager {
	return cloud_provider.NewCloudManager(configs)
}
