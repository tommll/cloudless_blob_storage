# Cloudless Blob Project Structure

## Directory Layout

```
cloudless-blob/
├── README.md                          # Main documentation
├── Makefile                           # Build and deployment automation
├── PROJECT_STRUCTURE.md              # This file
│
├── bucket-gateway/                    # Data plane API service
│   ├── main.go                       # HTTP server entry point
│   ├── handler.go                    # S3 API request handlers
│   ├── routing.go                    # Logical→Physical bucket routing
│   ├── auth.go                       # Authentication & authorization
│   ├── cloud.go                      # Multi-cloud client abstraction
│   ├── observability.go              # Metrics and logging
│   ├── go.mod                        # Go dependencies
│   └── Dockerfile                    # Container build (to be added)
│
├── bucket-operator/                   # Control plane K8s operator
│   ├── main.go                       # Operator entry point
│   ├── go.mod                        # Go dependencies
│   ├── api/v1alpha1/
│   │   ├── groupversion_info.go      # API group metadata
│   │   ├── bucket_types.go           # Bucket CRD definition
│   │   └── migration_types.go        # Migration CRD definition
│   ├── controllers/
│   │   ├── bucket_controller.go      # Bucket reconciliation logic
│   │   └── migration_controller.go   # Migration orchestration
│   └── Dockerfile                    # Container build (to be added)
│
├── bucket-migrator/                   # Data migration worker
│   ├── main.go                       # CLI entry point
│   ├── migrator.go                   # Copy/sync implementation
│   ├── go.mod                        # Go dependencies
│   └── Dockerfile                    # Container build (to be added)
│
├── deployments/                       # Infrastructure as Code
│   ├── kubernetes/                   # K8s manifests
│   │   ├── gateway-deployment.yaml   # Gateway deployment + HPA
│   │   ├── operator-deployment.yaml  # Operator + CRDs
│   │   ├── postgres-deployment.yaml  # Routing DB
│   │   └── secrets.yaml              # Credentials (template)
│   │
│   └── terraform/                    # Cloud infrastructure
│       ├── main.tf                   # Root configuration
│       ├── terraform.tfvars.example  # Example variables
│       ├── modules/
│       │   ├── aws-buckets/         # AWS S3 provisioning
│       │   │   └── main.tf
│       │   ├── azure-buckets/       # Azure Blob provisioning
│       │   │   └── main.tf
│       │   ├── gcp-buckets/         # GCP Storage provisioning
│       │   │   └── main.tf
│       │   └── kubernetes/          # K8s cluster setup (to be added)
│       │       └── main.tf
│
└── docs/                              # Design documentation
    ├── auth-subsystem-design.md      # AuthN/AuthZ deep dive
    ├── routing-subsystem-design.md   # Routing table design
    └── migration-subsystem-design.md # Migration workflow
```

## Component Responsibilities

### Bucket-Gateway (Data Plane)

**Purpose:** S3-compatible API that routes requests to the correct cloud provider

**Key Responsibilities:**
1. Accept S3 API requests (GET, PUT, DELETE, LIST, HEAD)
2. Authenticate via Spiffe/mTLS or AWS Signature V4
3. Authorize via ABAC policy engine
4. Look up logical→physical bucket mapping
5. Proxy request to appropriate cloud (AWS/Azure/GCP)
6. Emit metrics and logs

**Scalability:** Stateless, horizontally scalable (3-20+ pods)

**Tech Stack:** Go, gorilla/mux, AWS/Azure/GCP SDKs, Prometheus

---

### Bucket-Operator (Control Plane)

**Purpose:** Kubernetes operator managing bucket lifecycle and migrations

**Key Responsibilities:**
1. Watch Bucket CRs and provision cloud buckets
2. Update routing table when buckets created/migrated
3. Watch Migration CRs and orchestrate data movement
4. Create Kubernetes Jobs for bucket-migrator
5. Track migration progress and handle failures

**Scalability:** Single active instance (leader election)

**Tech Stack:** Go, controller-runtime, Kubernetes API

**Custom Resources:**
- `Bucket` - Declares logical bucket and backing storage
- `Migration` - Declares migration from source→destination

---

### Bucket-Migrator (Data Plane Worker)

**Purpose:** Worker process that copies data between buckets

**Key Responsibilities:**
1. List objects in source bucket
2. Copy objects in parallel (10-100 workers)
3. Use server-side copy when same cloud provider
4. Track progress and save checkpoints
5. Handle retries and failures
6. Report progress back to operator

**Scalability:** Runs as Kubernetes Jobs (ephemeral)

**Tech Stack:** Go, AWS/Azure/GCP SDKs, worker pools

---

## Data Flow

### Normal Request Flow

```
1. Client sends S3 request
   ↓
2. Gateway authenticates (Spiffe or Sig V4)
   ↓
3. Gateway authorizes (ABAC policy check)
   ↓
4. Gateway looks up bucket route (cache → DB)
   ↓
5. Gateway proxies to cloud provider
   ↓
6. Response returned to client
```

### Migration Flow

```
1. User creates Migration CR
   ↓
2. Operator creates copy Job
   ↓
3. Migrator copies all objects (COPYING phase)
   ↓
4. Operator sets source read-only
   ↓
5. Operator creates sync Job
   ↓
6. Migrator syncs delta (SYNCING phase)
   ↓
7. Operator updates routing table (CUTOVER)
   ↓
8. Traffic now flows to destination
   ↓
9. Migration marked COMPLETED
```

