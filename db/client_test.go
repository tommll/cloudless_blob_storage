package db

import (
	"context"
	"os"
	"testing"
	"time"
)

// getTestConfig returns a database config for testing
func getTestConfig() Config {
	return Config{
		Host:     getEnv("POSTGRES_HOST", "localhost"),
		Port:     5432,
		User:     getEnv("POSTGRES_USER", "routing"),
		Password: getEnv("POSTGRES_PASSWORD", "password"),
		Database: getEnv("POSTGRES_DB", "routing"),
		SSLMode:  "disable",
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// TestNewClient tests creating a new database client
func TestNewClient(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	// Test ping
	ctx := context.Background()
	if err := client.Ping(ctx); err != nil {
		t.Fatalf("Failed to ping database: %v", err)
	}
}

// TestInitSchema tests schema initialization
func TestInitSchema(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.InitSchema(ctx); err != nil {
		t.Fatalf("Failed to initialize schema: %v", err)
	}

	// Verify table exists by attempting to query it
	routes, err := client.ListRoutes(ctx)
	if err != nil {
		t.Fatalf("Failed to list routes after schema init: %v", err)
	}

	t.Logf("Schema initialized successfully, found %d routes", len(routes))
}

// TestUpsertRoute tests inserting and updating routes
func TestUpsertRoute(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Initialize schema
	if err := client.InitSchema(ctx); err != nil {
		t.Fatalf("Failed to initialize schema: %v", err)
	}

	// Clean up test data
	testLogicalName := "test-bucket-" + time.Now().Format("20060102150405")
	defer func() {
		client.DeleteRoute(ctx, testLogicalName)
	}()

	// Test insert
	route := Route{
		LogicalName:  testLogicalName,
		Provider:     "aws",
		PhysicalName: "aws-atoms-test-bucket-123",
		Region:       "us-east-1",
		ReadOnly:     false,
	}

	if err := client.UpsertRoute(ctx, route); err != nil {
		t.Fatalf("Failed to insert route: %v", err)
	}

	// Verify insert
	retrieved, err := client.GetRoute(ctx, testLogicalName)
	if err != nil {
		t.Fatalf("Failed to get route: %v", err)
	}

	if retrieved == nil {
		t.Fatal("Route not found after insert")
	}

	if retrieved.LogicalName != route.LogicalName {
		t.Errorf("Expected logical name %s, got %s", route.LogicalName, retrieved.LogicalName)
	}
	if retrieved.Provider != route.Provider {
		t.Errorf("Expected provider %s, got %s", route.Provider, retrieved.Provider)
	}
	if retrieved.PhysicalName != route.PhysicalName {
		t.Errorf("Expected physical name %s, got %s", route.PhysicalName, retrieved.PhysicalName)
	}
	if retrieved.Region != route.Region {
		t.Errorf("Expected region %s, got %s", route.Region, retrieved.Region)
	}
	if retrieved.ReadOnly != route.ReadOnly {
		t.Errorf("Expected read_only %v, got %v", route.ReadOnly, retrieved.ReadOnly)
	}

	t.Logf("Inserted route: %+v", retrieved)

	// Test update (including setting read-only to true)
	route.Provider = "gcp"
	route.PhysicalName = "gcp-atoms-test-bucket-456"
	route.Region = "us-central1"
	route.ReadOnly = true

	if err := client.UpsertRoute(ctx, route); err != nil {
		t.Fatalf("Failed to update route: %v", err)
	}

	// Verify update
	updated, err := client.GetRoute(ctx, testLogicalName)
	if err != nil {
		t.Fatalf("Failed to get updated route: %v", err)
	}

	if updated.Provider != "gcp" {
		t.Errorf("Expected provider gcp, got %s", updated.Provider)
	}
	if updated.PhysicalName != "gcp-atoms-test-bucket-456" {
		t.Errorf("Expected physical name gcp-atoms-test-bucket-456, got %s", updated.PhysicalName)
	}
	if !updated.ReadOnly {
		t.Errorf("Expected read_only true, got %v", updated.ReadOnly)
	}

	t.Logf("Updated route: %+v", updated)
}

// TestGetRoute tests retrieving a route
func TestGetRoute(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Initialize schema
	if err := client.InitSchema(ctx); err != nil {
		t.Fatalf("Failed to initialize schema: %v", err)
	}

	// Test getting non-existent route
	route, err := client.GetRoute(ctx, "non-existent-bucket")
	if err != nil {
		t.Fatalf("Failed to get route: %v", err)
	}

	if route != nil {
		t.Error("Expected nil route for non-existent bucket")
	}
}

// TestDeleteRoute tests deleting a route
func TestDeleteRoute(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Initialize schema
	if err := client.InitSchema(ctx); err != nil {
		t.Fatalf("Failed to initialize schema: %v", err)
	}

	// Insert a test route
	testLogicalName := "test-delete-bucket-" + time.Now().Format("20060102150405")
	route := Route{
		LogicalName:  testLogicalName,
		Provider:     "aws",
		PhysicalName: "aws-atoms-test-delete-123",
		Region:       "us-east-1",
	}

	if err := client.UpsertRoute(ctx, route); err != nil {
		t.Fatalf("Failed to insert route: %v", err)
	}

	// Delete the route
	if err := client.DeleteRoute(ctx, testLogicalName); err != nil {
		t.Fatalf("Failed to delete route: %v", err)
	}

	// Verify deletion
	retrieved, err := client.GetRoute(ctx, testLogicalName)
	if err != nil {
		t.Fatalf("Failed to get route after deletion: %v", err)
	}

	if retrieved != nil {
		t.Error("Expected route to be deleted")
	}

	// Test deleting non-existent route
	if err := client.DeleteRoute(ctx, "non-existent-bucket"); err == nil {
		t.Error("Expected error when deleting non-existent route")
	}
}

// TestListRoutes tests listing all routes
func TestListRoutes(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Initialize schema
	if err := client.InitSchema(ctx); err != nil {
		t.Fatalf("Failed to initialize schema: %v", err)
	}

	// Insert test routes
	timestamp := time.Now().Format("20060102150405")
	testRoutes := []Route{
		{
			LogicalName:  "test-list-1-" + timestamp,
			Provider:     "aws",
			PhysicalName: "aws-atoms-list-1",
			Region:       "us-east-1",
		},
		{
			LogicalName:  "test-list-2-" + timestamp,
			Provider:     "azure",
			PhysicalName: "azure-atoms-list-2",
			Region:       "eastus",
		},
	}

	// Clean up test data
	defer func() {
		for _, r := range testRoutes {
			client.DeleteRoute(ctx, r.LogicalName)
		}
	}()

	for _, route := range testRoutes {
		if err := client.UpsertRoute(ctx, route); err != nil {
			t.Fatalf("Failed to insert test route: %v", err)
		}
	}

	// List routes
	routes, err := client.ListRoutes(ctx)
	if err != nil {
		t.Fatalf("Failed to list routes: %v", err)
	}

	if len(routes) < 2 {
		t.Errorf("Expected at least 2 routes, got %d", len(routes))
	}

	t.Logf("Listed %d routes", len(routes))
	for _, route := range routes {
		t.Logf("  - %s (%s -> %s)", route.LogicalName, route.Provider, route.PhysicalName)
	}
}

// TestUpdateRouteReadOnly tests updating the read-only status of a route
func TestUpdateRouteReadOnly(t *testing.T) {
	cfg := getTestConfig()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()

	// Initialize schema
	if err := client.InitSchema(ctx); err != nil {
		t.Fatalf("Failed to initialize schema: %v", err)
	}

	// Insert a test route
	testLogicalName := "test-readonly-bucket-" + time.Now().Format("20060102150405")
	route := Route{
		LogicalName:  testLogicalName,
		Provider:     "aws",
		PhysicalName: "aws-atoms-readonly-123",
		Region:       "us-east-1",
		ReadOnly:     false,
	}

	// Clean up test data
	defer func() {
		client.DeleteRoute(ctx, testLogicalName)
	}()

	if err := client.UpsertRoute(ctx, route); err != nil {
		t.Fatalf("Failed to insert route: %v", err)
	}

	// Verify initial state (read-only = false)
	retrieved, err := client.GetRoute(ctx, testLogicalName)
	if err != nil {
		t.Fatalf("Failed to get route: %v", err)
	}

	if retrieved.ReadOnly {
		t.Errorf("Expected read_only false, got true")
	}

	// Update to read-only
	if err := client.UpdateRouteReadOnly(ctx, testLogicalName, true); err != nil {
		t.Fatalf("Failed to update route to read-only: %v", err)
	}

	// Verify updated state
	updated, err := client.GetRoute(ctx, testLogicalName)
	if err != nil {
		t.Fatalf("Failed to get updated route: %v", err)
	}

	if !updated.ReadOnly {
		t.Errorf("Expected read_only true, got false")
	}

	t.Logf("Successfully updated route to read-only: %+v", updated)

	// Update back to writable
	if err := client.UpdateRouteReadOnly(ctx, testLogicalName, false); err != nil {
		t.Fatalf("Failed to update route to writable: %v", err)
	}

	// Verify final state
	final, err := client.GetRoute(ctx, testLogicalName)
	if err != nil {
		t.Fatalf("Failed to get final route: %v", err)
	}

	if final.ReadOnly {
		t.Errorf("Expected read_only false, got true")
	}

	t.Logf("Successfully updated route to writable: %+v", final)

	// Test updating non-existent route
	err = client.UpdateRouteReadOnly(ctx, "non-existent-bucket", true)
	if err == nil {
		t.Error("Expected error when updating non-existent route")
	}
}
