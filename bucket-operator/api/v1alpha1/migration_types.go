package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// MigrationSpec defines the desired state of Migration
type MigrationSpec struct {
	// BucketRef references the bucket to migrate
	BucketRef BucketReference `json:"bucketRef"`

	// Source defines the source bucket configuration
	Source BucketLocation `json:"source"`

	// Destination defines the target bucket configuration
	Destination BucketLocation `json:"destination"`

	// Strategy defines the migration strategy
	Strategy MigrationStrategy `json:"strategy,omitempty"`

	// Schedule defines when to run the migration (cron format)
	Schedule string `json:"schedule,omitempty"`

	// Paused allows pausing an ongoing migration
	Paused bool `json:"paused,omitempty"`
}

// BucketReference references a Bucket resource
type BucketReference struct {
	Name string `json:"name"`
}

// BucketLocation defines a bucket location
type BucketLocation struct {
	Provider     string `json:"provider"`
	Region       string `json:"region"`
	PhysicalName string `json:"physicalName"`
}

// MigrationStrategy defines how to perform the migration
type MigrationStrategy struct {
	// CopyWorkers is the number of parallel workers for copying
	CopyWorkers int `json:"copyWorkers,omitempty"`

	// SyncBeforeCutover runs a final sync before switching
	SyncBeforeCutover bool `json:"syncBeforeCutover,omitempty"`

	// DeleteSourceAfter deletes source bucket after successful migration
	DeleteSourceAfter bool `json:"deleteSourceAfter,omitempty"`
}

// MigrationStatus defines the observed state of Migration
type MigrationStatus struct {
	// Phase represents the current migration phase
	Phase MigrationPhase `json:"phase,omitempty"`

	// Conditions represent the latest available observations
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// StartTime is when the migration started
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// CompletionTime is when the migration completed
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`

	// Progress tracks migration progress
	Progress MigrationProgress `json:"progress,omitempty"`

	// LastSyncTime is the last sync operation time
	LastSyncTime *metav1.Time `json:"lastSyncTime,omitempty"`
}

// MigrationPhase represents the current phase of migration
type MigrationPhase string

const (
	MigrationPhasePending    MigrationPhase = "Pending"
	MigrationPhaseCopying    MigrationPhase = "Copying"
	MigrationPhaseSyncing    MigrationPhase = "Syncing"
	MigrationPhaseCutover    MigrationPhase = "Cutover"
	MigrationPhaseCompleted  MigrationPhase = "Completed"
	MigrationPhaseFailed     MigrationPhase = "Failed"
)

// MigrationProgress tracks the progress of migration
type MigrationProgress struct {
	// TotalObjects is the total number of objects to migrate
	TotalObjects int64 `json:"totalObjects,omitempty"`

	// CopiedObjects is the number of objects copied so far
	CopiedObjects int64 `json:"copiedObjects,omitempty"`

	// TotalBytes is the total size in bytes
	TotalBytes int64 `json:"totalBytes,omitempty"`

	// CopiedBytes is the number of bytes copied
	CopiedBytes int64 `json:"copiedBytes,omitempty"`

	// PercentComplete is the completion percentage
	PercentComplete float64 `json:"percentComplete,omitempty"`

	// EstimatedTimeRemaining in seconds
	EstimatedTimeRemaining int64 `json:"estimatedTimeRemaining,omitempty"`
}

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:resource:scope=Cluster
//+kubebuilder:printcolumn:name="Bucket",type=string,JSONPath=`.spec.bucketRef.name`
//+kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
//+kubebuilder:printcolumn:name="Progress",type=string,JSONPath=`.status.progress.percentComplete`
//+kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Migration is the Schema for the migrations API
type Migration struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MigrationSpec   `json:"spec,omitempty"`
	Status MigrationStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// MigrationList contains a list of Migration
type MigrationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Migration `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Migration{}, &MigrationList{})
}

// DeepCopyInto copies all properties of this object into another object of the same type
func (in *Migration) DeepCopyInto(out *Migration) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy creates a deep copy of the object
func (in *Migration) DeepCopy() *Migration {
	if in == nil {
		return nil
	}
	out := new(Migration)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject creates a deep copy as runtime.Object
func (in *Migration) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies all properties into another object
func (in *MigrationList) DeepCopyInto(out *MigrationList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		in, out := &in.Items, &out.Items
		*out = make([]Migration, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}

// DeepCopy creates a deep copy of the object
func (in *MigrationList) DeepCopy() *MigrationList {
	if in == nil {
		return nil
	}
	out := new(MigrationList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject creates a deep copy as runtime.Object
func (in *MigrationList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies all properties into another object
func (in *MigrationSpec) DeepCopyInto(out *MigrationSpec) {
	*out = *in
	out.BucketRef = in.BucketRef
	out.Source = in.Source
	out.Destination = in.Destination
	out.Strategy = in.Strategy
}

// DeepCopy creates a deep copy of the object
func (in *MigrationSpec) DeepCopy() *MigrationSpec {
	if in == nil {
		return nil
	}
	out := new(MigrationSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies all properties into another object
func (in *MigrationStatus) DeepCopyInto(out *MigrationStatus) {
	*out = *in
	if in.Conditions != nil {
		in, out := &in.Conditions, &out.Conditions
		*out = make([]metav1.Condition, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
	if in.StartTime != nil {
		in, out := &in.StartTime, &out.StartTime
		*out = (*in).DeepCopy()
	}
	if in.CompletionTime != nil {
		in, out := &in.CompletionTime, &out.CompletionTime
		*out = (*in).DeepCopy()
	}
	if in.LastSyncTime != nil {
		in, out := &in.LastSyncTime, &out.LastSyncTime
		*out = (*in).DeepCopy()
	}
	out.Progress = in.Progress
}

// DeepCopy creates a deep copy of the object
func (in *MigrationStatus) DeepCopy() *MigrationStatus {
	if in == nil {
		return nil
	}
	out := new(MigrationStatus)
	in.DeepCopyInto(out)
	return out
}
