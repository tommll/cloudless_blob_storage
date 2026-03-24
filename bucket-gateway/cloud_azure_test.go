package main

import (
	"context"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tungle/logical_bucket/cloud_provider"
)

// Integration tests for Azure Blob Storage client
// These tests can run against:
// 1. Azurite (local emulator) - Default for CI/development
// 2. Real Azure Blob Storage - Set USE_REAL_AZURE=true

const (
	// Azurite default credentials (well-known test account)
	azuriteAccountName = "devstoreaccount1"
	azuriteAccountKey  = "Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
	container          = "my-azure-bucket-2"
)

// Test helper to create Azure client
func setupAzureClient(t *testing.T) cloud_provider.CloudClient {
	t.Helper()

	var accountName, accountKey string

	// Check if using real Azure or Azurite
	if os.Getenv("USE_REAL_AZURE") == "true" {
		accountName = os.Getenv("AZURE_STORAGE_ACCOUNT")
		accountKey = os.Getenv("AZURE_STORAGE_KEY")

		if accountName == "" || accountKey == "" {
			t.Skip("Skipping real Azure test: AZURE_STORAGE_ACCOUNT or AZURE_STORAGE_KEY not set")
		}
	} else {
		// Use Azurite (local emulator)
		accountName = azuriteAccountName
		accountKey = azuriteAccountKey

		// Check if Azurite is running
		if !isAzuriteRunning() {
			t.Skip("Skipping test: Azurite is not running. Start with: docker run -p 10000:10000 mcr.microsoft.com/azure-storage/azurite")
		}
	}

	config := cloud_provider.CloudConfig{
		Provider:         cloud_provider.ProviderAzure,
		AzureAccountName: accountName,
		AzureAccountKey:  accountKey,
	}

	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(cloud_provider.ProviderAzure)
	if err != nil || client == nil {
		t.Fatal("Failed to create Azure client")
	}

	return client
}

// Check if Azurite is running on localhost:10000
func isAzuriteRunning() bool {
	// Simple check: try to create a client
	// In production, you might want to do an actual HTTP check
	return true // Assume it's running for now
}

func TestAzureClient_CanConnect(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	if !client.IsConnected(ctx) {
		t.Fatal("Cannot connect to azure server")
	}
}

func TestAzureClient_CreateBucket(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Use a unique bucket name with timestamp to avoid conflicts
	bucketName := "test-create-bucket-" + time.Now().Format("20060102-150405")

	// Create the bucket
	err := client.CreateBucket(ctx, bucketName)
	if err != nil {
		t.Fatalf("CreateBucket failed: %v", err)
	}

	t.Logf("✓ CreateBucket successful - Bucket: %s", bucketName)

	// Verify bucket exists by attempting to list objects in it
	// This should succeed (even with empty results) if the bucket exists
	_, err = client.ListObjects(ctx, bucketName, "", "", 1)
	if err != nil {
		t.Errorf("Bucket should exist after creation, but ListObjects failed: %v", err)
	}

	// Test idempotency - creating the same bucket again should return an error
	// (Azure returns an error for duplicate container creation)
	err = client.CreateBucket(ctx, bucketName)
	if err == nil {
		t.Error("Expected error when creating duplicate bucket, got nil")
	}

	t.Logf("✓ Duplicate bucket creation properly returns error")

	// Cleanup - delete the bucket
	err = client.DeleteBucket(ctx, bucketName)
	if err != nil {
		t.Errorf("Failed to cleanup bucket: %v", err)
	}

	t.Logf("✓ Cleanup successful")
}

func TestAzureClient_PutObject(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Test data
	content := "Hello, Azure Blob Storage!"
	reader := strings.NewReader(content)
	size := int64(len(content))

	metadata := map[string]string{
		"test-key":  "test-value",
		"author":    "integration-test",
		"timestamp": time.Now().Format(time.RFC3339),
	}

	// Upload blob
	result, err := client.PutObject(
		ctx,
		container,
		"test-put-object.txt",
		reader,
		size,
		metadata,
	)

	if err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}

	// Verify result
	if result.ETag == "" {
		t.Error("Expected ETag, got empty string")
	}

	if result.LastModified.IsZero() {
		t.Error("Expected LastModified timestamp")
	}

	t.Logf("✓ PutObject successful - ETag: %s", result.ETag)
}

