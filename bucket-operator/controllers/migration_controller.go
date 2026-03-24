package controllers

import (
	"context"
	"fmt"
	"os"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	migrator "github.com/tungle/logical_bucket/bucket-migrator"
	storagev1alpha1 "github.com/tungle/logical_bucket/bucket-operator/api/v1alpha1"
	"github.com/tungle/logical_bucket/cloud_provider"
	"github.com/tungle/logical_bucket/db"
)

// MigrationReconciler reconciles a Migration object
type MigrationReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	DBClient *db.Client
}

//+kubebuilder:rbac:groups=storage.atoms.co,resources=migrations,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=storage.atoms.co,resources=migrations/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=storage.atoms.co,resources=migrations/finalizers,verbs=update
//+kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=batch,resources=jobs/status,verbs=get
//+kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete

// Reconcile reconciles the Migration resource
func (r *MigrationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	// Fetch the Migration instance
	migration := &storagev1alpha1.Migration{}
	if err := r.Get(ctx, req.NamespacedName, migration); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// Check if paused
	if migration.Spec.Paused {
		log.Info("Migration is paused", "migration", migration.Name)
		return ctrl.Result{}, nil
	}

	// Handle different phases
	switch migration.Status.Phase {
	case "":
		return r.handleNewMigration(ctx, migration)
	case storagev1alpha1.MigrationPhaseCopying:
		return r.handleCopying(ctx, migration)
	case storagev1alpha1.MigrationPhaseSyncing:
		return r.handleSyncing(ctx, migration)
	case storagev1alpha1.MigrationPhaseCutover:
		return r.handleCutover(ctx, migration)
	case storagev1alpha1.MigrationPhaseCompleted:
		return r.handleCompleted(ctx, migration)
	case storagev1alpha1.MigrationPhaseFailed:
		return r.handleFailed(ctx, migration)
	default:
		log.Info("Unknown migration phase", "phase", migration.Status.Phase)
	}

	return ctrl.Result{}, nil
}

// handleNewMigration initializes a new migration
func (r *MigrationReconciler) handleNewMigration(ctx context.Context, migration *storagev1alpha1.Migration) (ctrl.Result, error) {
	log := log.FromContext(ctx)
	log.Info("Starting new migration", "migration", migration.Name)

	// Update status to copying
	migration.Status.Phase = storagev1alpha1.MigrationPhaseCopying
	now := metav1.Now()
	migration.Status.StartTime = &now

	// Initialize progress
	migration.Status.Progress = storagev1alpha1.MigrationProgress{
		TotalObjects:    0,
		CopiedObjects:   0,
		PercentComplete: 0,
	}

	if err := r.Status().Update(ctx, migration); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{Requeue: true}, nil
}

