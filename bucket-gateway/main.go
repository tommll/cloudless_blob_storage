package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/tungle/logical_bucket/bucket-gateway/api"
	"github.com/tungle/logical_bucket/cloud_provider"
)

const (
	defaultPort     = "8083"
	shutdownTimeout = 30 * time.Second
)

func main() {
	// Initialize configuration
	config, err := loadConfig()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize dependencies
	routingTable := NewRoutingTable(config.RoutingStore)
	authService := NewAuthService(config.AuthConfig)
	cloudManager := NewCloudManager(config.CloudConfigs)
	observability := NewObservabilityService(config.MetricsConfig)

	// Initialize K8s client for migrations API
	k8sClient, err := api.NewK8sClient()
	if err != nil {
		log.Printf("Warning: Failed to initialize K8s client: %v (migration API will not be available)", err)
		k8sClient = nil // Continue without migrations API
	}

	// Create gateway handler
	gateway := NewGatewayHandler(
		routingTable,
		authService,
		cloudManager,
		observability,
	)

	// Create migrations handler
	var migrationsHandler *api.MigrationsHandler
	if k8sClient != nil {
		migrationsHandler = api.NewMigrationsHandler(k8sClient)
		log.Println("Migrations API initialized")
	}

	// Setup HTTP router
	router := setupRouter(gateway, migrationsHandler)

	// Create server
	port := getEnvOrDefault("PORT", defaultPort)
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("Bucket Gateway starting on port %s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Graceful shutdown
	gracefulShutdown(srv)
}

func setupRouter(gateway *GatewayHandler, migrationsHandler *api.MigrationsHandler) *mux.Router {
	router := mux.NewRouter()

	// Migration Management API (if K8s client is available)
	if migrationsHandler != nil {
		apiRouter := router.PathPrefix("/api/v1").Subrouter()
		apiRouter.HandleFunc("/migrations", migrationsHandler.ListMigrations).Methods("GET")
		apiRouter.HandleFunc("/migrations", migrationsHandler.CreateMigration).Methods("POST")
		apiRouter.HandleFunc("/migrations/{name}", migrationsHandler.GetMigration).Methods("GET")
		apiRouter.HandleFunc("/migrations/{name}", migrationsHandler.DeleteMigration).Methods("DELETE")
		apiRouter.HandleFunc("/migrations/{name}", migrationsHandler.PatchMigration).Methods("PATCH")

		// CORS middleware for API routes (for development)
		apiRouter.Use(corsMiddleware)

		log.Println("Migration API routes registered at /api/v1/migrations")
	}

	// Serve UI static files (production build)
	router.PathPrefix("/ui").Handler(http.StripPrefix("/ui", http.FileServer(http.Dir("./ui/dist"))))

	// S3 API endpoints
	s3Router := router.PathPrefix("").Subrouter()
	s3Router.HandleFunc("/{bucket}", gateway.ListObjects).Methods("GET")
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.GetObject).Methods("GET")
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.PutObject).Methods("PUT")
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.DeleteObject).Methods("DELETE")
	s3Router.HandleFunc("/{bucket}", gateway.HeadBucket).Methods("HEAD")
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.HeadObject).Methods("HEAD")

	// Multipart upload endpoints
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.InitiateMultipartUpload).
		Methods("POST").
		Queries("uploads", "")
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.UploadPart).
		Methods("PUT").
		Queries("partNumber", "{partNumber}", "uploadId", "{uploadId}")
	s3Router.HandleFunc("/{bucket}/{key:.*}", gateway.CompleteMultipartUpload).
		Methods("POST").
		Queries("uploadId", "{uploadId}")

	// Health check
	router.HandleFunc("/health", gateway.HealthCheck).Methods("GET")

	// Middleware for S3 routes
	s3Router.Use(loggingMiddleware)
	s3Router.Use(metricsMiddleware)
	s3Router.Use(authenticationMiddleware)

	return router
}

// corsMiddleware adds CORS headers for development
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func gracefulShutdown(srv *http.Server) {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Placeholder types - to be implemented
type Config struct {
	RoutingStore  RoutingStoreConfig
	AuthConfig    AuthConfig
	CloudConfigs  []cloud_provider.CloudConfig
	MetricsConfig MetricsConfig
}

type RoutingStoreConfig struct{}
type AuthConfig struct{}
type MetricsConfig struct{}

func loadConfig() (*Config, error) {
	// TODO: support a config file; environment variables are enough for local
	// development and for the container image, which is configured the same way.
	config := &Config{}

	// AWS / S3-compatible (MinIO) provider is enabled by an access key pair.
	if id := os.Getenv("AWS_ACCESS_KEY_ID"); id != "" {
		config.CloudConfigs = append(config.CloudConfigs, cloud_provider.CloudConfig{
			Provider:           cloud_provider.ProviderAWS,
			AWSEndpoint:        os.Getenv("AWS_ENDPOINT"),
			AWSRegion:          getEnvOrDefault("AWS_REGION", "us-east-1"),
			AWSAccessKeyID:     id,
			AWSSecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		})
	}

	// Azure provider is enabled by a storage account name.
	if account := os.Getenv("AZURE_STORAGE_ACCOUNT"); account != "" {
		config.CloudConfigs = append(config.CloudConfigs, cloud_provider.CloudConfig{
			Provider:         cloud_provider.ProviderAzure,
			AzureAccountName: account,
			AzureAccountKey:  os.Getenv("AZURE_STORAGE_KEY"),
			AzureEndpoint:    os.Getenv("AZURE_BLOB_ENDPOINT"),
		})
	}

	// GCP provider is enabled by a project ID.
	if project := os.Getenv("GCP_PROJECT_ID"); project != "" {
		config.CloudConfigs = append(config.CloudConfigs, cloud_provider.CloudConfig{
			Provider:           cloud_provider.ProviderGCP,
			GCPProjectID:       project,
			GCPCredentialsFile: os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"),
		})
	}

	if len(config.CloudConfigs) == 0 {
		log.Println("Warning: no cloud providers configured; every object request will fail")
	}

	return config, nil
}
