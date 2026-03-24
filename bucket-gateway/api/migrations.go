package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/gorilla/mux"
	"k8s.io/apimachinery/pkg/api/errors"
)

// MigrationsHandler handles HTTP requests for migration operations
type MigrationsHandler struct {
	k8sClient *K8sClient
}

// NewMigrationsHandler creates a new migrations API handler
func NewMigrationsHandler(k8sClient *K8sClient) *MigrationsHandler {
	return &MigrationsHandler{
		k8sClient: k8sClient,
	}
}

// CreateMigration handles POST /api/v1/migrations
func (h *MigrationsHandler) CreateMigration(w http.ResponseWriter, r *http.Request) {
	var req CreateMigrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", err.Error())
		return
	}

	// Validate request
	if err := h.validateCreateRequest(req); err != nil {
		h.respondError(w, http.StatusBadRequest, "validation_error", err.Error(), nil)
		return
	}

	// Convert request to Migration CRD
	migration := fromCreateRequest(req)

	// Create migration
	if err := h.k8sClient.CreateMigration(r.Context(), migration); err != nil {
		if errors.IsAlreadyExists(err) {
			h.respondError(w, http.StatusConflict, "already_exists", fmt.Sprintf("Migration '%s' already exists", req.Name), nil)
			return
		}
		log.Printf("Failed to create migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Failed to create migration", err.Error())
		return
	}

	// Fetch the created migration to return with status
	created, err := h.k8sClient.GetMigration(r.Context(), req.Name)
	if err != nil {
		log.Printf("Failed to fetch created migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Migration created but failed to fetch", err.Error())
		return
	}

	resp := toMigrationResponse(created)
	h.respondJSON(w, http.StatusCreated, resp)
}

// ListMigrations handles GET /api/v1/migrations
func (h *MigrationsHandler) ListMigrations(w http.ResponseWriter, r *http.Request) {
	migrationList, err := h.k8sClient.ListMigrations(r.Context())
	if err != nil {
		log.Printf("Failed to list migrations: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Failed to list migrations", err.Error())
		return
	}

	items := make([]MigrationResponse, 0, len(migrationList.Items))
	for _, m := range migrationList.Items {
		items = append(items, toMigrationResponse(&m))
	}

	resp := MigrationListResponse{
		Items: items,
		Total: len(items),
	}

	h.respondJSON(w, http.StatusOK, resp)
}

// GetMigration handles GET /api/v1/migrations/:name
func (h *MigrationsHandler) GetMigration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]

	if name == "" {
		h.respondError(w, http.StatusBadRequest, "invalid_request", "Migration name is required", nil)
		return
	}

	migration, err := h.k8sClient.GetMigration(r.Context(), name)
	if err != nil {
		if errors.IsNotFound(err) {
			h.respondError(w, http.StatusNotFound, "not_found", fmt.Sprintf("Migration '%s' not found", name), nil)
			return
		}
		log.Printf("Failed to get migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Failed to get migration", err.Error())
		return
	}

	resp := toMigrationResponse(migration)
	h.respondJSON(w, http.StatusOK, resp)
}

// DeleteMigration handles DELETE /api/v1/migrations/:name
func (h *MigrationsHandler) DeleteMigration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]

	if name == "" {
		h.respondError(w, http.StatusBadRequest, "invalid_request", "Migration name is required", nil)
		return
	}

	if err := h.k8sClient.DeleteMigration(r.Context(), name); err != nil {
		if errors.IsNotFound(err) {
			h.respondError(w, http.StatusNotFound, "not_found", fmt.Sprintf("Migration '%s' not found", name), nil)
			return
		}
		log.Printf("Failed to delete migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Failed to delete migration", err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// PatchMigration handles PATCH /api/v1/migrations/:name
func (h *MigrationsHandler) PatchMigration(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]

	if name == "" {
		h.respondError(w, http.StatusBadRequest, "invalid_request", "Migration name is required", nil)
		return
	}

	var req PatchMigrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", err.Error())
		return
	}

	// Get existing migration
	migration, err := h.k8sClient.GetMigration(r.Context(), name)
	if err != nil {
		if errors.IsNotFound(err) {
			h.respondError(w, http.StatusNotFound, "not_found", fmt.Sprintf("Migration '%s' not found", name), nil)
			return
		}
		log.Printf("Failed to get migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Failed to get migration", err.Error())
		return
	}

	// Apply patch
	if req.Paused != nil {
		migration.Spec.Paused = *req.Paused
	}

	// Update migration
	if err := h.k8sClient.UpdateMigration(r.Context(), migration); err != nil {
		log.Printf("Failed to update migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Failed to update migration", err.Error())
		return
	}

	// Fetch updated migration
	updated, err := h.k8sClient.GetMigration(r.Context(), name)
	if err != nil {
		log.Printf("Failed to fetch updated migration: %v", err)
		h.respondError(w, http.StatusInternalServerError, "internal_error", "Migration updated but failed to fetch", err.Error())
		return
	}

	resp := toMigrationResponse(updated)
	h.respondJSON(w, http.StatusOK, resp)
}

// validateCreateRequest validates the create migration request
func (h *MigrationsHandler) validateCreateRequest(req CreateMigrationRequest) error {
	if req.Name == "" {
		return fmt.Errorf("name is required")
	}
	if req.BucketRef.Name == "" {
		return fmt.Errorf("bucketRef.name is required")
	}
	if req.Source.Provider == "" {
		return fmt.Errorf("source.provider is required")
	}
	if req.Source.PhysicalName == "" {
		return fmt.Errorf("source.physicalName is required")
	}
	if req.Destination.Provider == "" {
		return fmt.Errorf("destination.provider is required")
	}
	if req.Destination.PhysicalName == "" {
		return fmt.Errorf("destination.physicalName is required")
	}

	// Validate provider values
	validProviders := map[string]bool{"aws": true, "azure": true, "gcp": true, "minio": true}
	if !validProviders[req.Source.Provider] {
		return fmt.Errorf("invalid source.provider: %s (must be one of: aws, azure, gcp, minio)", req.Source.Provider)
	}
	if !validProviders[req.Destination.Provider] {
		return fmt.Errorf("invalid destination.provider: %s (must be one of: aws, azure, gcp, minio)", req.Destination.Provider)
	}

	return nil
}

// respondJSON sends a JSON response
func (h *MigrationsHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("Failed to encode JSON response: %v", err)
	}
}

// respondError sends an error response
func (h *MigrationsHandler) respondError(w http.ResponseWriter, status int, errorCode, message string, details interface{}) {
	resp := ErrorResponse{
		Error:   errorCode,
		Message: message,
		Details: details,
	}
	h.respondJSON(w, status, resp)
}