// handleCopying executes the copy phase
func (r *MigrationReconciler) handleCopying(ctx context.Context, migration *storagev1alpha1.Migration) (ctrl.Result, error) {
	log := log.FromContext(ctx)
	log.Info("Copying phase", "migration", migration.Name)

	// Trigger bucket-migrator job for initial copy
	if err := r.triggerCopyJob(ctx, migration); err != nil {
		log.Error(err, "Failed to trigger copy job")
		migration.Status.Phase = storagev1alpha1.MigrationPhaseFailed
		r.Status().Update(ctx, migration)
		return ctrl.Result{}, err
	}

	// Check copy progress
	progress, err := r.getCopyProgress(ctx, migration)
	if err != nil {
		return ctrl.Result{}, err
	}

	migration.Status.Progress = *progress

	// If copy is complete, move to syncing
	if progress.PercentComplete >= 100.0 {
		log.Info("Copy phase complete, moving to sync")
		migration.Status.Phase = storagev1alpha1.MigrationPhaseSyncing
		if err := r.Status().Update(ctx, migration); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	if err := r.Status().Update(ctx, migration); err != nil {
		return ctrl.Result{}, err
	}

	// Requeue to check progress
	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

// handleSyncing executes the sync phase
func (r *MigrationReconciler) handleSyncing(ctx context.Context, migration *storagev1alpha1.Migration) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	// Set source bucket to read-only
	if err := r.setReadOnly(ctx, migration.Spec.BucketRef.Name, true); err != nil {
		log.Error(err, "Failed to set bucket read-only")
		return ctrl.Result{}, err
	}

	// Trigger sync job
	if err := r.triggerSyncJob(ctx, migration); err != nil {
		log.Error(err, "Failed to trigger sync job")
		migration.Status.Phase = storagev1alpha1.MigrationPhaseFailed
		r.Status().Update(ctx, migration)
		return ctrl.Result{}, err
	}

	// Check if sync is complete
	syncComplete, err := r.isSyncComplete(ctx, migration)
	if err != nil {
		return ctrl.Result{}, err
	}

	if syncComplete {
		log.Info("Sync complete, ready for cutover")
		migration.Status.Phase = storagev1alpha1.MigrationPhaseCutover
		if err := r.Status().Update(ctx, migration); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

// handleCutover performs the final cutover
func (r *MigrationReconciler) handleCutover(ctx context.Context, migration *storagev1alpha1.Migration) (ctrl.Result, error) {
	log := log.FromContext(ctx)
	log.Info("Cutover phase", "migration", migration.Name)

	// Update routing table to point to new bucket
	if err := r.updateRouting(ctx, migration); err != nil {
		log.Error(err, "Failed to update routing")
		migration.Status.Phase = storagev1alpha1.MigrationPhaseFailed
		r.Status().Update(ctx, migration)
		return ctrl.Result{}, err
	}

	// Re-enable writes on the logical bucket
	if err := r.setReadOnly(ctx, migration.Spec.BucketRef.Name, false); err != nil {
		log.Error(err, "Failed to enable writes")
		return ctrl.Result{}, err
	}

	// Mark migration as completed
	migration.Status.Phase = storagev1alpha1.MigrationPhaseCompleted
	now := metav1.Now()
	migration.Status.CompletionTime = &now

	if err := r.Status().Update(ctx, migration); err != nil {
		return ctrl.Result{}, err
	}

	log.Info("Migration completed successfully", "migration", migration.Name)
	return ctrl.Result{}, nil
}

// handleCompleted handles completed migrations
func (r *MigrationReconciler) handleCompleted(ctx context.Context, migration *storagev1alpha1.Migration) (ctrl.Result, error) {
	// Optionally delete source bucket if configured
	if migration.Spec.Strategy.DeleteSourceAfter {
		// Delete source bucket
	}
	return ctrl.Result{}, nil
}

// handleFailed handles failed migrations
func (r *MigrationReconciler) handleFailed(ctx context.Context, migration *storagev1alpha1.Migration) (ctrl.Result, error) {
	// Could implement retry or rollback logic
	return ctrl.Result{}, nil
}

// Helper functions

func (r *MigrationReconciler) triggerCopyJob(ctx context.Context, migration *storagev1alpha1.Migration) error {
	log := log.FromContext(ctx)

	// Check if migration is already running or completed
	if migration.Annotations == nil {
		migration.Annotations = make(map[string]string)
	}

	if migration.Annotations["migration.storage.atoms.co/copy-started"] == "true" {
		log.Info("Copy job already triggered", "migration", migration.Name)
		return nil
	}

	// Build migrator config from migration spec
	config, err := r.buildMigratorConfig(migration)
	if err != nil {
		return fmt.Errorf("failed to build migrator config: %w", err)
	}

	// Create migrator instance
	migratorInstance, err := migrator.NewMigrator(config)
	if err != nil {
		return fmt.Errorf("failed to create migrator: %w", err)
	}

	// Mark migration as started
	migration.Annotations["migration.storage.atoms.co/copy-started"] = "true"
	if err := r.Update(ctx, migration); err != nil {
		return fmt.Errorf("failed to update migration annotations: %w", err)
	}

	// Run copy in goroutine (non-blocking)
	go func() {
		// Create new context for the migration (not tied to reconcile context)
		migrationCtx := context.Background()

		log.Info("Starting copy operation", "migration", migration.Name)
		result, err := migratorInstance.Copy(migrationCtx)

		// Store result in migration status
		if err != nil {
			log.Error(err, "Copy operation failed", "migration", migration.Name)
			// Mark as failed - will be picked up in next reconcile
			migration.Annotations["migration.storage.atoms.co/copy-status"] = "failed"
			migration.Annotations["migration.storage.atoms.co/copy-error"] = err.Error()
		} else {
			log.Info("Copy operation completed",
				"migration", migration.Name,
				"totalObjects", result.TotalObjects,
				"copiedObjects", result.CopiedObjects,
				"failedObjects", result.FailedObjects)

			migration.Annotations["migration.storage.atoms.co/copy-status"] = "completed"
			migration.Annotations["migration.storage.atoms.co/total-objects"] = fmt.Sprintf("%d", result.TotalObjects)
			migration.Annotations["migration.storage.atoms.co/copied-objects"] = fmt.Sprintf("%d", result.CopiedObjects)
			migration.Annotations["migration.storage.atoms.co/failed-objects"] = fmt.Sprintf("%d", result.FailedObjects)
		}

		// Update migration resource (will trigger reconcile)
		if err := r.Update(migrationCtx, migration); err != nil {
			log.Error(err, "Failed to update migration after copy", "migration", migration.Name)
		}
	}()

	log.Info("Copy job triggered successfully", "migration", migration.Name)
	return nil
}

// buildMigratorConfig creates a migrator config from migration spec
func (r *MigrationReconciler) buildMigratorConfig(migration *storagev1alpha1.Migration) (*migrator.Config, error) {
	// Build source provider config
	sourceConfig, err := r.buildCloudConfig(migration.Spec.Source)
	if err != nil {
		return nil, fmt.Errorf("failed to build source config: %w", err)
	}

	// Build destination provider config
	destConfig, err := r.buildCloudConfig(migration.Spec.Destination)
	if err != nil {
		return nil, fmt.Errorf("failed to build destination config: %w", err)
	}

	// Default worker count
	workers := migration.Spec.Strategy.CopyWorkers
	if workers == 0 {
		workers = 10
	}

	return &migrator.Config{
		SourceProviderConfig: *sourceConfig,
		SourceBucket:         migration.Spec.Source.PhysicalName,
		DestProviderConfig:   *destConfig,
		DestBucket:           migration.Spec.Destination.PhysicalName,
		Workers:              int(workers),
		BatchSize:            1000,
		Prefix:               "",
		DryRun:               false,
		ProgressFile:         fmt.Sprintf("/tmp/%s-progress.json", migration.Name),
	}, nil
}

// buildCloudConfig creates a cloud provider config from bucket location
func (r *MigrationReconciler) buildCloudConfig(location storagev1alpha1.BucketLocation) (*cloud_provider.CloudConfig, error) {
	// Map provider string to CloudProvider type
	var provider cloud_provider.CloudProvider
	switch location.Provider {
	case "aws":
		provider = cloud_provider.ProviderAWS
	case "azure":
		provider = cloud_provider.ProviderAzure
	case "gcp":
		provider = cloud_provider.ProviderGCP
	default:
		return nil, fmt.Errorf("unsupported provider: %s", location.Provider)
	}

	// Build config - in production, credentials would come from secrets
	config := &cloud_provider.CloudConfig{
		Provider: provider,
	}

	// Add provider-specific configuration
	switch provider {
	case cloud_provider.ProviderAWS:
		config.AWSRegion = location.Region
		config.AWSAccessKeyID = os.Getenv("AWS_ACCESS_KEY_ID")
		config.AWSSecretAccessKey = os.Getenv("AWS_SECRET_ACCESS_KEY")
		config.AWSEndpoint = os.Getenv("AWS_ENDPOINT")
	case cloud_provider.ProviderAzure:
		config.AzureAccountName = os.Getenv("AZURE_ACCOUNT_NAME")
		config.AzureAccountKey = os.Getenv("AZURE_ACCOUNT_KEY")
		config.AzureEndpoint = os.Getenv("AZURE_ENDPOINT")
	case cloud_provider.ProviderGCP:
		config.GCPProjectID = os.Getenv("GCP_PROJECT_ID")
		config.GCPCredentialsFile = os.Getenv("GCP_CREDENTIALS_FILE")
	}

	return config, nil
}

func (r *MigrationReconciler) triggerSyncJob(ctx context.Context, migration *storagev1alpha1.Migration) error {
	log := log.FromContext(ctx)

	// Check if sync is already running or completed
	if migration.Annotations == nil {
		migration.Annotations = make(map[string]string)
	}

	if migration.Annotations["migration.storage.atoms.co/sync-started"] == "true" {
		log.Info("Sync job already triggered", "migration", migration.Name)
		return nil
	}

	// Build migrator config from migration spec
	config, err := r.buildMigratorConfig(migration)
	if err != nil {
		return fmt.Errorf("failed to build migrator config: %w", err)
	}

	// Create migrator instance
	migratorInstance, err := migrator.NewMigrator(config)
	if err != nil {
		return fmt.Errorf("failed to create migrator: %w", err)
	}

	// Mark sync as started
	migration.Annotations["migration.storage.atoms.co/sync-started"] = "true"
	if err := r.Update(ctx, migration); err != nil {
		return fmt.Errorf("failed to update migration annotations: %w", err)
	}

	// Run sync in goroutine (non-blocking)
	go func() {
		// Create new context for the migration (not tied to reconcile context)
		syncCtx := context.Background()

		log.Info("Starting sync operation", "migration", migration.Name)
		result, err := migratorInstance.Sync(syncCtx)

		// Store result in migration status
		if err != nil {
			log.Error(err, "Sync operation failed", "migration", migration.Name)
			// Mark as failed - will be picked up in next reconcile
			migration.Annotations["migration.storage.atoms.co/sync-status"] = "failed"
			migration.Annotations["migration.storage.atoms.co/sync-error"] = err.Error()
		} else {
			log.Info("Sync operation completed",
				"migration", migration.Name,
				"totalObjects", result.TotalObjects,
				"copiedObjects", result.CopiedObjects,
				"skippedObjects", result.SkippedObjects,
				"failedObjects", result.FailedObjects)

			migration.Annotations["migration.storage.atoms.co/sync-status"] = "completed"
			migration.Annotations["migration.storage.atoms.co/sync-total-objects"] = fmt.Sprintf("%d", result.TotalObjects)
			migration.Annotations["migration.storage.atoms.co/sync-copied-objects"] = fmt.Sprintf("%d", result.CopiedObjects)
			migration.Annotations["migration.storage.atoms.co/sync-skipped-objects"] = fmt.Sprintf("%d", result.SkippedObjects)
			migration.Annotations["migration.storage.atoms.co/sync-failed-objects"] = fmt.Sprintf("%d", result.FailedObjects)
		}

		// Update migration resource (will trigger reconcile)
		if err := r.Update(syncCtx, migration); err != nil {
			log.Error(err, "Failed to update migration after sync", "migration", migration.Name)
		}
	}()

	log.Info("Sync job triggered successfully", "migration", migration.Name)
	return nil
}

func (r *MigrationReconciler) getCopyProgress(ctx context.Context, migration *storagev1alpha1.Migration) (*storagev1alpha1.MigrationProgress, error) {
	// Check annotations for copy status
	if migration.Annotations == nil {
		return &storagev1alpha1.MigrationProgress{
			TotalObjects:    0,
			CopiedObjects:   0,
			PercentComplete: 0,
		}, nil
	}

	status := migration.Annotations["migration.storage.atoms.co/copy-status"]

	// Parse progress from annotations
	var totalObjects, copiedObjects int64
	fmt.Sscanf(migration.Annotations["migration.storage.atoms.co/total-objects"], "%d", &totalObjects)
	fmt.Sscanf(migration.Annotations["migration.storage.atoms.co/copied-objects"], "%d", &copiedObjects)

	percentComplete := float64(0)
	if totalObjects > 0 {
		percentComplete = float64(copiedObjects) / float64(totalObjects) * 100
	}

	// If copy is completed, set 100%
	if status == "completed" {
		percentComplete = 100.0
	}

	return &storagev1alpha1.MigrationProgress{
		TotalObjects:    totalObjects,
		CopiedObjects:   copiedObjects,
		PercentComplete: percentComplete,
	}, nil
}

func (r *MigrationReconciler) isSyncComplete(ctx context.Context, migration *storagev1alpha1.Migration) (bool, error) {
	// Check annotations for sync status
	if migration.Annotations == nil {
		return false, nil
	}

	syncStatus := migration.Annotations["migration.storage.atoms.co/sync-status"]

	// If sync failed, return error
	if syncStatus == "failed" {
		syncError := migration.Annotations["migration.storage.atoms.co/sync-error"]
		return false, fmt.Errorf("sync operation failed: %s", syncError)
	}

	// Sync is complete when status is "completed"
	return syncStatus == "completed", nil
}

func (r *MigrationReconciler) setReadOnly(ctx context.Context, bucketName string, readOnly bool) error {
	log := log.FromContext(ctx)

	// Skip if DB client is not configured
	if r.DBClient == nil {
		log.Info("DB client not configured, skipping read-only update")
		return nil
	}

	// Update the read-only status in the routing table
	if err := r.DBClient.UpdateRouteReadOnly(ctx, bucketName, readOnly); err != nil {
		return fmt.Errorf("failed to update read-only status for bucket %s: %w", bucketName, err)
	}

	log.Info("Updated bucket read-only status",
		"bucket", bucketName,
		"readOnly", readOnly)

	return nil
}

func (r *MigrationReconciler) updateRouting(ctx context.Context, migration *storagev1alpha1.Migration) error {
	log := log.FromContext(ctx)

	// Update routing table to point to destination bucket
	route := db.Route{
		LogicalName:  migration.Spec.BucketRef.Name,
		Provider:     migration.Spec.Destination.Provider,
		PhysicalName: migration.Spec.Destination.PhysicalName,
		Region:       migration.Spec.Destination.Region,
		ReadOnly:     false, // Enable writes on the new destination
	}

	if err := r.DBClient.UpsertRoute(ctx, route); err != nil {
		return fmt.Errorf("failed to update routing for bucket %s: %w", migration.Spec.BucketRef.Name, err)
	}

	log.Info("Updated routing table",
		"logicalBucket", migration.Spec.BucketRef.Name,
		"newProvider", route.Provider,
		"newPhysicalBucket", route.PhysicalName,
		"newRegion", route.Region)

	return nil
}

// buildCopyJob creates a Kubernetes Job spec for running bucket-migrator in copy mode
func (r *MigrationReconciler) buildCopyJob(migration *storagev1alpha1.Migration, jobName, sourceConfigName, destConfigName string) *batchv1.Job {
	// Default worker count
	workers := migration.Spec.Strategy.CopyWorkers
	if workers == 0 {
		workers = 10
	}

	// Job parallelism and completions
	parallelism := int32(1)
	completions := int32(1)
	backoffLimit := int32(3)

	// Volume mounts for config files
	configVolumeName := "config"

	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: getOperatorNamespace(),
			Labels: map[string]string{
				"app":                              "bucket-migrator",
				"migration":                        migration.Name,
				"migration.storage.atoms.co/phase": "copy",
			},
		},
		Spec: batchv1.JobSpec{
			Parallelism:  &parallelism,
			Completions:  &completions,
			BackoffLimit: &backoffLimit,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app":       "bucket-migrator",
						"migration": migration.Name,
					},
				},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyOnFailure,
					Containers: []corev1.Container{
						{
							Name:  "migrator",
							Image: getBucketMigratorImage(),
							Args: []string{
								"-mode=copy",
								fmt.Sprintf("-source-config=/config/%s.yaml", sourceConfigName),
								fmt.Sprintf("-dest-config=/config/%s.yaml", destConfigName),
								fmt.Sprintf("-source-bucket=%s", migration.Spec.Source.PhysicalName),
								fmt.Sprintf("-dest-bucket=%s", migration.Spec.Destination.PhysicalName),
								fmt.Sprintf("-workers=%d", workers),
								"-progress-file=/tmp/migration-progress.json",
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      configVolumeName,
									MountPath: "/config",
									ReadOnly:  true,
								},
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    *resourceQuantity("100m"),
									corev1.ResourceMemory: *resourceQuantity("256Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    *resourceQuantity("1"),
									corev1.ResourceMemory: *resourceQuantity("1Gi"),
								},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: configVolumeName,
							VolumeSource: corev1.VolumeSource{
								Projected: &corev1.ProjectedVolumeSource{
									Sources: []corev1.VolumeProjection{
										{
											ConfigMap: &corev1.ConfigMapProjection{
												LocalObjectReference: corev1.LocalObjectReference{
													Name: sourceConfigName,
												},
												Items: []corev1.KeyToPath{
													{
														Key:  "config.yaml",
														Path: fmt.Sprintf("%s.yaml", sourceConfigName),
													},
												},
											},
										},
										{
											ConfigMap: &corev1.ConfigMapProjection{
												LocalObjectReference: corev1.LocalObjectReference{
													Name: destConfigName,
												},
												Items: []corev1.KeyToPath{
													{
														Key:  "config.yaml",
														Path: fmt.Sprintf("%s.yaml", destConfigName),
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	return job
}

// createProviderConfigMap creates a ConfigMap with cloud provider configuration
func (r *MigrationReconciler) createProviderConfigMap(ctx context.Context, migration *storagev1alpha1.Migration, configName string, location storagev1alpha1.BucketLocation) error {
	// Build YAML configuration for the cloud provider
	configYAML := fmt.Sprintf(`provider: %s
region: %s
`, location.Provider, location.Region)

	// Add provider-specific configuration
	// In production, these would come from Secrets
	switch location.Provider {
	case "aws", "minio":
		configYAML += fmt.Sprintf(`awsRegion: %s
`, location.Region)
		// AWS credentials would be provided via IAM roles or secrets
	case "azure":
		configYAML += `azureAccountName: ""
azureAccountKey: ""
`
		// Azure credentials would be provided via secrets or managed identity
	case "gcp":
		configYAML += fmt.Sprintf(`gcpProjectID: ""
gcpRegion: %s
`, location.Region)
		// GCP credentials would be provided via workload identity or secrets
	}

	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      configName,
			Namespace: getOperatorNamespace(),
			Labels: map[string]string{
				"app":       "bucket-migrator",
				"migration": migration.Name,
			},
		},
		Data: map[string]string{
			"config.yaml": configYAML,
		},
	}

	// Set Migration as the owner
	if err := ctrl.SetControllerReference(migration, configMap, r.Scheme); err != nil {
		return err
	}

	// Check if ConfigMap already exists
	existing := &corev1.ConfigMap{}
	err := r.Get(ctx, client.ObjectKey{
		Name:      configName,
		Namespace: getOperatorNamespace(),
	}, existing)

	if err == nil {
		// Update existing ConfigMap
		existing.Data = configMap.Data
		return r.Update(ctx, existing)
	} else if errors.IsNotFound(err) {
		// Create new ConfigMap
		return r.Create(ctx, configMap)
	}

	return err
}

// getOperatorNamespace returns the namespace where the operator is running
func getOperatorNamespace() string {
	// In production, read from environment variable or downward API
	// For now, use a default
	namespace := "bucket-operator-system"
	if ns := os.Getenv("OPERATOR_NAMESPACE"); ns != "" {
		namespace = ns
	}
	return namespace
}

// getBucketMigratorImage returns the container image for bucket-migrator
func getBucketMigratorImage() string {
	// In production, this would be configurable
	image := "bucket-migrator:latest"
	if img := os.Getenv("BUCKET_MIGRATOR_IMAGE"); img != "" {
		image = img
	}
	return image
}

// resourceQuantity is a helper to create resource quantities
func resourceQuantity(quantity string) *resource.Quantity {
	q := resource.MustParse(quantity)
	return &q
}

// SetupWithManager sets up the controller with the Manager
func (r *MigrationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&storagev1alpha1.Migration{}).
		Complete(r)
}
