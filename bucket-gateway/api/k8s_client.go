package api

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	storagev1alpha1 "github.com/tungle/logical_bucket/bucket-operator/api/v1alpha1"
)

// K8sClient wraps the Kubernetes client for Migration CRD operations
type K8sClient struct {
	client client.Client
	scheme *runtime.Scheme
}

// NewK8sClient creates a new Kubernetes client for Migration operations
func NewK8sClient() (*K8sClient, error) {
	// Create scheme and register types
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(storagev1alpha1.AddToScheme(scheme))

	// Get Kubernetes config (in-cluster or from kubeconfig). GetConfig is used
	// rather than GetConfigOrDie so that running outside a cluster surfaces an
	// error to the caller instead of terminating the process.
	config, err := ctrl.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load Kubernetes config: %w", err)
	}

	// Create client
	k8sClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("failed to create Kubernetes client: %w", err)
	}

	return &K8sClient{
		client: k8sClient,
		scheme: scheme,
	}, nil
}

// CreateMigration creates a new Migration resource
func (k *K8sClient) CreateMigration(ctx context.Context, migration *storagev1alpha1.Migration) error {
	if err := k.client.Create(ctx, migration); err != nil {
		return fmt.Errorf("failed to create migration: %w", err)
	}
	return nil
}

// GetMigration retrieves a Migration resource by name
func (k *K8sClient) GetMigration(ctx context.Context, name string) (*storagev1alpha1.Migration, error) {
	migration := &storagev1alpha1.Migration{}
	key := types.NamespacedName{
		Name: name,
		// Migrations are cluster-scoped, so no namespace
	}

	if err := k.client.Get(ctx, key, migration); err != nil {
		return nil, fmt.Errorf("failed to get migration: %w", err)
	}
	return migration, nil
}

// ListMigrations retrieves all Migration resources
func (k *K8sClient) ListMigrations(ctx context.Context) (*storagev1alpha1.MigrationList, error) {
	migrationList := &storagev1alpha1.MigrationList{}

	if err := k.client.List(ctx, migrationList); err != nil {
		return nil, fmt.Errorf("failed to list migrations: %w", err)
	}
	return migrationList, nil
}

// DeleteMigration deletes a Migration resource by name
func (k *K8sClient) DeleteMigration(ctx context.Context, name string) error {
	migration := &storagev1alpha1.Migration{}
	migration.Name = name

	if err := k.client.Delete(ctx, migration); err != nil {
		return fmt.Errorf("failed to delete migration: %w", err)
	}
	return nil
}

// UpdateMigration updates an existing Migration resource
func (k *K8sClient) UpdateMigration(ctx context.Context, migration *storagev1alpha1.Migration) error {
	if err := k.client.Update(ctx, migration); err != nil {
		return fmt.Errorf("failed to update migration: %w", err)
	}
	return nil
}
