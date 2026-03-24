package controllers

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	storagev1alpha1 "github.com/tungle/logical_bucket/bucket-operator/api/v1alpha1"
	"github.com/tungle/logical_bucket/cloud_provider"
	"github.com/tungle/logical_bucket/db"
)

// BucketReconciler reconciles a Bucket object
type BucketReconciler struct {
	client.Client
	Scheme       *runtime.Scheme
	CloudManager *cloud_provider.CloudManager
	DBClient     *db.Client
}

//+kubebuilder:rbac:groups=storage.atoms.co,resources=buckets,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=storage.atoms.co,resources=buckets/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=storage.atoms.co,resources=buckets/finalizers,verbs=update

// Reconcile reconciles the Bucket resource
func (r *BucketReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	// Fetch the Bucket instance
	bucket := &storagev1alpha1.Bucket{}
	if err := r.Get(ctx, req.NamespacedName, bucket); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// Handle different phases
	switch bucket.Status.Phase {
	case "":
		return r.handleNewBucket(ctx, bucket)
	case storagev1alpha1.BucketPhaseProvisioning:
		return r.handleProvisioning(ctx, bucket)
	case storagev1alpha1.BucketPhaseReady:
		return r.handleReady(ctx, bucket)
	case storagev1alpha1.BucketPhaseFailed:
		return r.handleFailed(ctx, bucket)
	default:
		log.Info("Unknown bucket phase", "phase", bucket.Status.Phase)
	}

	return ctrl.Result{}, nil
}

// handleNewBucket handles newly created buckets
func (r *BucketReconciler) handleNewBucket(ctx context.Context, bucket *storagev1alpha1.Bucket) (ctrl.Result, error) {
	log := log.FromContext(ctx)
	log.Info("Handling new bucket", "bucket", bucket.Name)

	// Update status to provisioning
	bucket.Status.Phase = storagev1alpha1.BucketPhaseProvisioning
	now := metav1.Now()
	bucket.Status.CreatedAt = &now

	if err := r.Status().Update(ctx, bucket); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{Requeue: true}, nil
}

// handleProvisioning provisions the actual cloud bucket
func (r *BucketReconciler) handleProvisioning(ctx context.Context, bucket *storagev1alpha1.Bucket) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	// Generate physical name if not provided
	physicalName := bucket.Spec.PhysicalName
	if physicalName == "" {
		physicalName = generatePhysicalName(bucket.Spec.Provider, bucket.Spec.LogicalName)
	}

	// Provision bucket using cloud provider API
	if err := r.provisionBucket(ctx, bucket, physicalName); err != nil {
		log.Error(err, "Failed to provision bucket")
		bucket.Status.Phase = storagev1alpha1.BucketPhaseFailed
		r.Status().Update(ctx, bucket)
		return ctrl.Result{}, err
	}

	// Update status
	bucket.Status.Phase = storagev1alpha1.BucketPhaseReady
	bucket.Status.PhysicalName = physicalName
	bucket.Status.URL = fmt.Sprintf("https://bucket-gateway.svc/%s", bucket.Spec.LogicalName)

	// Update routing table
	if err := r.updateRoutingTable(ctx, bucket); err != nil {
		log.Error(err, "Failed to update routing table")
		return ctrl.Result{}, err
	}

	if err := r.Status().Update(ctx, bucket); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("Bucket provisioned successfully", "physicalName", physicalName)
	return ctrl.Result{}, nil
}

// handleReady handles ready buckets (periodic sync)
func (r *BucketReconciler) handleReady(ctx context.Context, bucket *storagev1alpha1.Bucket) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	// Periodic health check and sync
	if err := r.syncBucketConfig(ctx, bucket); err != nil {
		log.Error(err, "Failed to sync bucket config")
		return ctrl.Result{}, err
	}

	now := metav1.Now()
	bucket.Status.LastSyncTime = &now
	if err := r.Status().Update(ctx, bucket); err != nil {
		return ctrl.Result{}, err
	}

	// Requeue after 5 minutes for next sync
	return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
}

// handleFailed handles failed buckets
func (r *BucketReconciler) handleFailed(ctx context.Context, bucket *storagev1alpha1.Bucket) (ctrl.Result, error) {
	// Could implement retry logic here
	return ctrl.Result{}, nil
}