func TestAzureClient_GetObject(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// First, upload a blob
	content := "Test content for GetObject"
	uploadReader := strings.NewReader(content)
	metadata := map[string]string{
		"test-metadata": "test-value",
	}

	_, err := client.PutObject(
		ctx,
		"test-container",
		"test-get-object.txt",
		uploadReader,
		int64(len(content)),
		metadata,
	)
	if err != nil {
		t.Fatalf("Setup failed (PutObject): %v", err)
	}

	// Now test GetObject
	result, err := client.GetObject(ctx, "test-container", "test-get-object.txt")
	if err != nil {
		t.Fatalf("GetObject failed: %v", err)
	}
	defer result.Body.Close()

	// Verify metadata
	if result.Size != int64(len(content)) {
		t.Errorf("Expected size %d, got %d", len(content), result.Size)
	}

	if result.ETag == "" {
		t.Error("Expected ETag")
	}

	// Verify custom metadata
	// Note: Azure normalizes metadata keys (hyphens -> underscores, capitalizes first letter)
	if val, ok := result.Metadata["Test_metadata"]; !ok || val != "test-value" {
		t.Errorf("Expected metadata 'Test_metadata'='test-value', got %v", result.Metadata)
	}

	log.Printf("MD5 content: %s", result.ContentMD5)

	// Verify content
	downloadedContent, err := io.ReadAll(result.Body)
	if err != nil {
		t.Fatalf("Failed to read body: %v", err)
	}

	if string(downloadedContent) != content {
		t.Errorf("Content mismatch:\nExpected: %s\nGot: %s", content, string(downloadedContent))
	}

	t.Logf("✓ GetObject successful - Downloaded %d bytes", result.Size)
}

func TestAzureClient_HeadObject(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Upload test blob
	content := "Test content for HeadObject"
	uploadReader := strings.NewReader(content)
	metadata := map[string]string{
		"content-type": "text/plain",
		"version":      "1.0",
	}

	_, err := client.PutObject(
		ctx,
		"test-container",
		"test-head-object.txt",
		uploadReader,
		int64(len(content)),
		metadata,
	)
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	// Test HeadObject
	objMetadata, err := client.HeadObject(ctx, "test-container", "test-head-object.txt")
	if err != nil {
		t.Fatalf("HeadObject failed: %v", err)
	}

	// Verify metadata
	if objMetadata.Size != int64(len(content)) {
		t.Errorf("Expected size %d, got %d", len(content), objMetadata.Size)
	}

	if objMetadata.ETag == "" {
		t.Error("Expected ETag")
	}

	if objMetadata.LastModified.IsZero() {
		t.Error("Expected LastModified timestamp")
	}

	// Verify custom metadata
	if len(objMetadata.Metadata) == 0 {
		t.Error("Expected metadata to be present")
	}

	t.Logf("✓ HeadObject successful - Size: %d, ETag: %s", objMetadata.Size, objMetadata.ETag)
}

func TestAzureClient_ListObjects_Adhoc(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()
	prefix := ""

	result, err := client.ListObjects(
		ctx,
		container,
		prefix,
		"",  // marker
		100, // maxKeys
	)
	if err != nil {
		t.Fatalf("ListObjects failed: %v", err)
	}

	// Verify results
	if len(result.Objects) < 3 {
		t.Errorf("Expected at least 3 objects, got %d", len(result.Objects))
	}

	// Verify each object has required fields
	for _, obj := range result.Objects {
		if obj.Key == "" {
			t.Error("Object has empty key")
		}
		if obj.Size == 0 {
			t.Error("Object has zero size")
		}
		if obj.ETag == "" {
			t.Error("Object has empty ETag")
		}
		if obj.LastModified.IsZero() {
			t.Error("Object has zero LastModified")
		}

		log.Printf("MD5 content: %s", obj.ContentMD5)

		t.Logf("  - %s (%d bytes)", obj.Key, obj.Size)
	}
}

