# Routing Subsystem Design

## Overview

The Routing subsystem maps logical bucket names to physical cloud storage locations, enabling transparent cloud migration and multi-cloud operations.

## Architecture

```
┌──────────────────────────────────────────────────────────┐
│                  Bucket-Gateway                           │
│                                                            │
│  ┌────────────────────────────────────────────┐           │
│  │         Routing Table (In-Memory)          │           │
│  │                                             │           │
│  │  Cache: map[logicalName]*BucketRoute       │           │
│  │  TTL: 5 minutes                             │           │
│  └────────────┬───────────────────────────────┘           │
│               │                                            │
│               │ Cache Miss                                 │
│               ▼                                            │
│  ┌────────────────────────────────────────────┐           │
│  │      Routing Store (Persistent)            │           │
│  │                                             │           │
│  │  Options:                                   │           │
│  │  - PostgreSQL (recommended)                 │           │
│  │  - etcd (for k8s-native)                    │           │
│  │  - DynamoDB (serverless)                    │           │
│  └────────────────────────────────────────────┘           │
└──────────────────────────────────────────────────────────┘
                           ▲
                           │ Update Routes
                           │
┌──────────────────────────┴───────────────────────────────┐
│               Bucket-Operator                             │
│                                                            │
│  Creates/Updates routes when:                             │
│  - New Bucket CR created                                  │
│  - Migration cutover                                      │
│  - Bucket moved to different region                       │
└──────────────────────────────────────────────────────────┘
```

## Data Model

### BucketRoute Schema

```go
type BucketRoute struct {
    // Logical name exposed to clients
    LogicalName  string        `json:"logical_name" db:"logical_name"`

    // Cloud provider (aws, azure, gcp)
    Provider     CloudProvider `json:"provider" db:"provider"`

    // Physical bucket name in cloud
    PhysicalName string        `json:"physical_name" db:"physical_name"`

    // Cloud region
    Region       string        `json:"region" db:"region"`

    // Read-only flag (for migrations)
    ReadOnly     bool          `json:"read_only" db:"read_only"`

    // Timestamps
    CreatedAt    time.Time     `json:"created_at" db:"created_at"`
    UpdatedAt    time.Time     `json:"updated_at" db:"updated_at"`

    // Optional: sharding for Azure throughput
    Shards       []ShardInfo   `json:"shards,omitempty" db:"-"`
}

type ShardInfo struct {
    ShardID      int    `json:"shard_id"`
    PhysicalName string `json:"physical_name"`
    KeyPrefix    string `json:"key_prefix"` // e.g., "0-", "1-", ...
}
```

### PostgreSQL Schema

```sql
CREATE TABLE bucket_routes (
    logical_name VARCHAR(255) PRIMARY KEY,
    provider VARCHAR(50) NOT NULL,
    physical_name VARCHAR(255) NOT NULL,
    region VARCHAR(100) NOT NULL,
    read_only BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),

    -- Indexes
    INDEX idx_provider (provider),
    INDEX idx_physical_name (physical_name)
);

-- Sharding table (for Azure multi-container buckets)
CREATE TABLE bucket_shards (
    logical_name VARCHAR(255) REFERENCES bucket_routes(logical_name),
    shard_id INT NOT NULL,
    physical_name VARCHAR(255) NOT NULL,
    key_prefix VARCHAR(10),

    PRIMARY KEY (logical_name, shard_id)
);

-- Migration audit log
CREATE TABLE route_changes (
    id SERIAL PRIMARY KEY,
    logical_name VARCHAR(255) NOT NULL,
    change_type VARCHAR(50), -- 'create', 'update', 'delete', 'cutover'
    old_value JSONB,
    new_value JSONB,
    changed_by VARCHAR(255),
    changed_at TIMESTAMP DEFAULT NOW()
);
```

## Routing Logic

### Basic Route Lookup

```go
func (rt *RoutingTable) GetRoute(ctx context.Context, logicalName string) (*BucketRoute, error) {
    // 1. Check in-memory cache
    rt.mu.RLock()
    if route, ok := rt.routes[logicalName]; ok {
        rt.mu.RUnlock()
        return route, nil
    }
    rt.mu.RUnlock()

    // 2. Cache miss - query persistent store
    route, err := rt.store.Get(ctx, logicalName)
    if err != nil {
        return nil, fmt.Errorf("bucket not found: %w", err)
    }

    // 3. Populate cache
    rt.mu.Lock()
    rt.routes[logicalName] = route
    rt.mu.Unlock()

    return route, nil
}
```

### Sharded Route Lookup (Azure)

```go
func (rt *RoutingTable) ResolvePhysicalBucket(ctx context.Context, logicalName, key string) (string, error) {
    route, err := rt.GetRoute(ctx, logicalName)
    if err != nil {
        return "", err
    }

    // No sharding - return physical name directly
    if len(route.Shards) == 0 {
        return route.PhysicalName, nil
    }

    // Hash key to determine shard
    shardID := hashKeyToShard(key, len(route.Shards))
    return route.Shards[shardID].PhysicalName, nil
}

func hashKeyToShard(key string, numShards int) int {
    h := fnv.New32a()
    h.Write([]byte(key))
    return int(h.Sum32()) % numShards
}
```

## Cache Management

### Cache Invalidation Strategies

