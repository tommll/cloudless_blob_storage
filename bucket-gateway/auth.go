package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Principal represents an authenticated entity
type Principal struct {
	ID         string
	Type       PrincipalType
	SpiffeID   string // For Istio/mTLS auth
	AccessKey  string // For AWS-style auth
	Attributes map[string]string
}

type PrincipalType string

const (
	PrincipalTypeSpiffe    PrincipalType = "spiffe"
	PrincipalTypeAccessKey PrincipalType = "access_key"
)

// AuthService handles authentication and authorization
type AuthService struct {
	accessKeys     map[string]string // accessKeyID -> secretKey
	abacClient     ABACClient
	spiffeVerifier SpiffeVerifier
}

// ABACClient interface for authorization service
type ABACClient interface {
	Authorize(ctx context.Context, req *AuthzRequest) (*AuthzResponse, error)
}

// SpiffeVerifier verifies Spiffe identities from Istio
type SpiffeVerifier interface {
	Verify(r *http.Request) (string, error)
}

// AuthzRequest represents an authorization request
type AuthzRequest struct {
	Principal  string            `json:"principal"`
	Namespace  string            `json:"namespace"`
	Action     string            `json:"action"`
	Bucket     string            `json:"bucket"`
	Object     string            `json:"object"`
	Attributes map[string]string `json:"attributes"`
}

// AuthzResponse represents authorization decision
type AuthzResponse struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

func NewAuthService(config AuthConfig) *AuthService {
	return &AuthService{
		accessKeys:     loadAccessKeys(config),
		abacClient:     newABACClient(config),
		spiffeVerifier: newSpiffeVerifier(config),
	}
}

// Authenticate extracts and validates principal from request
func (a *AuthService) Authenticate(r *http.Request) (*Principal, error) {
	// Try Spiffe/mTLS first (preferred for internal services)
	if spiffeID, err := a.spiffeVerifier.Verify(r); err == nil {
		return &Principal{
			ID:       spiffeID,
			Type:     PrincipalTypeSpiffe,
			SpiffeID: spiffeID,
		}, nil
	}

	// Fall back to AWS-style signature authentication
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "AWS4-HMAC-SHA256") {
		return a.authenticateAWSv4(r, authHeader)
	}

	return nil, errors.New("no valid authentication method found")
}

// authenticateAWSv4 validates AWS Signature Version 4
func (a *AuthService) authenticateAWSv4(r *http.Request, authHeader string) (*Principal, error) {
	// Parse authorization header
	// Format: AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;range;x-amz-date, Signature=fe5f80f77d5fa3beca038a248ff027d0445342fe2855ddc963176630326f1024

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 {
		return nil, errors.New("invalid authorization header")
	}

	credentials := parseCredentials(parts[1])
	accessKeyID := credentials["Credential"]
	signature := credentials["Signature"]

	// Look up secret key
	secretKey, ok := a.accessKeys[accessKeyID]
	if !ok {
		return nil, errors.New("invalid access key")
	}

	// Verify signature
	if !a.verifySignature(r, secretKey, signature) {
		return nil, errors.New("signature mismatch")
	}

	return &Principal{
		ID:        accessKeyID,
		Type:      PrincipalTypeAccessKey,
		AccessKey: accessKeyID,
	}, nil
}

// verifySignature validates the request signature
func (a *AuthService) verifySignature(r *http.Request, secretKey, providedSignature string) bool {
	// Build canonical request
	canonicalRequest := buildCanonicalRequest(r)

	// Calculate signature
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write([]byte(canonicalRequest))
	expectedSignature := hex.EncodeToString(h.Sum(nil))

	return hmac.Equal([]byte(providedSignature), []byte(expectedSignature))
}

// Authorize checks if principal can perform action on resource
func (a *AuthService) Authorize(ctx context.Context, principal *Principal, action, bucket, object string) error {
	if principal == nil {
		return errors.New("no principal provided")
	}

	req := &AuthzRequest{
		Principal:  principal.ID,
		Namespace:  "BLOB",
		Action:     action,
		Bucket:     bucket,
		Object:     object,
		Attributes: principal.Attributes,
	}

	// Call ABAC authorization service
	resp, err := a.abacClient.Authorize(ctx, req)
	if err != nil {
		return err
	}

	if !resp.Allowed {
		return errors.New("access denied: " + resp.Reason)
	}

	return nil
}

// Helper functions
func parseCredentials(credStr string) map[string]string {
	creds := make(map[string]string)
	parts := strings.Split(credStr, ",")
	for _, part := range parts {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 {
			creds[kv[0]] = kv[1]
		}
	}
	return creds
}

func buildCanonicalRequest(r *http.Request) string {
	// Simplified canonical request builder
	// In production, this should follow AWS Signature V4 spec exactly
	return r.Method + "\n" + r.URL.Path + "\n" + r.URL.RawQuery
}

func loadAccessKeys(config AuthConfig) map[string]string {
	// TODO: Load from secure storage (Vault, Secret Manager, etc.)
	return make(map[string]string)
}

func newABACClient(config AuthConfig) ABACClient {
	return &mockABACClient{}
}

func newSpiffeVerifier(config AuthConfig) SpiffeVerifier {
	return &mockSpiffeVerifier{}
}

// Mock implementations
type mockABACClient struct{}

func (m *mockABACClient) Authorize(ctx context.Context, req *AuthzRequest) (*AuthzResponse, error) {
	// TODO: Call actual ABAC service
	return &AuthzResponse{Allowed: true}, nil
}

type mockSpiffeVerifier struct{}

func (m *mockSpiffeVerifier) Verify(r *http.Request) (string, error) {
	// TODO: Extract Spiffe ID from mTLS certificate
	// This would typically use x509.ParseCertificate and extract the URI SAN
	if spiffeHeader := r.Header.Get("X-Forwarded-Client-Cert"); spiffeHeader != "" {
		return "spiffe://cluster.local/ns/default/sa/service-account", nil
	}
	return "", errors.New("no spiffe identity found")
}

// Middleware
func authenticationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip auth for health check
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}

		// Placeholder - integrate with actual auth service
		principal := &Principal{
			ID:   "mock-principal",
			Type: PrincipalTypeSpiffe,
		}

		ctx := context.WithValue(r.Context(), "principal", principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		// Log request details
		_ = time.Since(start)
	})
}

func metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Record metrics
		next.ServeHTTP(w, r)
	})
}
