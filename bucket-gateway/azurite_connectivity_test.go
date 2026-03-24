package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tungle/logical_bucket/cloud_provider"
)

// =============================================================================
// Azurite Connectivity Tests
// =============================================================================
// Simple tests to verify connectivity to the Azurite container.
//
// These tests check:
// 1. Azurite container is reachable
// 2. Can create Azure blob client
// 3. Can perform basic operations (create container, upload, download, delete)
//
// Prerequisites:
//   - Azurite container must be running: docker-compose up -d azurite
//
// Proxy Configuration:
//   These tests automatically bypass any configured proxy for localhost
//   connections by setting NO_PROXY in the HTTP transport.
// =============================================================================

const (
	azuriteEndpoint = "http://127.0.0.1:10000"
	testTimeout     = 10 * time.Second
)

// TestAzurite_Connectivity tests basic connectivity to Azurite
func TestAzurite_Connectivity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	t.Log("Testing Azurite connectivity...")

	// Step 1: Check if Azurite is reachable via HTTP
	if !isAzuriteReachable(t) {
		t.Fatal("❌ Azurite is not reachable. Start with: docker-compose up -d azurite")
	}
	t.Log("✓ Azurite endpoint is reachable")

	// Step 2: Create Azure client
	client := createTestAzureClient(t)
	t.Log("✓ Azure client created successfully")

	// Step 3: Test basic operations
	containerName := fmt.Sprintf("test-connectivity-%d", time.Now().Unix())

	// Create container first
	t.Logf("Creating container '%s'...", containerName)
	err := client.CreateBucket(ctx, containerName)
	if err != nil {
		t.Fatalf("❌ Failed to create container: %v", err)
	}
	t.Logf("✓ Container created successfully")

	testContent := "Azurite connectivity test content"
	testKey := "connectivity-test.txt"

	t.Logf("Uploading test blob to container '%s'...", containerName)
	putResult, err := client.PutObject(
		ctx,
		containerName,
		testKey,
		strings.NewReader(testContent),
		int64(len(testContent)),
		map[string]string{"test": "connectivity"},
	)
	if err != nil {
		t.Fatalf("❌ Failed to upload blob: %v", err)
	}
	t.Logf("✓ Blob uploaded successfully (ETag: %s)", putResult.ETag)

	// Verify we can read it back
	t.Log("Downloading test blob...")
	getResult, err := client.GetObject(ctx, containerName, testKey)
	if err != nil {
		t.Fatalf("❌ Failed to download blob: %v", err)
	}
	defer getResult.Body.Close()

	// Read and verify content
	buf := make([]byte, len(testContent))
	n, err := getResult.Body.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("❌ Failed to read blob content: %v", err)
	}

	downloadedContent := string(buf[:n])
	if downloadedContent != testContent {
		t.Errorf("❌ Content mismatch. Expected: '%s', Got: '%s'", testContent, downloadedContent)
	}
	t.Log("✓ Blob downloaded and verified successfully")

	// Clean up
	t.Log("Cleaning up test blob...")
	if err := client.DeleteObject(ctx, containerName, testKey); err != nil {
		t.Logf("⚠ Warning: Failed to delete test blob: %v", err)
	} else {
		t.Log("✓ Test blob deleted")
	}

	t.Log("\n✅ All connectivity tests passed!")
}

// TestAzurite_QuickCheck performs a quick health check
func TestAzurite_QuickCheck(t *testing.T) {
	t.Log("Running quick health check...")

	if !isAzuriteReachable(t) {
		t.Fatal("❌ Azurite is not running on http://127.0.0.1:10000")
	}

	t.Log("✅ Azurite is running and reachable")
}

// TestAzurite_ClientCreation tests Azure client creation
func TestAzurite_ClientCreation(t *testing.T) {
	t.Skip("Skipping test that accesses internal AzureClient details - needs refactoring")

	t.Log("Testing Azure client creation...")

	config := cloud_provider.CloudConfig{
		Provider:         cloud_provider.ProviderAzure,
		AzureAccountName: azuriteAccountName,
		AzureAccountKey:  azuriteAccountKey,
	}

	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(cloud_provider.ProviderAzure)
	if err != nil || client == nil {
		t.Fatal("❌ Failed to create Azure client")
	}

	t.Log("✅ Azure client created successfully")
}

