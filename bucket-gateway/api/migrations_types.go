package api

import (
	"time"

	storagev1alpha1 "github.com/tungle/logical_bucket/bucket-operator/api/v1alpha1"
)

// CreateMigrationRequest represents the API request to create a migration
type CreateMigrationRequest struct {
	Name        string                 `json:"name"`
	BucketRef   BucketReference        `json:"bucketRef"`
	Source      BucketLocationRequest  `json:"source"`
	Destination BucketLocationRequest  `json:"destination"`
	Strategy    MigrationStrategyRequest `json:"strategy,omitempty"`
	Schedule    string                 `json:"schedule,omitempty"`
}

// BucketReference references a bucket
type BucketReference struct {
	Name string `json:"name"`
}

// BucketLocationRequest represents a bucket location in API requests
type BucketLocationRequest struct {
	Provider     string `json:"provider"`
	Region       string `json:"region"`
	PhysicalName string `json:"physicalName"`
}

// MigrationStrategyRequest represents migration strategy in API requests
type MigrationStrategyRequest struct {
	CopyWorkers       int  `json:"copyWorkers,omitempty"`
	SyncBeforeCutover bool `json:"syncBeforeCutover,omitempty"`
	DeleteSourceAfter bool `json:"deleteSourceAfter,omitempty"`
}

// PatchMigrationRequest represents the API request to patch a migration
type PatchMigrationRequest struct {
	Paused *bool `json:"paused,omitempty"`
}

// MigrationResponse represents the API response for a migration
type MigrationResponse struct {
	Name           string                `json:"name"`
	BucketRef      string                `json:"bucketRef"`
	Source         BucketLocationRequest `json:"source"`
	Destination    BucketLocationRequest `json:"destination"`
	Strategy       MigrationStrategyRequest `json:"strategy"`
	Schedule       string                `json:"schedule,omitempty"`
	Paused         bool                  `json:"paused"`
	Phase          string                `json:"phase"`
	Progress       ProgressResponse      `json:"progress"`
	StartTime      *time.Time            `json:"startTime,omitempty"`
	CompletionTime *time.Time            `json:"completionTime,omitempty"`
	LastSyncTime   *time.Time            `json:"lastSyncTime,omitempty"`
	CreatedAt      time.Time             `json:"createdAt"`
}

// MigrationListResponse represents a list of migrations
type MigrationListResponse struct {
	Items []MigrationResponse `json:"items"`
	Total int                 `json:"total"`
}

// ProgressResponse represents migration progress
type ProgressResponse struct {
	TotalObjects           int64   `json:"totalObjects"`
	CopiedObjects          int64   `json:"copiedObjects"`
	TotalBytes             int64   `json:"totalBytes"`
	CopiedBytes            int64   `json:"copiedBytes"`
	PercentComplete        float64 `json:"percentComplete"`
	EstimatedTimeRemaining int64   `json:"estimatedTimeRemaining"`
}

// ErrorResponse represents an API error response
type ErrorResponse struct {
	Error   string      `json:"error"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
}

// toMigrationResponse converts a Kubernetes Migration CRD to API response
func toMigrationResponse(m *storagev1alpha1.Migration) MigrationResponse {
	resp := MigrationResponse{
		Name:      m.Name,
		BucketRef: m.Spec.BucketRef.Name,
		Source: BucketLocationRequest{
			Provider:     m.Spec.Source.Provider,
			Region:       m.Spec.Source.Region,
			PhysicalName: m.Spec.Source.PhysicalName,
		},
		Destination: BucketLocationRequest{
			Provider:     m.Spec.Destination.Provider,
			Region:       m.Spec.Destination.Region,
			PhysicalName: m.Spec.Destination.PhysicalName,
		},
		Strategy: MigrationStrategyRequest{
			CopyWorkers:       m.Spec.Strategy.CopyWorkers,
			SyncBeforeCutover: m.Spec.Strategy.SyncBeforeCutover,
			DeleteSourceAfter: m.Spec.Strategy.DeleteSourceAfter,
		},
		Schedule:  m.Spec.Schedule,
		Paused:    m.Spec.Paused,
		Phase:     string(m.Status.Phase),
		CreatedAt: m.CreationTimestamp.Time,
		Progress: ProgressResponse{
			TotalObjects:           m.Status.Progress.TotalObjects,
			CopiedObjects:          m.Status.Progress.CopiedObjects,
			TotalBytes:             m.Status.Progress.TotalBytes,
			CopiedBytes:            m.Status.Progress.CopiedBytes,
			PercentComplete:        m.Status.Progress.PercentComplete,
			EstimatedTimeRemaining: m.Status.Progress.EstimatedTimeRemaining,
		},
	}

	// Convert time pointers
	if m.Status.StartTime != nil {
		t := m.Status.StartTime.Time
		resp.StartTime = &t
	}
	if m.Status.CompletionTime != nil {
		t := m.Status.CompletionTime.Time
		resp.CompletionTime = &t
	}
	if m.Status.LastSyncTime != nil {
		t := m.Status.LastSyncTime.Time
		resp.LastSyncTime = &t
	}

	return resp
}

// fromCreateRequest converts API request to Kubernetes Migration CRD
func fromCreateRequest(req CreateMigrationRequest) *storagev1alpha1.Migration {
	migration := &storagev1alpha1.Migration{}
	migration.Name = req.Name

	migration.Spec = storagev1alpha1.MigrationSpec{
		BucketRef: storagev1alpha1.BucketReference{
			Name: req.BucketRef.Name,
		},
		Source: storagev1alpha1.BucketLocation{
			Provider:     req.Source.Provider,
			Region:       req.Source.Region,
			PhysicalName: req.Source.PhysicalName,
		},
		Destination: storagev1alpha1.BucketLocation{
			Provider:     req.Destination.Provider,
			Region:       req.Destination.Region,
			PhysicalName: req.Destination.PhysicalName,
		},
		Strategy: storagev1alpha1.MigrationStrategy{
			CopyWorkers:       req.Strategy.CopyWorkers,
			SyncBeforeCutover: req.Strategy.SyncBeforeCutover,
			DeleteSourceAfter: req.Strategy.DeleteSourceAfter,
		},
		Schedule: req.Schedule,
	}

	// Set default values if not provided
	if migration.Spec.Strategy.CopyWorkers == 0 {
		migration.Spec.Strategy.CopyWorkers = 10
	}

	return migration
}
