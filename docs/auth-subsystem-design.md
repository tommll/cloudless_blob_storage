# Authentication & Authorization Subsystem Design

## Overview

The Auth subsystem provides dual authentication (Spiffe + Access Keys) and ABAC authorization for the Cloudless Blob system.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    API Gateway (Istio)                   │
│              mTLS + Spiffe Identity Injection            │
└────────────────────┬────────────────────────────────────┘
                     │
┌────────────────────▼────────────────────────────────────┐
│              Bucket-Gateway Auth Layer                   │
│                                                           │
│  ┌──────────────┐         ┌─────────────────┐           │
│  │   Spiffe     │         │   AWS Sig V4    │           │
│  │  Verifier    │         │    Verifier     │           │
│  └──────┬───────┘         └────────┬────────┘           │
│         │                          │                     │
│         └──────────┬───────────────┘                     │
│                    │                                      │
│         ┌──────────▼──────────┐                          │
│         │  Principal Extractor │                         │
│         └──────────┬───────────┘                         │
└────────────────────┼─────────────────────────────────────┘
                     │
┌────────────────────▼────────────────────────────────────┐
│               ABAC Authorization Service                 │
│                                                           │
│  ┌────────────────────────────────────────────┐          │
│  │  Policy Engine (OPA/Cedar)                 │          │
│  │                                             │          │
│  │  Rules:                                     │          │
│  │  - Namespace-based access                   │          │
│  │  - Resource-level permissions               │          │
│  │  - Attribute-based conditions               │          │
│  └────────────────────────────────────────────┘          │
└──────────────────────────────────────────────────────────┘
```

## Authentication Methods

### 1. Spiffe/mTLS (Preferred for Internal Services)

**Flow:**
1. Client establishes mTLS connection via Istio
2. Istio injects Spiffe ID in `X-Forwarded-Client-Cert` header
3. Gateway extracts Spiffe ID from certificate URI SAN
4. Creates Principal with Spiffe identity

**Example Spiffe ID:**
```
spiffe://cluster.local/ns/data-pipeline/sa/etl-service
```

**Code Path:**
```go
func (v *SpiffeVerifier) Verify(r *http.Request) (string, error) {
    // Extract client cert from Istio header
    certHeader := r.Header.Get("X-Forwarded-Client-Cert")

    // Parse certificate
    cert, err := x509.ParseCertificate(certData)

    // Extract Spiffe ID from URI SAN
    for _, uri := range cert.URIs {
        if strings.HasPrefix(uri.String(), "spiffe://") {
            return uri.String(), nil
        }
    }
}
```

### 2. AWS Signature Version 4 (for External Clients)

**Flow:**
1. Client signs request with access key/secret
2. Gateway extracts Authorization header
3. Looks up secret key from secure storage
4. Computes expected signature
5. Compares signatures using constant-time comparison

**Authorization Header Format:**
```
AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20230524/us-east-1/s3/aws4_request,
SignedHeaders=host;x-amz-date,
Signature=abc123...
```

**Code Path:**
```go
func (a *AuthService) authenticateAWSv4(r *http.Request, authHeader string) (*Principal, error) {
    // 1. Parse credential scope
    credentials := parseCredentials(authHeader)
    accessKeyID := credentials["Credential"]

    // 2. Look up secret key (from Vault/Secret Manager)
    secretKey := a.accessKeys[accessKeyID]

    // 3. Build canonical request
    canonicalRequest := buildCanonicalRequest(r)

    // 4. Compute signature
    expectedSig := hmacSHA256(secretKey, canonicalRequest)

    // 5. Constant-time comparison
    if !hmac.Equal(providedSig, expectedSig) {
        return nil, errors.New("signature mismatch")
    }
}
```

## Authorization (ABAC)

### Policy Structure

```json
{
  "principal": "spiffe://cluster.local/ns/data-pipeline/sa/etl-service",
  "namespace": "BLOB",
  "action": "PutObject",
  "resource": {
    "bucket": "analytics-data",
    "object": "events/2023-05-24/*"
  },
  "attributes": {
    "team": "data-engineering",
    "environment": "production"
  }
}
```

### Authorization Flow

```
Request → Extract Principal → Build AuthZ Request → Query Policy Engine → Allow/Deny
```

### Policy Examples

**Example 1: Service-to-Service Access**
```rego
# OPA Policy
package blob.authz

allow {
    input.principal == "spiffe://cluster.local/ns/ml/sa/training"
    input.action == "GetObject"
    startswith(input.resource.bucket, "ml-datasets-")
}
```

**Example 2: Attribute-Based Access**
```rego
allow {
    input.attributes.team == "data-engineering"
    input.action in ["PutObject", "GetObject", "ListObjects"]
    input.resource.bucket in data.team_buckets[input.attributes.team]
}
```

**Example 3: Time-Based Access**
```rego
allow {
    # Read-only during business hours for backup service
    input.principal == "spiffe://cluster.local/ns/backup/sa/daily-backup"
    input.action == "GetObject"
    time.now_ns() < time.parse_rfc3339_ns("2023-05-24T18:00:00Z")
}
```

## Security Features

### 1. Credential Storage

**Access Keys:**
- Stored in HashiCorp Vault or AWS Secrets Manager
- Rotated every 90 days
- Encrypted at rest with KMS

**API:**
```go
type CredentialStore interface {
    GetSecretKey(ctx context.Context, accessKeyID string) (string, error)
    RotateKey(ctx context.Context, accessKeyID string) error
    RevokeKey(ctx context.Context, accessKeyID string) error
}
```

### 2. Audit Logging

Every authorization decision is logged:

```json
{
  "timestamp": "2023-05-24T10:30:00Z",
  "principal": "spiffe://cluster.local/ns/app/sa/web",
  "action": "GetObject",
  "bucket": "user-uploads",
  "object": "profile-pics/user123.jpg",
  "decision": "allow",
  "latency_ms": 5,
  "source_ip": "10.0.1.45"
}
```

### 3. Rate Limiting

Per-principal rate limits:
```go
type RateLimiter struct {
    // Token bucket per principal
    limits map[string]*TokenBucket

    // Default: 1000 req/s per principal
    defaultRate float64
}
```

## Integration Points

### Gateway Integration

```go
// Middleware chain
func setupAuthMiddleware() []Middleware {
    return []Middleware{
        mTLSMiddleware,           // Extract Spiffe ID
        authenticationMiddleware,  // Verify credentials
        authorizationMiddleware,   // Check ABAC policy
        auditLoggingMiddleware,    // Log decision
    }
}
```

### ABAC Service Integration

```go
type ABACClient struct {
    endpoint string
    client   *http.Client
}

func (c *ABACClient) Authorize(ctx context.Context, req *AuthzRequest) (*AuthzResponse, error) {
    // POST /v1/authorize
    resp, err := c.client.Post(c.endpoint, "application/json", reqBody)

    // Parse response
    var authzResp AuthzResponse
    json.NewDecoder(resp.Body).Decode(&authzResp)

    return &authzResp, nil
}
```

## Deployment Considerations

### High Availability

- Deploy ABAC service with 3+ replicas
- Local caching of policy decisions (TTL: 5 minutes)
- Circuit breaker for ABAC service failures

### Performance

- Policy evaluation < 10ms (p99)
- Cache hit ratio > 90%
- Signature verification < 5ms

### Monitoring

**Metrics:**
- `auth_requests_total{method, status}`
- `auth_latency_seconds{method}`
- `auth_failures_total{reason}`
- `abac_cache_hit_ratio`

**Alerts:**
- Auth failure rate > 5%
- ABAC latency > 50ms (p99)
- Cache hit ratio < 80%
