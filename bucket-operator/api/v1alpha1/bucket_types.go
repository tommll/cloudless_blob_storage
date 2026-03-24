package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// BucketSpec defines the desired state of Bucket
type BucketSpec struct {
	// LogicalName is the name exposed to clients
	LogicalName string `json:"logicalName"`

	// Provider specifies the cloud provider (aws, azure, gcp)
	Provider string `json:"provider"`

	// Region specifies the cloud region
	Region string `json:"region"`

	// PhysicalName is the actual bucket name in the cloud
	// If empty, will be auto-generated
	PhysicalName string `json:"physicalName,omitempty"`

	// ReadOnly marks the bucket as read-only (used during migrations)
	ReadOnly bool `json:"readOnly,omitempty"`

	// Lifecycle policies for the bucket
	Lifecycle *LifecycleConfig `json:"lifecycle,omitempty"`

	// Access control policies
	AccessControl *AccessControlConfig `json:"accessControl,omitempty"`

	// Versioning configuration
	Versioning *VersioningConfig `json:"versioning,omitempty"`
}

// LifecycleConfig defines lifecycle rules
type LifecycleConfig struct {
	Rules []LifecycleRule `json:"rules,omitempty"`
}

// LifecycleRule defines a single lifecycle rule
type LifecycleRule struct {
	ID                   string `json:"id"`
	Prefix               string `json:"prefix,omitempty"`
	ExpirationDays       int    `json:"expirationDays,omitempty"`
	TransitionToArchive  int    `json:"transitionToArchive,omitempty"`
}

// AccessControlConfig defines access control settings
type AccessControlConfig struct {
	// AllowedPrincipals lists Spiffe IDs or access keys allowed to access
	AllowedPrincipals []string `json:"allowedPrincipals,omitempty"`

	// PublicRead allows anonymous read access
	PublicRead bool `json:"publicRead,omitempty"`
}

// VersioningConfig defines versioning settings
type VersioningConfig struct {
	Enabled bool `json:"enabled"`
}

// BucketStatus defines the observed state of Bucket
type BucketStatus struct {
	// Phase represents the current state of the bucket
	Phase BucketPhase `json:"phase,omitempty"`

	// Conditions represent the latest available observations
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// PhysicalName is the actual provisioned bucket name
	PhysicalName string `json:"physicalName,omitempty"`

	// URL is the endpoint URL for accessing the bucket
	URL string `json:"url,omitempty"`

	// CreatedAt timestamp
	CreatedAt *metav1.Time `json:"createdAt,omitempty"`

	// LastSyncTime is the last time the bucket was synced
	LastSyncTime *metav1.Time `json:"lastSyncTime,omitempty"`
}

// BucketPhase represents the lifecycle phase of a bucket
type BucketPhase string

const (
	BucketPhasePending      BucketPhase = "Pending"
	BucketPhaseProvisioning BucketPhase = "Provisioning"
	BucketPhaseReady        BucketPhase = "Ready"
	BucketPhaseMigrating    BucketPhase = "Migrating"
	BucketPhaseFailed       BucketPhase = "Failed"
)

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:resource:scope=Cluster
//+kubebuilder:printcolumn:name="Logical Name",type=string,JSONPath=`.spec.logicalName`
//+kubebuilder:printcolumn:name="Provider",type=string,JSONPath=`.spec.provider`
//+kubebuilder:printcolumn:name="Region",type=string,JSONPath=`.spec.region`
//+kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
//+kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Bucket is the Schema for the buckets API
type Bucket struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BucketSpec   `json:"spec,omitempty"`
	Status BucketStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// BucketList contains a list of Bucket
type BucketList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Bucket `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Bucket{}, &BucketList{})
}

// DeepCopyInto copies all properties of this object into another object of the same type
func (in *Bucket) DeepCopyInto(out *Bucket) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy creates a deep copy of the object
func (in *Bucket) DeepCopy() *Bucket {
	if in == nil {
		return nil
	}
	out := new(Bucket)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject creates a deep copy as runtime.Object
func (in *Bucket) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies all properties into another object
func (in *BucketList) DeepCopyInto(out *BucketList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		in, out := &in.Items, &out.Items
		*out = make([]Bucket, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}

// DeepCopy creates a deep copy of the object
func (in *BucketList) DeepCopy() *BucketList {
	if in == nil {
		return nil
	}
	out := new(BucketList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject creates a deep copy as runtime.Object
func (in *BucketList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies all properties into another object
func (in *BucketSpec) DeepCopyInto(out *BucketSpec) {
	*out = *in
	if in.Lifecycle != nil {
		in, out := &in.Lifecycle, &out.Lifecycle
		*out = new(LifecycleConfig)
		(*in).DeepCopyInto(*out)
	}
	if in.AccessControl != nil {
		in, out := &in.AccessControl, &out.AccessControl
		*out = new(AccessControlConfig)
		(*in).DeepCopyInto(*out)
	}
	if in.Versioning != nil {
		in, out := &in.Versioning, &out.Versioning
		*out = new(VersioningConfig)
		**out = **in
	}
}

// DeepCopy creates a deep copy of the object
func (in *BucketSpec) DeepCopy() *BucketSpec {
	if in == nil {
		return nil
	}
	out := new(BucketSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies all properties into another object
func (in *BucketStatus) DeepCopyInto(out *BucketStatus) {
	*out = *in
	if in.Conditions != nil {
		in, out := &in.Conditions, &out.Conditions
		*out = make([]metav1.Condition, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
	if in.CreatedAt != nil {
		in, out := &in.CreatedAt, &out.CreatedAt
		*out = (*in).DeepCopy()
	}
	if in.LastSyncTime != nil {
		in, out := &in.LastSyncTime, &out.LastSyncTime
		*out = (*in).DeepCopy()
	}
}

// DeepCopy creates a deep copy of the object
func (in *BucketStatus) DeepCopy() *BucketStatus {
	if in == nil {
		return nil
	}
	out := new(BucketStatus)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies all properties into another object
func (in *LifecycleConfig) DeepCopyInto(out *LifecycleConfig) {
	*out = *in
	if in.Rules != nil {
		in, out := &in.Rules, &out.Rules
		*out = make([]LifecycleRule, len(*in))
		copy(*out, *in)
	}
}

// DeepCopy creates a deep copy of the object
func (in *LifecycleConfig) DeepCopy() *LifecycleConfig {
	if in == nil {
		return nil
	}
	out := new(LifecycleConfig)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies all properties into another object
func (in *AccessControlConfig) DeepCopyInto(out *AccessControlConfig) {
	*out = *in
	if in.AllowedPrincipals != nil {
		in, out := &in.AllowedPrincipals, &out.AllowedPrincipals
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
}

// DeepCopy creates a deep copy of the object
func (in *AccessControlConfig) DeepCopy() *AccessControlConfig {
	if in == nil {
		return nil
	}
	out := new(AccessControlConfig)
	in.DeepCopyInto(out)
	return out
}