// provisionBucket creates the actual cloud bucket
func (r *BucketReconciler) provisionBucket(ctx context.Context, bucket *storagev1alpha1.Bucket, physicalName string) error {
	log := log.FromContext(ctx)

	if r.CloudManager == nil {
		return fmt.Errorf("cloud manager not initialized")
	}

	// Map bucket provider to cloud_provider.CloudProvider type
	var provider cloud_provider.CloudProvider
	switch bucket.Spec.Provider {
	case "aws":
		provider = cloud_provider.ProviderAWS
	case "azure":
		provider = cloud_provider.ProviderAzure
	case "gcp":
		provider = cloud_provider.ProviderGCP
	default:
		return fmt.Errorf("unsupported provider: %s", bucket.Spec.Provider)
	}

	// Get the appropriate cloud client
	client, err := r.CloudManager.GetClient(provider)
	if err != nil {
		return fmt.Errorf("failed to get cloud client for provider %s: %w", bucket.Spec.Provider, err)
	}

	// Verify connection
	if !client.IsConnected(ctx) {
		return fmt.Errorf("cloud client for provider %s is not connected", bucket.Spec.Provider)
	}

	// Create the bucket
	log.Info("Creating cloud bucket", "provider", bucket.Spec.Provider, "physicalName", physicalName)
	if err := client.CreateBucket(ctx, physicalName); err != nil {
		return fmt.Errorf("failed to create bucket %s on provider %s: %w", physicalName, bucket.Spec.Provider, err)
	}

	log.Info("Successfully created cloud bucket", "provider", bucket.Spec.Provider, "physicalName", physicalName)
	return nil
}

// updateRoutingTable updates the bucket gateway routing table
func (r *BucketReconciler) updateRoutingTable(ctx context.Context, bucket *storagev1alpha1.Bucket) error {
	log := log.FromContext(ctx)

	// Skip if DB client is not configured
	if r.DBClient == nil {
		log.Info("DB client not configured, skipping routing table update")
		return nil
	}

	// Create route entry
	route := db.Route{
		LogicalName:  bucket.Spec.LogicalName,
		Provider:     bucket.Spec.Provider,
		PhysicalName: bucket.Status.PhysicalName,
		Region:       bucket.Spec.Region,
	}

	// Upsert the route
	if err := r.DBClient.UpsertRoute(ctx, route); err != nil {
		return fmt.Errorf("failed to upsert route in database: %w", err)
	}

	return nil
}

// syncBucketConfig syncs bucket configuration with cloud provider
func (r *BucketReconciler) syncBucketConfig(ctx context.Context, bucket *storagev1alpha1.Bucket) error {
	// TODO: Sync lifecycle policies, access control, etc.
	return nil
}

// generatePhysicalName generates a unique physical bucket name
func generatePhysicalName(provider, logicalName string) string {
	// Format: {provider}-{org}-{logicalName}-{random}
	return fmt.Sprintf("%s-atoms-%s-%d", provider, logicalName, time.Now().Unix())
}

// SetupWithManager sets up the controller with the Manager
func (r *BucketReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&storagev1alpha1.Bucket{}).
		Complete(r)
}

// NewCloudManagerFromEnv creates a CloudManager using environment variables
// This function reads cloud provider credentials from environment variables
// that should be configured via Kubernetes Secrets or ConfigMaps
func NewCloudManagerFromEnv() *cloud_provider.CloudManager {
	var configs []cloud_provider.CloudConfig

	// AWS/MinIO configuration
	if os.Getenv("AWS_ACCESS_KEY_ID") != "" {
		configs = append(configs, cloud_provider.CloudConfig{
			Provider:           cloud_provider.ProviderAWS,
			AWSAccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
			AWSSecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
			AWSRegion:          getEnvOrDefault("AWS_REGION", "us-east-1"),
			AWSEndpoint:        os.Getenv("AWS_ENDPOINT"),
		})
	}

	// Azure configuration
	if os.Getenv("AZURE_ACCOUNT_NAME") != "" {
		configs = append(configs, cloud_provider.CloudConfig{
			Provider:         cloud_provider.ProviderAzure,
			AzureAccountName: os.Getenv("AZURE_ACCOUNT_NAME"),
			AzureAccountKey:  os.Getenv("AZURE_ACCOUNT_KEY"),
			AzureEndpoint:    os.Getenv("AZURE_ENDPOINT"),
		})
	}

	// GCP configuration
	if os.Getenv("GCP_PROJECT_ID") != "" {
		configs = append(configs, cloud_provider.CloudConfig{
			Provider:           cloud_provider.ProviderGCP,
			GCPProjectID:       os.Getenv("GCP_PROJECT_ID"),
			GCPCredentialsFile: os.Getenv("GCP_CREDENTIALS_FILE"),
		})
	}

	return cloud_provider.NewCloudManager(configs)
}

// getEnvOrDefault gets an environment variable or returns a default value
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// NewDBClientFromEnv creates a DB client using environment variables
func NewDBClientFromEnv() (*db.Client, error) {
	host := getEnvOrDefault("POSTGRES_HOST", "localhost")
	portStr := getEnvOrDefault("POSTGRES_PORT", "5432")
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("invalid POSTGRES_PORT: %w", err)
	}

	cfg := db.Config{
		Host:     host,
		Port:     port,
		User:     getEnvOrDefault("POSTGRES_USER", "routing"),
		Password: getEnvOrDefault("POSTGRES_PASSWORD", "password"),
		Database: getEnvOrDefault("POSTGRES_DB", "routing"),
		SSLMode:  getEnvOrDefault("POSTGRES_SSLMODE", "disable"),
	}

	client, err := db.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create DB client: %w", err)
	}

	// Initialize schema
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := client.InitSchema(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("failed to initialize database schema: %w", err)
	}

	return client, nil
}