// TestAzurite_MultipleOperations tests multiple operations in sequence
func TestAzurite_MultipleOperations(t *testing.T) {
	ctx := context.Background()
	client := createTestAzureClient(t)
	containerName := fmt.Sprintf("test-multi-%d", time.Now().Unix())

	// Create container first
	t.Logf("Creating container '%s'...", containerName)
	err := client.CreateBucket(ctx, containerName)
	if err != nil {
		t.Fatalf("❌ Failed to create container: %v", err)
	}
	t.Log("✓ Container created")

	operations := []struct {
		name string
		fn   func() error
	}{
		{
			name: "Upload file 1",
			fn: func() error {
				_, err := client.PutObject(
					ctx,
					containerName,
					"file1.txt",
					strings.NewReader("content 1"),
					9,
					nil,
				)
				return err
			},
		},
		{
			name: "Upload file 2",
			fn: func() error {
				_, err := client.PutObject(
					ctx,
					containerName,
					"file2.txt",
					strings.NewReader("content 2"),
					9,
					nil,
				)
				return err
			},
		},
		{
			name: "Upload file 3",
			fn: func() error {
				_, err := client.PutObject(
					ctx,
					containerName,
					"file3.txt",
					strings.NewReader("content 3"),
					9,
					nil,
				)
				return err
			},
		},
		{
			name: "List objects",
			fn: func() error {
				result, err := client.ListObjects(ctx, containerName, "", "", 100)
				if err != nil {
					return err
				}
				if len(result.Objects) != 3 {
					return fmt.Errorf("expected 3 objects, got %d", len(result.Objects))
				}
				return nil
			},
		},
		{
			name: "Delete file 1",
			fn: func() error {
				return client.DeleteObject(ctx, containerName, "file1.txt")
			},
		},
		{
			name: "Verify deletion",
			fn: func() error {
				result, err := client.ListObjects(ctx, containerName, "", "", 100)
				if err != nil {
					return err
				}
				if len(result.Objects) != 2 {
					return fmt.Errorf("expected 2 objects after deletion, got %d", len(result.Objects))
				}
				return nil
			},
		},
	}

	for i, op := range operations {
		t.Logf("[%d/%d] %s...", i+1, len(operations), op.name)
		if err := op.fn(); err != nil {
			t.Fatalf("❌ Operation '%s' failed: %v", op.name, err)
		}
		t.Logf("  ✓ %s succeeded", op.name)
	}

	t.Log("\n✅ All operations completed successfully!")
}

// Helper functions

// isAzuriteReachable checks if Azurite is running by making an HTTP request
func isAzuriteReachable(t *testing.T) bool {
	t.Helper()

	// Create HTTP client with NO_PROXY to bypass any configured proxy
	transport := &http.Transport{
		Proxy: nil, // Bypass proxy for localhost
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
	}

	// Try to connect to Azurite health endpoint
	// Azurite doesn't have a dedicated health endpoint, so we check service endpoint
	url := azuriteEndpoint + "/" + azuriteAccountName + "?restype=service&comp=properties"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Logf("Failed to create request: %v", err)
		return false
	}

	// Add authentication header (simplified)
	req.Header.Set("x-ms-version", "2021-08-06")

	resp, err := client.Do(req)
	if err != nil {
		t.Logf("HTTP request failed: %v", err)
		t.Logf("Make sure Azurite is running: docker-compose up -d azurite")
		return false
	}
	defer resp.Body.Close()

	// Accept any response (even errors) as long as we can connect
	// Azurite is running if we get ANY HTTP response
	return true
}

// createTestAzureClient creates an Azure client configured for Azurite
func createTestAzureClient(t *testing.T) cloud_provider.CloudClient {
	t.Helper()

	config := cloud_provider.CloudConfig{
		Provider:         cloud_provider.ProviderAzure,
		AzureAccountName: azuriteAccountName,
		AzureAccountKey:  azuriteAccountKey,
	}

	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(cloud_provider.ProviderAzure)
	if err != nil || client == nil {
		t.Fatal("Failed to create Azure client")
	}

	return client
}
