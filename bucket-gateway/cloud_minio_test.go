package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tungle/logical_bucket/cloud_provider"
)

// TestMinIOConnectivity tests connectivity to the MinIO container
func TestMinIOConnectivity(t *testing.T) {
	// Set up environment variables for MinIO connection
	// These should match the docker-compose.yml configuration
	if os.Getenv("AWS_ENDPOINT") == "" {
		os.Setenv("AWS_ENDPOINT", "http://localhost:9000")
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") == "" {
		os.Setenv("AWS_ACCESS_KEY_ID", "minioadmin")
	}
	if os.Getenv("AWS_SECRET_ACCESS_KEY") == "" {
		os.Setenv("AWS_SECRET_ACCESS_KEY", "minioadmin")
	}
	if os.Getenv("AWS_REGION") == "" {
		os.Setenv("AWS_REGION", "us-east-1")
	}
	if os.Getenv("TEST_AWS_BUCKET") == "" {
		os.Setenv("TEST_AWS_BUCKET", "test-minio-connectivity")
	}

	// Create AWS client configuration
	config := cloud_provider.CloudConfig{
		Provider:           cloud_provider.ProviderAWS,
		AWSEndpoint:        os.Getenv("AWS_ENDPOINT"),
		AWSRegion:          os.Getenv("AWS_REGION"),
		AWSAccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
		AWSSecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
	}

	// Initialize the AWS/MinIO client using cloud_provider
	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(cloud_provider.ProviderAWS)
	if err != nil {
		t.Fatalf("Failed to create MinIO client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Test bucket name - use a unique name to avoid conflicts
	testBucket := os.Getenv("TEST_AWS_BUCKET")
	testKey := "test-object.txt"
	testContent := "Hello from MinIO connectivity test!"

	t.Run("CreateBucket", func(t *testing.T) {
		err := client.CreateBucket(ctx, testBucket)
		if err != nil {
			if strings.Contains(err.Error(), "you already own it") {
				t.Logf("Warning: bucket already exist: %v", err)
			} else {
				t.Logf("Warning: Could not create bucket: %v", err)
			}
		} else {
			t.Logf("✓ Bucket '%s' created", testBucket)
		}
	})

	t.Run("PutObject", func(t *testing.T) {
		reader := bytes.NewReader([]byte(testContent))
		result, err := client.PutObject(ctx, testBucket, testKey, reader, int64(len(testContent)), nil)
		if err != nil {
			t.Fatalf("Failed to put object: %v", err)
		}
		t.Logf("✓ Object uploaded successfully. ETag: %s", result.ETag)
	})

	t.Run("HeadObject", func(t *testing.T) {
		metadata, err := client.HeadObject(ctx, testBucket, testKey)
		if err != nil {
			t.Fatalf("Failed to head object: %v", err)
		}
		t.Logf("✓ Object exists. Size: %d bytes, LastModified: %v", metadata.Size, metadata.LastModified)

		if metadata.Size != int64(len(testContent)) {
			t.Errorf("Expected size %d, got %d", len(testContent), metadata.Size)
		}
	})

	t.Run("GetObject", func(t *testing.T) {
		result, err := client.GetObject(ctx, testBucket, testKey)
		if err != nil {
			t.Fatalf("Failed to get object: %v", err)
		}
		defer result.Body.Close()

		// Read the content
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(result.Body)
		if err != nil {
			t.Fatalf("Failed to read object content: %v", err)
		}

		downloadedContent := buf.String()
		if downloadedContent != testContent {
			t.Errorf("Content mismatch. Expected: %q, Got: %q", testContent, downloadedContent)
		} else {
			t.Logf("✓ Object content matches: %q", downloadedContent)
		}
	})

	t.Run("ListObjects", func(t *testing.T) {
		result, err := client.ListObjects(ctx, testBucket, "", "", 10)
		if err != nil {
			t.Fatalf("Failed to list objects: %v", err)
		}

		found := false
		for _, obj := range result.Objects {
			t.Logf("  - %s (size: %d bytes)", obj.Key, obj.Size)
			if obj.Key == testKey {
				found = true
			}
		}

		if !found {
			t.Errorf("Expected to find object %q in list", testKey)
		} else {
			t.Logf("✓ Found %d object(s) in bucket", len(result.Objects))
		}
	})

	t.Run("DeleteObject", func(t *testing.T) {
		err := client.DeleteObject(ctx, testBucket, testKey)
		if err != nil {
			t.Fatalf("Failed to delete object: %v", err)
		}
		t.Logf("✓ Object deleted successfully")
	})

	t.Run("VerifyDeleted", func(t *testing.T) {
		_, err := client.HeadObject(ctx, testBucket, testKey)
		if err == nil {
			t.Error("Expected object to be deleted, but it still exists")
		} else {
			t.Logf("✓ Verified object is deleted")
		}
	})
}

// TestMinIOConnectionFailure tests behavior when MinIO is not available
func TestMinIOConnectionFailure(t *testing.T) {
	t.Skip("Skipping connection failure test - requires MinIO to be down")

	// Set up invalid endpoint
	config := cloud_provider.CloudConfig{
		Provider:           cloud_provider.ProviderAWS,
		AWSRegion:          "us-east-1",
		AWSAccessKeyID:     "invalid",
		AWSSecretAccessKey: "invalid",
	}

	manager := cloud_provider.NewCloudManager([]cloud_provider.CloudConfig{config})
	client, err := manager.GetClient(cloud_provider.ProviderAWS)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = client.ListObjects(ctx, "test-bucket", "", "", 10)
	if err == nil {
		t.Error("Expected error when connecting to invalid endpoint, got nil")
	} else {
		t.Logf("✓ Correctly received error: %v", err)
	}
}
