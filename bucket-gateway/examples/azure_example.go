package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"
)

// This example demonstrates how to use the Azure Blob Storage client
// Make sure to set these environment variables:
//   export AZURE_STORAGE_ACCOUNT=your-account-name
//   export AZURE_STORAGE_KEY=your-account-key

func main() {
	fmt.Println("Azure Blob Storage Client Example")
	fmt.Println("==================================\n")

	// Get credentials from environment
	accountName := os.Getenv("AZURE_STORAGE_ACCOUNT")
	accountKey := os.Getenv("AZURE_STORAGE_KEY")

	if accountName == "" || accountKey == "" {
		log.Fatal("Please set AZURE_STORAGE_ACCOUNT and AZURE_STORAGE_KEY environment variables")
	}

	// Create Azure client (import from parent directory in real usage)
	config := CloudConfig{
		Provider:         "azure",
		AzureAccountName: accountName,
		AzureAccountKey:  accountKey,
	}

	client := newAzureClient(config)
	ctx := context.Background()

	// Test container name (replace with your container)
	containerName := "test-container"

	fmt.Println("Testing Azure Blob Storage operations...\n")

	// 1. Upload a blob
	fmt.Println("1. Uploading blob...")
	uploadExample(ctx, client, containerName)

	// 2. Download blob
	fmt.Println("\n2. Downloading blob...")
	downloadExample(ctx, client, containerName)

	// 3. List blobs
	fmt.Println("\n3. Listing blobs...")
	listExample(ctx, client, containerName)

	// 4. Get blob metadata
	fmt.Println("\n4. Getting blob metadata...")
	headExample(ctx, client, containerName)

	// 5. Delete blob
	fmt.Println("\n5. Deleting blob...")
	deleteExample(ctx, client, containerName)

	fmt.Println("\n✅ All operations completed successfully!")
}

func uploadExample(ctx context.Context, client *AzureClient, container string) {
	content := "Hello from Azure Blob Storage!\nTimestamp: " + time.Now().Format(time.RFC3339)
	reader := strings.NewReader(content)
	size := int64(len(content))

	metadata := map[string]string{
		"author":      "azure-example",
		"environment": "test",
		"version":     "1.0",
	}

	result, err := client.PutObject(
		ctx,
		container,
		"examples/hello.txt",
		reader,
		size,
		metadata,
	)

	if err != nil {
		log.Fatalf("Upload failed: %v", err)
	}

	fmt.Printf("   ✓ Uploaded successfully!\n")
	fmt.Printf("   ETag: %s\n", result.ETag)
	fmt.Printf("   Last Modified: %s\n", result.LastModified.Format(time.RFC3339))
}

func downloadExample(ctx context.Context, client *AzureClient, container string) {
	result, err := client.GetObject(ctx, container, "examples/hello.txt")
	if err != nil {
		log.Fatalf("Download failed: %v", err)
	}
	defer result.Body.Close()

	// Read content
	data, err := io.ReadAll(result.Body)
	if err != nil {
		log.Fatalf("Failed to read body: %v", err)
	}

	fmt.Printf("   ✓ Downloaded %d bytes\n", result.Size)
	fmt.Printf("   Content-Type: %s\n", result.ContentType)
	fmt.Printf("   ETag: %s\n", result.ETag)
	fmt.Printf("   Content:\n   %s\n", indent(string(data)))

	// Display metadata
	if len(result.Metadata) > 0 {
		fmt.Println("   Metadata:")
		for key, value := range result.Metadata {
			fmt.Printf("     - %s: %s\n", key, value)
		}
	}
}