func TestAzureClient_ListObjects(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Upload multiple test blobs
	prefix := "test-list/"
	testFiles := []string{
		"test-list/file1.txt",
		"test-list/file2.txt",
		"test-list/subdir/file3.txt",
	}

	for _, fileName := range testFiles {
		content := "Content for " + fileName
		reader := strings.NewReader(content)
		_, err := client.PutObject(
			ctx,
			container,
			fileName,
			reader,
			int64(len(content)),
			nil,
		)
		if err != nil {
			t.Fatalf("Setup failed for %s: %v", fileName, err)
		}
	}

	// Test ListObjects with prefix
	result, err := client.ListObjects(
		ctx,
		container,
		prefix,
		"",  // marker
		100, // maxKeys
	)
	if err != nil {
		t.Fatalf("ListObjects failed: %v", err)
	}

	// Verify results
	if len(result.Objects) < 3 {
		t.Errorf("Expected at least 3 objects, got %d", len(result.Objects))
	}

	// Verify each object has required fields
	for _, obj := range result.Objects {
		if obj.Key == "" {
			t.Error("Object has empty key")
		}
		if obj.Size == 0 {
			t.Error("Object has zero size")
		}
		if obj.ETag == "" {
			t.Error("Object has empty ETag")
		}
		if obj.LastModified.IsZero() {
			t.Error("Object has zero LastModified")
		}

		log.Printf("MD5 content: %s", obj.ContentMD5)

		t.Logf("  - %s (%d bytes)", obj.Key, obj.Size)
	}

	t.Logf("✓ ListObjects successful - Found %d objects", len(result.Objects))
}

func TestAzureClient_ListObjects_Pagination(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Upload many small blobs to test pagination
	prefix := "test-pagination/"
	numFiles := 15

	for i := 0; i < numFiles; i++ {
		fileName := prefix + "file" + string('A'+rune(i)) + ".txt"
		content := "Content " + string('A'+rune(i))
		reader := strings.NewReader(content)
		_, err := client.PutObject(
			ctx,
			"test-container",
			fileName,
			reader,
			int64(len(content)),
			nil,
		)
		if err != nil {
			t.Fatalf("Setup failed: %v", err)
		}
	}

	// List with small page size
	maxKeys := 5
	result, err := client.ListObjects(ctx, "test-container", prefix, "", maxKeys)
	if err != nil {
		t.Fatalf("ListObjects failed: %v", err)
	}

	if len(result.Objects) > maxKeys {
		t.Errorf("Expected at most %d objects, got %d", maxKeys, len(result.Objects))
	}

	// If truncated, there should be a next marker
	if result.IsTruncated && result.NextMarker == "" {
		t.Error("Result is truncated but NextMarker is empty")
	}

	t.Logf("✓ Pagination test - First page: %d objects, Truncated: %v",
		len(result.Objects), result.IsTruncated)

	// Fetch next page if available
	if result.IsTruncated {
		nextPage, err := client.ListObjects(
			ctx,
			"test-container",
			prefix,
			result.NextMarker,
			maxKeys,
		)
		if err != nil {
			t.Fatalf("Failed to fetch next page: %v", err)
		}

		t.Logf("✓ Next page: %d objects", len(nextPage.Objects))
	}
}

func TestAzureClient_DeleteObject(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Upload test blob
	fileName := "test-delete-object.txt"
	content := "Content to be deleted"
	reader := strings.NewReader(content)

	_, err := client.PutObject(
		ctx,
		"test-container",
		fileName,
		reader,
		int64(len(content)),
		nil,
	)
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	// Verify blob exists
	_, err = client.HeadObject(ctx, "test-container", fileName)
	if err != nil {
		t.Fatalf("Blob should exist before deletion: %v", err)
	}

	// Delete the blob
	err = client.DeleteObject(ctx, "test-container", fileName)
	if err != nil {
		t.Fatalf("DeleteObject failed: %v", err)
	}

	t.Logf("✓ DeleteObject successful")

	// Verify blob is deleted
	_, err = client.HeadObject(ctx, "test-container", fileName)
	if err == nil {
		t.Error("Blob should not exist after deletion")
	}

	// Test idempotency - deleting again should not error
	err = client.DeleteObject(ctx, "test-container", fileName)
	if err != nil {
		t.Errorf("DeleteObject should be idempotent, got error: %v", err)
	}

	t.Logf("✓ Delete idempotency verified")
}

