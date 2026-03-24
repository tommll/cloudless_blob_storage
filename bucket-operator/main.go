package main

import (
	"flag"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	storagev1alpha1 "github.com/tungle/logical_bucket/bucket-operator/api/v1alpha1"
	"github.com/tungle/logical_bucket/bucket-operator/controllers"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(storagev1alpha1.AddToScheme(scheme))
}

func main() {
	envPath := filepath.Join(".", ".env")
	if err := godotenv.Load(envPath); err != nil {
		setupLog.Info("No .env file at current path")
	}
	var metricsAddr string
	var enableLeaderElection bool
	var enableMigration bool
	var enableBucketOperations bool
	var probeAddr string

	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableMigration, "enable-migration", true, "Enable migration.")
	flag.BoolVar(&enableBucketOperations, "enable-bucket-operations", true, "Enable buckets operations.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager.")

	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "bucket-operator.storage.atoms.co",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	// Initialize CloudManager for managing cloud provider connections
	cloudManager := controllers.NewCloudManagerFromEnv()
	setupLog.Info("CloudManager initialized")

	// Initialize DB client for routing table
	dbClient, err := controllers.NewDBClientFromEnv()
	if err != nil {
		setupLog.Error(err, "unable to initialize database client")
		os.Exit(1)
	}
	setupLog.Info("DB client initialized")

	// Setup Bucket reconciler
	if enableBucketOperations {
		if err = (&controllers.BucketReconciler{
			Client:       mgr.GetClient(),
			Scheme:       mgr.GetScheme(),
			CloudManager: cloudManager,
			DBClient:     dbClient,
		}).SetupWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "Bucket")
			os.Exit(1)
		}
	}

	// Setup Migration reconciler
	if enableMigration {
		if err = (&controllers.MigrationReconciler{
			Client:   mgr.GetClient(),
			Scheme:   mgr.GetScheme(),
			DBClient: dbClient,
		}).SetupWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "Migration")
			os.Exit(1)
		}
	}

	// Health checks
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
