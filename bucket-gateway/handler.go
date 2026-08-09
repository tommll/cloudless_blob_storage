package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

// GatewayHandler handles all S3 API requests
type GatewayHandler struct {
	routing       *RoutingTable
	auth          *AuthService
	cloudManager  *CloudManager
	observability *ObservabilityService
}

func NewGatewayHandler(
	routing *RoutingTable,
	auth *AuthService,
	cloudManager *CloudManager,
	observability *ObservabilityService,
) *GatewayHandler {
	return &GatewayHandler{
		routing:       routing,
		auth:          auth,
		cloudManager:  cloudManager,
		observability: observability,
	}
}

// GetObject handles GET /{bucket}/{key}
func (h *GatewayHandler) GetObject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vars := mux.Vars(r)
	bucket := vars["bucket"]
	key := vars["key"]

	// Get authenticated principal
	principal := getPrincipalFromContext(ctx)

	// Authorize request
	if err := h.auth.Authorize(ctx, principal, "GetObject", bucket, key); err != nil {
		h.observability.RecordAuthFailure(bucket, "GetObject")
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// Get bucket route
	route, err := h.routing.GetRoute(ctx, bucket)
	if err != nil {
		http.Error(w, "Bucket not found", http.StatusNotFound)
		return
	}

	// Check read-only status
	if route.ReadOnly && r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Bucket is read-only", http.StatusForbidden)
		return
	}

	// Get cloud client
	client, err := h.cloudManager.GetClient(route.Provider)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	// Fetch object from backing storage
	startTime := time.Now()
	obj, err := client.GetObject(ctx, route.PhysicalName, key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer obj.Body.Close()

	// Record metrics
	h.observability.RecordRequest(bucket, key, "GetObject", time.Since(startTime), obj.Size)

	// Stream response
	w.Header().Set("Content-Type", obj.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(int(obj.Size)))
	w.Header().Set("ETag", obj.ETag)

	if _, err := io.Copy(w, obj.Body); err != nil {
		h.observability.RecordError(bucket, "GetObject", err)
	}
}

// PutObject handles PUT /{bucket}/{key}
func (h *GatewayHandler) PutObject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vars := mux.Vars(r)
	bucket := vars["bucket"]
	key := vars["key"]

	principal := getPrincipalFromContext(ctx)

	// Authorize
	if err := h.auth.Authorize(ctx, principal, "PutObject", bucket, key); err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// Get route
	route, err := h.routing.GetRoute(ctx, bucket)
	if err != nil {
		http.Error(w, "Bucket not found", http.StatusNotFound)
		return
	}

	// Check read-only
	if route.ReadOnly {
		http.Error(w, "Bucket is read-only", http.StatusForbidden)
		return
	}

	// Get client
	client, err := h.cloudManager.GetClient(route.Provider)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	// Upload object
	startTime := time.Now()
	metadata := extractMetadata(r)

	result, err := client.PutObject(ctx, route.PhysicalName, key, r.Body, r.ContentLength, metadata)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.observability.RecordRequest(bucket, key, "PutObject", time.Since(startTime), r.ContentLength)

	w.Header().Set("ETag", result.ETag)
	w.WriteHeader(http.StatusOK)
}

// DeleteObject handles DELETE /{bucket}/{key}
func (h *GatewayHandler) DeleteObject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vars := mux.Vars(r)
	bucket := vars["bucket"]
	key := vars["key"]

	principal := getPrincipalFromContext(ctx)

	if err := h.auth.Authorize(ctx, principal, "DeleteObject", bucket, key); err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	route, err := h.routing.GetRoute(ctx, bucket)
	if err != nil {
		http.Error(w, "Bucket not found", http.StatusNotFound)
		return
	}

	if route.ReadOnly {
		http.Error(w, "Bucket is read-only", http.StatusForbidden)
		return
	}

	client, err := h.cloudManager.GetClient(route.Provider)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	startTime := time.Now()
	if err := client.DeleteObject(ctx, route.PhysicalName, key); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.observability.RecordRequest(bucket, key, "DeleteObject", time.Since(startTime), 0)
	w.WriteHeader(http.StatusNoContent)
}

// ListObjects handles GET /{bucket}
func (h *GatewayHandler) ListObjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vars := mux.Vars(r)
	bucket := vars["bucket"]

	principal := getPrincipalFromContext(ctx)

	if err := h.auth.Authorize(ctx, principal, "ListObjects", bucket, ""); err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	route, err := h.routing.GetRoute(ctx, bucket)
	if err != nil {
		http.Error(w, "Bucket not found", http.StatusNotFound)
		return
	}

	client, err := h.cloudManager.GetClient(route.Provider)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	// Parse query parameters
	prefix := r.URL.Query().Get("prefix")
	marker := r.URL.Query().Get("marker")
	maxKeys := getIntParam(r, "max-keys", 1000)

	startTime := time.Now()
	result, err := client.ListObjects(ctx, route.PhysicalName, prefix, marker, maxKeys)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.observability.RecordRequest(bucket, "", "ListObjects", time.Since(startTime), 0)

	w.Header().Set("Content-Type", "application/xml")
	json.NewEncoder(w).Encode(result)
}

// HeadBucket handles HEAD /{bucket}
func (h *GatewayHandler) HeadBucket(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement
	w.WriteHeader(http.StatusOK)
}

// HeadObject handles HEAD /{bucket}/{key}
func (h *GatewayHandler) HeadObject(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement
	w.WriteHeader(http.StatusOK)
}

// InitiateMultipartUpload handles POST /{bucket}/{key}?uploads
func (h *GatewayHandler) InitiateMultipartUpload(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement multipart upload
	w.WriteHeader(http.StatusOK)
}

// UploadPart handles PUT /{bucket}/{key}?partNumber=X&uploadId=Y
func (h *GatewayHandler) UploadPart(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement
	w.WriteHeader(http.StatusOK)
}

// CompleteMultipartUpload handles POST /{bucket}/{key}?uploadId=X
func (h *GatewayHandler) CompleteMultipartUpload(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement
	w.WriteHeader(http.StatusOK)
}

// HealthCheck handles GET /health
func (h *GatewayHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "healthy",
		"version": "1.0.0",
	})
}

// Helper functions
func getPrincipalFromContext(ctx context.Context) *Principal {
	// Extract from context set by auth middleware
	if p := ctx.Value("principal"); p != nil {
		return p.(*Principal)
	}
	return nil
}

// extractMetadata pulls S3 user metadata off the request. Only x-amz-meta-*
// headers are user metadata; forwarding every header makes the backing store
// reject the upload on names it reserves (Content-Type, Authorization, ...).
func extractMetadata(r *http.Request) map[string]string {
	metadata := make(map[string]string)
	for key, values := range r.Header {
		name, ok := strings.CutPrefix(strings.ToLower(key), "x-amz-meta-")
		if ok && name != "" && len(values) > 0 {
			metadata[name] = values[0]
		}
	}
	return metadata
}

func getIntParam(r *http.Request, key string, defaultValue int) int {
	// TODO: Parse int from query param
	return defaultValue
}