**1. TTL-Based (Default)**
```go
func (rt *RoutingTable) periodicRefresh() {
    ticker := time.NewTicker(5 * time.Minute)
    defer ticker.Stop()

    for range ticker.C {
        routes, err := rt.store.List(ctx)
        if err != nil {
            log.Error("Failed to refresh routes", err)
            continue
        }

        // Atomic swap
        newRoutes := make(map[string]*BucketRoute)
        for _, route := range routes {
            newRoutes[route.LogicalName] = route
        }

        rt.mu.Lock()
        rt.routes = newRoutes
        rt.mu.Unlock()
    }
}
```

**2. Event-Based (Advanced)**
```go
// Listen to PostgreSQL NOTIFY or etcd watch
func (rt *RoutingTable) watchChanges(ctx context.Context) {
    listener := pq.NewListener(connStr, ...)
    listener.Listen("route_changes")

    for notification := range listener.Notify {
        var change RouteChange
        json.Unmarshal([]byte(notification.Extra), &change)

        rt.mu.Lock()
        if change.Type == "delete" {
            delete(rt.routes, change.LogicalName)
        } else {
            rt.routes[change.LogicalName] = change.Route
        }
        rt.mu.Unlock()
    }
}
```

## Migration Workflow

### Phase 1: Dual-Write Setup (Optional)
```
Logical: analytics-data
├─ Physical: aws-analytics-data-src (primary, read-write)
└─ Physical: azure-analytics-data-dest (shadow, write-only)
```

### Phase 2: Read-Only Cutover
```
1. Set source read_only = true
   UPDATE bucket_routes SET read_only = true WHERE logical_name = 'analytics-data'

2. Run final sync

3. Atomic cutover
   UPDATE bucket_routes
   SET physical_name = 'azure-analytics-data-dest',
       provider = 'azure',
       read_only = false
   WHERE logical_name = 'analytics-data'

4. Invalidate cache
   NOTIFY route_changes, '{"logical_name": "analytics-data", "type": "cutover"}'
```

## API

### Management API

```go
// Route Management Service
type RouteManager struct {
    store RoutingStore
}

// CreateRoute provisions a new logical bucket
func (rm *RouteManager) CreateRoute(ctx context.Context, req *CreateRouteRequest) error {
    route := &BucketRoute{
        LogicalName:  req.LogicalName,
        Provider:     req.Provider,
        PhysicalName: req.PhysicalName,
        Region:       req.Region,
        CreatedAt:    time.Now(),
        UpdatedAt:    time.Now(),
    }

    return rm.store.Set(ctx, route)
}

// UpdateRoute modifies an existing route (for migration)
func (rm *RouteManager) UpdateRoute(ctx context.Context, req *UpdateRouteRequest) error {
    // Load existing
    existing, err := rm.store.Get(ctx, req.LogicalName)

    // Audit log
    rm.auditChange(ctx, "update", existing, req.Updates)

    // Apply updates
    existing.PhysicalName = req.Updates.PhysicalName
    existing.Provider = req.Updates.Provider
    existing.UpdatedAt = time.Now()

    return rm.store.Set(ctx, existing)
}

// SetReadOnly toggles read-only mode
func (rm *RouteManager) SetReadOnly(ctx context.Context, logicalName string, readOnly bool) error {
    route, err := rm.store.Get(ctx, logicalName)
    route.ReadOnly = readOnly
    route.UpdatedAt = time.Now()

    return rm.store.Set(ctx, route)
}
```

### REST API Endpoints

```
POST   /api/v1/routes           - Create route
GET    /api/v1/routes/:name     - Get route
PUT    /api/v1/routes/:name     - Update route
DELETE /api/v1/routes/:name     - Delete route
GET    /api/v1/routes           - List all routes

PATCH  /api/v1/routes/:name/readonly  - Set read-only flag
```

## Performance Characteristics

### Latency Targets

| Operation | Target (p50) | Target (p99) |
|-----------|--------------|--------------|
| Cache Hit | < 1 μs | < 10 μs |
| Cache Miss (PostgreSQL) | < 5 ms | < 20 ms |
| Cache Miss (etcd) | < 3 ms | < 15 ms |

### Scalability

- **Cache Size**: O(number of buckets) - typically < 10k buckets = < 10 MB
- **Store QPS**: Cache hit ratio > 99%, store sees < 100 QPS
- **Update Latency**: Cache refresh < 100ms globally

## Monitoring

### Metrics

```go
routingCacheHits := prometheus.NewCounter(...)
routingCacheMisses := prometheus.NewCounter(...)
routingLookupDuration := prometheus.NewHistogram(...)
routeUpdateCount := prometheus.NewCounterVec(prometheus.CounterOpts{
    Name: "routing_updates_total",
    Help: "Total route updates by type",
}, []string{"type"}) // create, update, delete, cutover
```

### Alerts

- Cache hit ratio < 95%
- Route lookup latency > 50ms (p99)
- Route updates failing > 1% of requests

## Disaster Recovery

### Backup Strategy

```bash
# Daily PostgreSQL backup
pg_dump -t bucket_routes -t bucket_shards > routes_backup.sql

# Point-in-time restore
psql < routes_backup.sql
```

### Consistency Checks

```go
// Verify all physical buckets exist
func (rm *RouteManager) VerifyRoutes(ctx context.Context) error {
    routes, _ := rm.store.List(ctx)

    for _, route := range routes {
        exists, err := cloudClient.BucketExists(route.Provider, route.PhysicalName)
        if !exists {
            log.Error("Orphaned route", "logical", route.LogicalName)
        }
    }
}
```