## Configuration

### Gateway Configuration

Located in `deployments/kubernetes/gateway-deployment.yaml`:

```yaml
config.yaml:
  routing:
    store_type: postgres
    postgres_url: postgres://routing:password@postgres:5432/routing
    cache_ttl: 5m
  auth:
    spiffe_enabled: true
    abac_endpoint: http://abac-service:8080/v1/authorize
```

### Terraform Variables

Located in `deployments/terraform/terraform.tfvars`:

```hcl
aws_buckets = {
  "analytics-data" = {
    versioning_enabled = true
    lifecycle_rules = [...]
  }
}

azure_buckets = { ... }
gcp_buckets = { ... }
```

## Database Schema

PostgreSQL stores routing information:

```sql
-- Core routing table
bucket_routes (
  logical_name,    -- "analytics-data"
  provider,        -- "aws", "azure", "gcp"
  physical_name,   -- "atoms-prod-analytics-12345"
  region,          -- "us-east-1"
  read_only        -- true during migration
)

-- Sharding support (for Azure)
bucket_shards (
  logical_name,
  shard_id,
  physical_name,
  key_prefix
)

-- Audit log
route_changes (
  logical_name,
  change_type,     -- "create", "update", "cutover"
  old_value,
  new_value,
  changed_at
)
```

## API Surface

### S3 API (Gateway)

Standard S3 operations exposed on `:8080`:

```
GET    /{bucket}/{key}           - Get object
PUT    /{bucket}/{key}           - Put object
DELETE /{bucket}/{key}           - Delete object
GET    /{bucket}?prefix=x        - List objects
HEAD   /{bucket}/{key}           - Head object
POST   /{bucket}/{key}?uploads   - Initiate multipart upload
GET    /health                   - Health check
```

### Kubernetes CRDs

```yaml
# Bucket CR
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
spec:
  logicalName: string
  provider: aws|azure|gcp
  region: string
  physicalName: string (optional)
  readOnly: bool

# Migration CR
apiVersion: storage.atoms.co/v1alpha1
kind: Migration
spec:
  bucketRef: {name}
  source: {provider, region, physicalName}
  destination: {provider, region, physicalName}
  strategy: {copyWorkers, syncBeforeCutover}
```

## Building and Running

### Local Development

```bash
# Run gateway locally
cd bucket-gateway
go run main.go

# Run operator locally (needs kubeconfig)
cd bucket-operator
go run main.go

# Run migrator as CLI
cd bucket-migrator
go run main.go --mode=copy \
  --source-provider=aws \
  --source-bucket=src \
  --dest-provider=azure \
  --dest-bucket=dest
```

### Docker Build

```bash
# Build images
make docker-all

# Push to registry
make docker-push DOCKER_REGISTRY=myregistry.io VERSION=v1.0.0
```

### Deployment

```bash
# Deploy infrastructure
make terraform-apply

# Deploy to Kubernetes
make k8s-deploy

# Check status
kubectl get pods -n cloudless-blob
kubectl get buckets
kubectl get migrations
```

## Testing

### Unit Tests

```bash
make test-all
```

### Integration Tests

```bash
# Requires running K8s cluster
make test-integration
```

### Manual Testing

```bash
# Create test bucket
make example-bucket

# Port-forward gateway
make port-forward-gateway

# Use AWS CLI
aws s3 --endpoint-url=http://localhost:8080 \
  ls s3://my-test-bucket
```

## Monitoring

### Metrics Endpoints

- Gateway: `http://bucket-gateway:9090/metrics`
- Operator: `http://bucket-operator-metrics:8080/metrics`

### Key Metrics

```
bucket_gateway_requests_total
bucket_gateway_request_duration_seconds
migration_objects_copied
routing_cache_hit_ratio
```

### Logs

```bash
# Gateway logs
make logs-gateway

# Operator logs
make logs-operator

# Migration job logs
make logs-migrator JOB_NAME=migration-xyz-copy
```

## Security Considerations

1. **Secrets Management**
   - Use External Secrets Operator or Sealed Secrets
   - Never commit `secrets.yaml` with real credentials
   - Rotate access keys every 90 days

2. **Network Policies**
   - Gateway should only be accessible via Istio
   - PostgreSQL should only accept connections from Gateway/Operator
   - Egress limited to cloud provider APIs

3. **RBAC**
   - Operator has cluster-scoped permissions for CRDs
   - Gateway has no K8s API access
   - Migrator Jobs run with minimal permissions

## Performance Tuning

### Gateway

- Increase replicas for higher throughput
- Tune connection pool sizes for cloud SDKs
- Increase cache TTL if routing rarely changes

### Migrator

- Increase `copyWorkers` for faster migrations
- Use larger instances for network throughput
- Enable server-side copy when same cloud

### Database

- Use read replicas for routing lookups
- Partition `route_changes` table by date
- Add indexes on frequently queried columns

## Troubleshooting

See README.md for common issues and solutions.

## Next Steps

After deployment:

1. Create initial buckets with Terraform
2. Register routes in operator
3. Configure ABAC policies
4. Set up monitoring dashboards
5. Run test migrations
6. Document runbooks for operations team
