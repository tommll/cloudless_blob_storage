package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/tungle/logical_bucket/cloud_provider"
)

// CloudProvider is re-exported from cloud_provider module
type CloudProvider = cloud_provider.CloudProvider

const (
	ProviderAWS   = cloud_provider.ProviderAWS
	ProviderAzure = cloud_provider.ProviderAzure
	ProviderGCP   = cloud_provider.ProviderGCP
)

// BucketRoute represents the routing information for a logical bucket
type BucketRoute struct {
	LogicalName  string        `json:"logical_name"`
	Provider     CloudProvider `json:"provider"`
	PhysicalName string        `json:"physical_name"`
	Region       string        `json:"region"`
	ReadOnly     bool          `json:"read_only"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

// RoutingTable manages bucket routing information
type RoutingTable struct {
	mu     sync.RWMutex
	routes map[string]*BucketRoute
	store  RoutingStore
	ttl    time.Duration
}

// RoutingStore interface for persistent storage
type RoutingStore interface {
	Get(ctx context.Context, logicalName string) (*BucketRoute, error)
	Set(ctx context.Context, route *BucketRoute) error
	Delete(ctx context.Context, logicalName string) error
	List(ctx context.Context) ([]*BucketRoute, error)
}

func NewRoutingTable(config RoutingStoreConfig) *RoutingTable {
	rt := &RoutingTable{
		routes: make(map[string]*BucketRoute),
		store:  newRoutingStore(config),
		ttl:    5 * time.Minute,
	}

	// Start background refresh
	go rt.periodicRefresh()

	return rt
}

// GetRoute retrieves routing information for a logical bucket
func (rt *RoutingTable) GetRoute(ctx context.Context, logicalName string) (*BucketRoute, error) {
	// Try in-memory cache first
	rt.mu.RLock()
	if route, ok := rt.routes[logicalName]; ok {
		rt.mu.RUnlock()
		return route, nil
	}
	rt.mu.RUnlock()

	// Cache miss - fetch from store
	route, err := rt.store.Get(ctx, logicalName)
	if err != nil {
		return nil, err
	}

	// Update cache
	rt.mu.Lock()
	rt.routes[logicalName] = route
	rt.mu.Unlock()

	return route, nil
}

// SetRoute updates routing information
func (rt *RoutingTable) SetRoute(ctx context.Context, route *BucketRoute) error {
	route.UpdatedAt = time.Now()

	// Persist to store
	if err := rt.store.Set(ctx, route); err != nil {
		return err
	}

	// Update cache
	rt.mu.Lock()
	rt.routes[route.LogicalName] = route
	rt.mu.Unlock()

	return nil
}

// DeleteRoute removes a bucket route
func (rt *RoutingTable) DeleteRoute(ctx context.Context, logicalName string) error {
	// Delete from store
	if err := rt.store.Delete(ctx, logicalName); err != nil {
		return err
	}

	// Remove from cache
	rt.mu.Lock()
	delete(rt.routes, logicalName)
	rt.mu.Unlock()

	return nil
}

// ListRoutes returns all bucket routes
func (rt *RoutingTable) ListRoutes(ctx context.Context) ([]*BucketRoute, error) {
	return rt.store.List(ctx)
}

// SetReadOnly marks a bucket as read-only (for migrations)
func (rt *RoutingTable) SetReadOnly(ctx context.Context, logicalName string, readOnly bool) error {
	route, err := rt.GetRoute(ctx, logicalName)
	if err != nil {
		return err
	}

	route.ReadOnly = readOnly
	return rt.SetRoute(ctx, route)
}

// periodicRefresh refreshes the in-memory cache from persistent store
func (rt *RoutingTable) periodicRefresh() {
	ticker := time.NewTicker(rt.ttl)
	defer ticker.Stop()

	for range ticker.C {
		ctx := context.Background()
		routes, err := rt.store.List(ctx)
		if err != nil {
			continue
		}

		// Rebuild cache
		newRoutes := make(map[string]*BucketRoute)
		for _, route := range routes {
			newRoutes[route.LogicalName] = route
		}

		rt.mu.Lock()
		rt.routes = newRoutes
		rt.mu.Unlock()
	}
}

// InMemoryRoutingStore - simple in-memory implementation
type InMemoryRoutingStore struct {
	mu     sync.RWMutex
	routes map[string]*BucketRoute
}

func newRoutingStore(config RoutingStoreConfig) RoutingStore {
	// TODO: Support PostgreSQL, etcd, etc.
	store := &InMemoryRoutingStore{
		routes: make(map[string]*BucketRoute),
	}

	// In a cluster the bucket-operator writes the routing table. Outside one
	// there is nothing to write it, so BUCKET_ROUTES seeds the store with a
	// comma-separated list of logical=provider:physical[:region] entries.
	for _, entry := range strings.Split(os.Getenv("BUCKET_ROUTES"), ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		logical, target, ok := strings.Cut(entry, "=")
		if !ok {
			log.Printf("Ignoring malformed BUCKET_ROUTES entry %q: expected logical=provider:physical", entry)
			continue
		}

		parts := strings.Split(target, ":")
		if len(parts) < 2 {
			log.Printf("Ignoring malformed BUCKET_ROUTES entry %q: expected provider:physical", entry)
			continue
		}

		route := &BucketRoute{
			LogicalName:  strings.TrimSpace(logical),
			Provider:     CloudProvider(parts[0]),
			PhysicalName: parts[1],
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		if len(parts) > 2 {
			route.Region = parts[2]
		}

		store.routes[route.LogicalName] = route
		log.Printf("Seeded route %s -> %s/%s", route.LogicalName, route.Provider, route.PhysicalName)
	}

	return store
}

func (s *InMemoryRoutingStore) Get(ctx context.Context, logicalName string) (*BucketRoute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if route, ok := s.routes[logicalName]; ok {
		return route, nil
	}
	return nil, errors.New("route not found")
}

func (s *InMemoryRoutingStore) Set(ctx context.Context, route *BucketRoute) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.routes[route.LogicalName] = route
	return nil
}

func (s *InMemoryRoutingStore) Delete(ctx context.Context, logicalName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.routes, logicalName)
	return nil
}

func (s *InMemoryRoutingStore) List(ctx context.Context) ([]*BucketRoute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	routes := make([]*BucketRoute, 0, len(s.routes))
	for _, route := range s.routes {
		routes = append(routes, route)
	}
	return routes, nil
}