func listExample(ctx context.Context, client *AzureClient, container string) {
	result, err := client.ListObjects(
		ctx,
		container,
		"examples/", // prefix
		"",          // marker
		10,          // maxKeys
	)

	if err != nil {
		log.Fatalf("List failed: %v", err)
	}

	fmt.Printf("   ✓ Found %d objects\n", len(result.Objects))

	for i, obj := range result.Objects {
		fmt.Printf("   [%d] %s\n", i+1, obj.Key)
		fmt.Printf("       Size: %s\n", formatBytes(obj.Size))
		fmt.Printf("       ETag: %s\n", obj.ETag)
		fmt.Printf("       Modified: %s\n", obj.LastModified.Format(time.RFC3339))
	}

	if result.IsTruncated {
		fmt.Printf("   More results available (next marker: %s)\n", result.NextMarker)
	}
}

func headExample(ctx context.Context, client *AzureClient, container string) {
	metadata, err := client.HeadObject(ctx, container, "examples/hello.txt")
	if err != nil {
		log.Fatalf("Head failed: %v", err)
	}

	fmt.Printf("   ✓ Blob metadata retrieved\n")
	fmt.Printf("   Size: %s\n", formatBytes(metadata.Size))
	fmt.Printf("   Content-Type: %s\n", metadata.ContentType)
	fmt.Printf("   ETag: %s\n", metadata.ETag)
	fmt.Printf("   Last Modified: %s\n", metadata.LastModified.Format(time.RFC3339))

	if len(metadata.Metadata) > 0 {
		fmt.Println("   Custom Metadata:")
		for key, value := range metadata.Metadata {
			fmt.Printf("     - %s: %s\n", key, value)
		}
	}
}

func deleteExample(ctx context.Context, client *AzureClient, container string) {
	err := client.DeleteObject(ctx, container, "examples/hello.txt")
	if err != nil {
		log.Fatalf("Delete failed: %v", err)
	}

	fmt.Printf("   ✓ Blob deleted successfully\n")

	// Verify deletion (should fail with not found)
	_, err = client.HeadObject(ctx, container, "examples/hello.txt")
	if err != nil {
		if strings.Contains(err.Error(), "blob not found") {
			fmt.Printf("   ✓ Verified: blob no longer exists\n")
		} else {
			log.Fatalf("Unexpected error: %v", err)
		}
	}
}

// Helper functions

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func indent(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = "   " + line
	}
	return strings.Join(lines, "\n")
}

// Placeholder types - in real usage, these would be imported from parent package

type CloudProvider string

const ProviderAzure CloudProvider = "azure"

type CloudConfig struct {
	Provider         CloudProvider
	AzureAccountName string
	AzureAccountKey  string
}

// AzureClient would be imported from ../cloud.go
// For this example, we're showing the structure
type AzureClient struct {
	// Implementation would be imported
}

func newAzureClient(config CloudConfig) *AzureClient {
	// In real usage: import from parent package
	return &AzureClient{}
}

func (c *AzureClient) GetObject(ctx context.Context, bucket, key string) (*ObjectResult, error) {
	// Implementation in ../cloud.go
	return nil, nil
}

func (c *AzureClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, metadata map[string]string) (*PutResult, error) {
	// Implementation in ../cloud.go
	return nil, nil
}

func (c *AzureClient) DeleteObject(ctx context.Context, bucket, key string) error {
	// Implementation in ../cloud.go
	return nil
}

func (c *AzureClient) ListObjects(ctx context.Context, bucket, prefix, marker string, maxKeys int) (*ListResult, error) {
	// Implementation in ../cloud.go
	return nil, nil
}

func (c *AzureClient) HeadObject(ctx context.Context, bucket, key string) (*ObjectMetadata, error) {
	// Implementation in ../cloud.go
	return nil, nil
}

type ObjectResult struct {
	Body         io.ReadCloser
	Size         int64
	ContentType  string
	ETag         string
	Metadata     map[string]string
	LastModified time.Time
}

type PutResult struct {
	ETag         string
	LastModified time.Time
}

type ListResult struct {
	Objects     []ObjectInfo
	IsTruncated bool
	NextMarker  string
}

type ObjectInfo struct {
	Key          string
	Size         int64
	ETag         string
	LastModified time.Time
}

type ObjectMetadata struct {
	Size         int64
	ContentType  string
	ETag         string
	LastModified time.Time
	Metadata     map[string]string
}
