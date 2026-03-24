# Cloudless Blob - User Guide

## What is Cloudless Blob?

Cloudless Blob is a cloud storage gateway that lets you store and manage files across AWS S3, Azure Blob Storage, and Google Cloud Storage without getting locked into any single cloud provider. Think of it as a universal adapter for cloud storage.

**What you can do with Cloudless Blob:**
- Store and retrieve files using standard S3 commands
- Move your data between cloud providers without downtime
- Use one consistent API regardless of which cloud stores your files
- Switch cloud providers later without changing your application code

## Who is This Guide For?

This guide is for:
- **Developers** who need to store and retrieve files in their applications
- **DevOps Engineers** who need to migrate data between cloud providers
- **Cloud Administrators** who want to avoid vendor lock-in

You should have basic familiarity with:
- Command-line tools (bash, kubectl)
- Cloud storage concepts (buckets, objects, keys)
- Kubernetes (if deploying the full system)

## Quick Start: Using Cloudless Blob in Your Application

If Cloudless Blob is already deployed in your organization, skip to [Storing and Retrieving Files](#storing-and-retrieving-files).

### Prerequisites

Before you begin, you need:
1. Access to a Kubernetes cluster (1.24+)
2. `kubectl` installed and configured
3. Cloud provider credentials (AWS, Azure, or GCP)
4. PostgreSQL database for routing information

### Step 1: Deploy Cloudless Blob

#### Option A: Quick Local Testing

For local development and testing:

```bash
# Clone the repository
git clone <repository-url>
cd logical_bucket

# Start local services (PostgreSQL, MinIO for testing)
docker-compose up -d

# Verify PostgreSQL is running
./scripts/test-postgres.sh
```

#### Option B: Production Deployment

For production use in Kubernetes:

```bash
# 1. Create namespace
kubectl create namespace cloudless-blob

# 2. Configure cloud credentials
kubectl create secret generic cloud-credentials \
  --from-literal=aws-access-key=YOUR_AWS_KEY \
  --from-literal=aws-secret-key=YOUR_AWS_SECRET \
  --from-literal=azure-account-name=YOUR_AZURE_ACCOUNT \
  --from-literal=azure-account-key=YOUR_AZURE_KEY \
  --from-literal=gcp-credentials=YOUR_GCP_JSON \
  -n cloudless-blob

# 3. Deploy PostgreSQL for routing
kubectl apply -f deployments/kubernetes/postgres-deployment.yaml

# 4. Deploy the Bucket Operator (manages buckets)
kubectl apply -f deployments/kubernetes/operator-deployment.yaml

# 5. Deploy the Bucket Gateway (handles requests)
kubectl apply -f deployments/kubernetes/gateway-deployment.yaml

# 6. Verify everything is running
kubectl get pods -n cloudless-blob
```

Expected output:
```
NAME                              READY   STATUS    RESTARTS   AGE
bucket-gateway-xxxxxxxxx-xxxxx    1/1     Running   0          1m
bucket-operator-xxxxxxxx-xxxxx    1/1     Running   0          1m
postgres-xxxxxxxxxx-xxxxx         1/1     Running   0          2m
```

### Step 2: Create Your First Bucket

A "bucket" is a container for your files. You'll create a logical bucket name that your application uses, which maps to a physical bucket in your chosen cloud provider.

Create a file called `my-bucket.yaml`:

```yaml
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: my-app-data
  namespace: cloudless-blob
spec:
  logicalName: app-data          # Name your app will use
  provider: aws                   # aws, azure, or gcp
  region: us-east-1              # Cloud region
  physicalName: mycompany-prod-app-data  # Actual bucket name in cloud
```

Apply it:

```bash
kubectl apply -f my-bucket.yaml

# Check bucket status
kubectl get bucket my-app-data -n cloudless-blob

# Wait for it to be Ready
kubectl wait --for=condition=Ready bucket/my-app-data -n cloudless-blob --timeout=60s
```

### Step 3: Storing and Retrieving Files

Now you can use standard S3 tools and libraries to interact with your bucket.

#### Using AWS CLI

```bash
# Configure endpoint to point to Cloudless Blob gateway
export GATEWAY_URL="http://bucket-gateway.cloudless-blob.svc.cluster.local:8080"

# Upload a file (use the LOGICAL bucket name)
aws s3 cp myfile.txt s3://app-data/myfile.txt \
  --endpoint-url $GATEWAY_URL

# Download a file
aws s3 cp s3://app-data/myfile.txt downloaded.txt \
  --endpoint-url $GATEWAY_URL

# List files
aws s3 ls s3://app-data/ --endpoint-url $GATEWAY_URL

# Delete a file
aws s3 rm s3://app-data/myfile.txt --endpoint-url $GATEWAY_URL
```

#### Using Python (boto3)

```python
import boto3

# Create S3 client pointing to Cloudless Blob
s3 = boto3.client(
    's3',
    endpoint_url='http://bucket-gateway.cloudless-blob.svc.cluster.local:8080',
    aws_access_key_id='YOUR_ACCESS_KEY',
    aws_secret_access_key='YOUR_SECRET_KEY',
    region_name='us-east-1'
)

# Upload a file
with open('data.json', 'rb') as f:
    s3.put_object(
        Bucket='app-data',  # Use LOGICAL bucket name
        Key='uploads/data.json',
        Body=f
    )

# Download a file
response = s3.get_object(Bucket='app-data', Key='uploads/data.json')
content = response['Body'].read()

# List files
response = s3.list_objects_v2(Bucket='app-data', Prefix='uploads/')
for obj in response.get('Contents', []):
    print(f"File: {obj['Key']}, Size: {obj['Size']} bytes")

# Delete a file
s3.delete_object(Bucket='app-data', Key='uploads/data.json')
```

#### Using Node.js (AWS SDK)

```javascript
const { S3Client, PutObjectCommand, GetObjectCommand } = require('@aws-sdk/client-s3');

// Configure client for Cloudless Blob
const s3Client = new S3Client({
    endpoint: 'http://bucket-gateway.cloudless-blob.svc.cluster.local:8080',
    region: 'us-east-1',
    credentials: {
        accessKeyId: 'YOUR_ACCESS_KEY',
        secretAccessKey: 'YOUR_SECRET_KEY'
    },
    forcePathStyle: true
});

// Upload a file
const uploadParams = {
    Bucket: 'app-data',  // Logical bucket name
    Key: 'uploads/data.json',
    Body: JSON.stringify({ message: 'Hello World' })
};
await s3Client.send(new PutObjectCommand(uploadParams));

// Download a file
const downloadParams = {
    Bucket: 'app-data',
    Key: 'uploads/data.json'
};
const response = await s3Client.send(new GetObjectCommand(downloadParams));
```

#### Using cURL (for testing)

```bash
# Upload a file
curl -X PUT \
  -H "Authorization: AWS4-HMAC-SHA256 ..." \
  --data-binary @myfile.txt \
  http://bucket-gateway.cloudless-blob.svc.cluster.local:8080/app-data/myfile.txt

# Download a file
curl http://bucket-gateway.cloudless-blob.svc.cluster.local:8080/app-data/myfile.txt \
  -H "Authorization: AWS4-HMAC-SHA256 ..." \
  -o downloaded.txt
```

## Common Use Cases

### Use Case 1: Multi-Cloud Storage Strategy

**Scenario:** You want to store different types of data in different clouds for cost optimization.

```bash
# Create buckets in different clouds
cat <<EOF | kubectl apply -f -
---
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: user-uploads
spec:
  logicalName: user-uploads
  provider: aws
  region: us-east-1
  physicalName: mycompany-user-uploads
---
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: ml-datasets
spec:
  logicalName: ml-datasets
  provider: gcp
  region: us-central1
  physicalName: mycompany-ml-datasets
---
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: backups
spec:
  logicalName: backups
  provider: azure
  region: eastus
  physicalName: mycompany-backups
EOF
```

Now your application can use all three buckets with the same API:

```python
# Store user uploads in AWS
s3.put_object(Bucket='user-uploads', Key='photo.jpg', Body=photo_data)

# Store ML datasets in GCP
s3.put_object(Bucket='ml-datasets', Key='training-data.csv', Body=dataset)

# Store backups in Azure
s3.put_object(Bucket='backups', Key='db-backup.sql', Body=backup_data)
```

### Use Case 2: Zero-Downtime Cloud Migration

**Scenario:** You need to move 10TB of data from AWS S3 to Azure Blob Storage without any downtime for your application.

#### Step 1: Create the destination bucket

```bash
# First, provision the Azure bucket
cat <<EOF | kubectl apply -f -
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: analytics-azure
spec:
  logicalName: analytics-azure
  provider: azure
  region: eastus
  physicalName: mycompany-analytics-azure
EOF
```

#### Step 2: Create migration

Create `migration.yaml`:

```yaml
apiVersion: storage.atoms.co/v1alpha1
kind: Migration
metadata:
  name: analytics-aws-to-azure
  namespace: cloudless-blob
spec:
  source:
    provider: aws
    region: us-east-1
    physicalName: mycompany-analytics-aws  # Current AWS bucket
  destination:
    provider: azure
    region: eastus
    physicalName: mycompany-analytics-azure  # New Azure bucket
  logicalName: analytics-data  # Logical name used by your app
  strategy:
    copyWorkers: 50           # Parallel workers for faster migration
    syncBeforeCutover: true   # Sync delta changes before switching
    deleteSourceAfter: false  # Keep source bucket as backup
```

Apply the migration:

```bash
kubectl apply -f migration.yaml
```

#### Step 3: Monitor the migration

The migration happens in three phases:

**Phase 1: COPYING** (bulk transfer, can take hours/days)
```bash
# Watch migration progress
kubectl get migration analytics-aws-to-azure -w

# Check detailed status
kubectl describe migration analytics-aws-to-azure

# Expected output:
# Status: COPYING
# Objects Copied: 1,234,567 / 2,500,000
# Bytes Copied: 4.5 TB / 10 TB
# Estimated Time Remaining: 18 hours
```

**Phase 2: SYNCING** (delta sync, usually minutes)
```bash
# Status updates automatically
# Status: SYNCING
# Delta Objects: 1,234
# Source is now READ-ONLY to ensure consistency
```

**Phase 3: CUTOVER** (routing switch, seconds)
```bash
# Status: CUTOVER
# Routing table updated: analytics-data -> Azure
# All new requests now go to Azure
```

**Phase 4: COMPLETED**
```bash
# Status: COMPLETED
# Migration finished successfully
# Your app is now using Azure, no code changes needed!
```

#### Step 4: Verify the migration

```bash
# Your application code doesn't change at all!
# The same code now reads from Azure instead of AWS

s3.get_object(Bucket='analytics-data', Key='report.pdf')
# ↑ This now retrieves from Azure, not AWS
```

#### Rollback if needed

If something goes wrong, you can rollback:

```bash
# Edit the migration
kubectl edit migration analytics-aws-to-azure

# Change phase to ROLLBACK
# Or manually update routing table
./scripts/insert-sample-route.sh analytics-data aws mycompany-analytics-aws us-east-1
```

### Use Case 3: Testing Locally

**Scenario:** You want to test your application locally without using real cloud services.

```bash
# Start local MinIO (S3-compatible storage)
docker-compose up -d

# Insert a test route
./scripts/insert-sample-route.sh test-bucket aws test-bucket us-east-1

# Now use MinIO as if it were AWS
export AWS_ACCESS_KEY_ID=minioadmin
export AWS_SECRET_ACCESS_KEY=minioadmin

aws s3 cp testfile.txt s3://test-bucket/ \
  --endpoint-url http://127.0.0.1:9000

# Your app can now test against local storage
```

### Use Case 4: Gradual Cloud Provider Switch

**Scenario:** You want to test a new cloud provider with some data before fully committing.

```bash
# 1. Create buckets in both clouds
kubectl apply -f - <<EOF
---
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: images-aws
spec:
  logicalName: images-current
  provider: aws
  region: us-east-1
  physicalName: mycompany-images-aws
---
apiVersion: storage.atoms.co/v1alpha1
kind: Bucket
metadata:
  name: images-gcp
spec:
  logicalName: images-testing
  provider: gcp
  region: us-central1
  physicalName: mycompany-images-gcp
EOF

# 2. Test GCP with a subset of your data
aws s3 cp test-images/ s3://images-testing/ --recursive \
  --endpoint-url $GATEWAY_URL

# 3. Run your application against the test bucket
# Update config: bucket = "images-testing"

# 4. Once satisfied, migrate everything
kubectl apply -f migration-to-gcp.yaml

# 5. Switch your app config back to: bucket = "images-current"
# Now using GCP without changing code!
```

## Managing Your Buckets

### List all buckets

```bash
kubectl get buckets -n cloudless-blob

# Output:
# NAME              LOGICAL-NAME      PROVIDER   REGION        STATUS
# my-app-data       app-data          aws        us-east-1     Ready
# user-uploads      user-uploads      aws        us-east-1     Ready
# ml-datasets       ml-datasets       gcp        us-central1   Ready
```

### View bucket details

```bash
kubectl describe bucket my-app-data -n cloudless-blob
```

### Update bucket configuration

```bash
kubectl edit bucket my-app-data -n cloudless-blob

# Or apply updated YAML
kubectl apply -f updated-bucket.yaml
```

### Delete a bucket

```bash
# Warning: This removes the routing entry but doesn't delete the physical cloud bucket
kubectl delete bucket my-app-data -n cloudless-blob

# To also delete the physical bucket, you need to delete it from the cloud provider
```

### View routing table directly

```bash
# See all logical -> physical mappings
./scripts/show-routes.sh

# Output:
# logical_name  | provider | physical_name              | region
# --------------+----------+----------------------------+--------------
# app-data      | aws      | mycompany-prod-app-data    | us-east-1
# user-uploads  | aws      | mycompany-user-uploads     | us-east-1
# ml-datasets   | gcp      | mycompany-ml-datasets      | us-central1
```

## Monitoring and Troubleshooting

### Check Gateway Health

```bash
# Check if gateway is running
kubectl get pods -n cloudless-blob -l app=bucket-gateway

# View gateway logs
kubectl logs -n cloudless-blob -l app=bucket-gateway --tail=100

# Check metrics
kubectl port-forward -n cloudless-blob svc/bucket-gateway 9090:9090
curl http://localhost:9090/metrics
```

### Common Issues and Solutions

#### Issue: "Bucket not found" error

**Problem:** Your application gets a 404 error when trying to access a bucket.

**Solution:**
```bash
# 1. Check if bucket exists
kubectl get bucket -n cloudless-blob

# 2. Check routing table
./scripts/show-routes.sh | grep your-bucket-name

# 3. If not found, create the bucket
kubectl apply -f your-bucket.yaml

# 4. Verify it's Ready
kubectl get bucket your-bucket-name -n cloudless-blob
```

#### Issue: Slow performance

**Problem:** Uploads and downloads are slower than expected.

**Solution:**
```bash
# 1. Check gateway resource usage
kubectl top pods -n cloudless-blob

# 2. Scale gateway horizontally
kubectl scale deployment bucket-gateway -n cloudless-blob --replicas=5

# 3. Check if routing cache is enabled
kubectl logs -n cloudless-blob -l app=bucket-gateway | grep "cache hit"

# 4. Verify you're in the same region as your bucket
```

#### Issue: Migration is stuck

**Problem:** Migration stays in COPYING phase for too long.

**Solution:**
```bash
# 1. Check migration status
kubectl describe migration your-migration -n cloudless-blob

# 2. Check migrator logs
kubectl logs -n cloudless-blob -l migration=your-migration

# 3. Increase workers for faster migration
kubectl edit migration your-migration
# Change spec.strategy.copyWorkers to higher value (e.g., 100)

# 4. Check for errors
kubectl get events -n cloudless-blob --field-selector involvedObject.name=your-migration
```

#### Issue: Authentication failures

**Problem:** Getting "Access Denied" or "Invalid Signature" errors.

**Solution:**
```bash
# 1. Verify your credentials
aws configure list

# 2. Check if credentials are in Kubernetes
kubectl get secret cloud-credentials -n cloudless-blob

# 3. Test with AWS CLI
aws s3 ls --endpoint-url $GATEWAY_URL

# 4. Check gateway logs for auth errors
kubectl logs -n cloudless-blob -l app=bucket-gateway | grep -i "auth\|denied"
```

#### Issue: Can't connect to gateway

**Problem:** Connection timeout or connection refused.

**Solution:**
```bash
# 1. Check if gateway is running
kubectl get pods -n cloudless-blob -l app=bucket-gateway

# 2. Check service
kubectl get svc -n cloudless-blob bucket-gateway

# 3. Port-forward for local testing
kubectl port-forward -n cloudless-blob svc/bucket-gateway 8080:8080

# 4. Try connecting to localhost
aws s3 ls --endpoint-url http://localhost:8080
```

### Viewing Logs

```bash
# Gateway logs (request/response)
kubectl logs -n cloudless-blob -l app=bucket-gateway -f

# Operator logs (bucket management)
kubectl logs -n cloudless-blob -l app=bucket-operator -f

# Migration logs
kubectl logs -n cloudless-blob -l app=bucket-migrator -f

# All logs
kubectl logs -n cloudless-blob --all-containers -f
```

### Performance Metrics

```bash
# Port-forward metrics endpoint
kubectl port-forward -n cloudless-blob svc/bucket-gateway 9090:9090

# View request metrics
curl http://localhost:9090/metrics | grep bucket_gateway_requests_total

# View latency
curl http://localhost:9090/metrics | grep bucket_gateway_request_duration
```

## Best Practices

### 1. Naming Conventions

```bash
# Use descriptive logical names
✅ Good: "user-profile-images", "ml-training-datasets", "backup-databases"
❌ Bad: "bucket1", "data", "stuff"

# Use consistent physical naming
✅ Good: "mycompany-prod-user-profiles", "mycompany-staging-ml-datasets"
❌ Bad: "randomname123", "test", "asdf"
```

### 2. Migration Strategy

```bash
# For large datasets:
- Use more workers: 50-100
- Enable syncBeforeCutover: true
- Keep deleteSourceAfter: false initially

# For small datasets:
- Use fewer workers: 10-20
- Can skip sync phase if downtime is acceptable
- Can delete source immediately if confident
```

### 3. Security

```bash
# Rotate credentials regularly
kubectl create secret generic cloud-credentials \
  --from-literal=aws-access-key=NEW_KEY \
  --dry-run=client -o yaml | kubectl apply -f -

# Restart gateway to pick up new credentials
kubectl rollout restart deployment/bucket-gateway -n cloudless-blob

# Use separate credentials per environment
# dev, staging, prod should have different access keys
```

### 4. Cost Optimization

```bash
# Choose regions wisely
# Same region as your app = lower latency + lower egress costs

# Use appropriate storage classes
# For cold data, use cheaper storage tiers

# Monitor your usage
# Set up billing alerts in your cloud provider

# Use server-side copy for migrations when possible
# Migration within same provider = free transfers
```

## FAQ

**Q: Does my application need to change to use Cloudless Blob?**
A: No! If you're already using S3 SDK, just change the endpoint URL. Your existing code works as-is.

**Q: What happens during migration? Will my app go down?**
A: No downtime! During COPYING and SYNCING phases, your app continues reading/writing to the source. Only during CUTOVER (which takes seconds) does traffic switch to the destination.

**Q: Can I rollback a migration?**
A: Yes, you can update the routing table to point back to the source bucket at any time.

**Q: How fast can migrations run?**
A: Depends on data size and cloud providers. Same-cloud migrations can be 10-50 GB/s (server-side copy). Cross-cloud migrations are typically 500 MB/s to 2 GB/s.

**Q: Do I need Kubernetes to use Cloudless Blob?**
A: For production deployment, yes. For local testing, you can run components directly with Docker Compose.

**Q: What S3 API features are supported?**
A: Currently supported: GET, PUT, DELETE, LIST objects. Coming soon: multipart uploads, versioning, lifecycle policies, tagging.

**Q: Can I use this with existing buckets?**
A: Yes! Just create a Bucket resource that points to your existing physical bucket. No data migration needed unless you want to move clouds.

**Q: What about security and compliance?**
A: Cloudless Blob supports encryption at rest (KMS), encryption in transit (TLS), and integrates with cloud provider IAM. All audit logs are preserved.

**Q: How much does this cost?**
A: The software is open-source (free). You only pay for:
- Cloud storage costs (same as using clouds directly)
- Kubernetes compute for running the gateway/operator (minimal)
- Data transfer costs during migrations

**Q: Can I contribute or get support?**
A: Yes! See CONTRIBUTING.md for contributing guidelines. For support, open an issue on GitHub.

## Next Steps

Now that you understand how to use Cloudless Blob:

1. **Start small:** Create one bucket and test with your application
2. **Monitor:** Set up metrics and logging
3. **Expand:** Add more buckets as needed
4. **Plan migrations:** When you're ready to switch clouds, create a migration plan
5. **Optimize:** Review performance and costs regularly

## Additional Resources

- [Technical README](README.md) - Architecture and implementation details
- [Authentication Guide](docs/auth-subsystem-design.md) - Deep dive into auth
- [Migration Guide](docs/migration-subsystem-design.md) - Migration engine details
- [Routing Guide](docs/routing-subsystem-design.md) - How routing works
- [Local Testing](QUICK_START_TESTING.md) - Local development setup
- [PostgreSQL Scripts](scripts/POSTGRES_SCRIPTS.md) - Database management

## Getting Help

- Check logs: `kubectl logs -n cloudless-blob -l app=bucket-gateway`
- Review troubleshooting section above
- Search existing issues on GitHub
- Open a new issue with:
  - What you're trying to do
  - What you expected
  - What actually happened
  - Relevant logs and configuration

---

**Remember:** The key advantage of Cloudless Blob is freedom. You're never locked into one cloud provider. Your application uses logical bucket names, and you can switch the underlying cloud storage anytime without changing a single line of application code.