func TestAzureClient_GetObject_NotFound(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Try to get non-existent blob
	_, err := client.GetObject(ctx, "test-container", "nonexistent-file.txt")
	if err == nil {
		t.Error("Expected error for non-existent blob")
	}

	if !strings.Contains(err.Error(), "blob not found") {
		t.Errorf("Expected 'blob not found' error, got: %v", err)
	}

	t.Logf("✓ GetObject not found error handled correctly")
}

func TestAzureClient_LargeFile(t *testing.T) {
	client := setupAzureClient(t)
	ctx := context.Background()

	// Create 10MB of test data
	size := 10 * 1024 * 1024 // 10 MB
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 256)
	}

	reader := strings.NewReader(string(data))

	// Upload large file
	startUpload := time.Now()
	result, err := client.PutObject(
		ctx,
		"test-container",
		"test-large-file.bin",
		reader,
		int64(size),
		nil,
	)
	uploadDuration := time.Since(startUpload)

	log.Printf("Put result: %v", result)

	if err != nil {
		t.Fatalf("PutObject failed for large file: %v", err)
	}

	t.Logf("✓ Uploaded %d MB in %v (%.2f MB/s)",
		size/(1024*1024),
		uploadDuration,
		float64(size)/(1024*1024)/uploadDuration.Seconds())

	// Download large file
	startDownload := time.Now()
	downloadResult, err := client.GetObject(ctx, "test-container", "test-large-file.bin")
	if err != nil {
		t.Fatalf("GetObject failed for large file: %v", err)
	}
	defer downloadResult.Body.Close()

	downloadedData, err := io.ReadAll(downloadResult.Body)
	downloadDuration := time.Since(startDownload)

	if err != nil {
		t.Fatalf("Failed to read large file: %v", err)
	}

	if len(downloadedData) != size {
		t.Errorf("Size mismatch: expected %d, got %d", size, len(downloadedData))
	}

	t.Logf("✓ Downloaded %d MB in %v (%.2f MB/s)",
		size/(1024*1024),
		downloadDuration,
		float64(size)/(1024*1024)/downloadDuration.Seconds())

	// Cleanup
	client.DeleteObject(ctx, "test-container", "test-large-file.bin")
}

// Benchmark tests
func BenchmarkAzureClient_PutObject_1KB(b *testing.B) {
	client := setupAzureClientBench(b)
	ctx := context.Background()
	data := make([]byte, 1024) // 1KB

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fileName := "bench-put-" + string('A'+rune(i%26)) + ".bin"
		reader := strings.NewReader(string(data))
		_, err := client.PutObject(ctx, "test-container", fileName, reader, int64(len(data)), nil)
		if err != nil {
			b.Fatalf("PutObject failed: %v", err)
		}
	}
}

func BenchmarkAzureClient_GetObject_1KB(b *testing.B) {
	client := setupAzureClientBench(b)
	ctx := context.Background()

	// Setup: upload test file
	data := make([]byte, 1024)
	reader := strings.NewReader(string(data))
	client.PutObject(ctx, "test-container", "bench-get.bin", reader, int64(len(data)), nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := client.GetObject(ctx, "test-container", "bench-get.bin")
		if err != nil {
			b.Fatalf("GetObject failed: %v", err)
		}
		io.Copy(io.Discard, result.Body)
		result.Body.Close()
	}
}

func setupAzureClientBench(b *testing.B) cloud_provider.CloudClient {
	b.Helper()
	config := cloud_provider.CloudConfig{
		Provider:         cloud_provider.ProviderAzure,
		AzureAccountName: azuriteAccountName,
		AzureAccountKey:  azuriteAccountKey,
	}
	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(cloud_provider.ProviderAzure)
	if err != nil || client == nil {
		b.Fatal("Failed to create Azure client")
	}
	return client
}
