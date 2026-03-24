package migrator

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/tungle/logical_bucket/cloud_provider"
	"gopkg.in/yaml.v3"
)

// Migration modes
const (
	ModeCopy = "copy"
	ModeSync = "sync"
)

// getEnv returns environment variable value or default
func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// loadCloudConfig loads CloudConfig from a YAML file
func loadCloudConfig(filePath string) (*cloud_provider.CloudConfig, error) {
	if filePath == "" {
		return nil, nil
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", filePath, err)
	}

	var config cloud_provider.CloudConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file %s: %w", filePath, err)
	}

	return &config, nil
}

type Config struct {
	Mode string

	// Source bucket config
	SourceProviderConfig cloud_provider.CloudConfig
	SourceBucket         string

	// Destination bucket config
	DestProviderConfig cloud_provider.CloudConfig
	DestBucket         string

	// Migration settings
	Workers      int
	BatchSize    int
	Prefix       string
	DryRun       bool
	ProgressFile string
}

func main() {
	config := parseFlags()

	if err := validateConfig(config); err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}

	log.Printf("Starting bucket migration in %s mode", config.Mode)
	log.Printf("Source: %s/%s", config.SourceProviderConfig.Provider, config.SourceBucket)
	log.Printf("Destination: %s/%s", config.DestProviderConfig.Provider, config.DestBucket)

	ctx := context.Background()

	// Create migrator
	migrator, err := NewMigrator(config)
	if err != nil {
		log.Fatalf("Failed to create migrator: %v", err)
	}

	// Execute migration
	var result *MigrationResult
	switch config.Mode {
	case ModeCopy:
		result, err = migrator.Copy(ctx)
	case ModeSync:
		result, err = migrator.Sync(ctx)
	default:
		log.Fatalf("Unknown mode: %s", config.Mode)
	}

	if err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	// Print results
	printResults(result)
}

func parseFlags() *Config {
	config := &Config{}

	// Config file paths
	var sourceConfigFile, destConfigFile string

	flag.StringVar(&config.Mode, "mode", getEnv("MIGRATION_MODE", ModeCopy), "Migration mode: copy or sync")

	// Config file flags
	flag.StringVar(&sourceConfigFile, "source-config", getEnv("SOURCE_CONFIG", ""), "Path to source provider YAML config file")
	flag.StringVar(&destConfigFile, "dest-config", getEnv("DEST_CONFIG", ""), "Path to destination provider YAML config file")

	// Bucket configuration
	flag.StringVar(&config.SourceBucket, "source-bucket", getEnv("SOURCE_BUCKET", ""), "Source bucket name")
	flag.StringVar(&config.DestBucket, "dest-bucket", getEnv("DEST_BUCKET", ""), "Destination bucket name")

	// Migration settings
	flag.IntVar(&config.Workers, "workers", 10, "Number of parallel workers")
	flag.IntVar(&config.BatchSize, "batch-size", 1000, "Batch size for listing objects")
	flag.StringVar(&config.Prefix, "prefix", getEnv("MIGRATION_PREFIX", ""), "Only migrate objects with this prefix")
	flag.BoolVar(&config.DryRun, "dry-run", false, "Dry run mode (no actual copying)")
	flag.StringVar(&config.ProgressFile, "progress-file", getEnv("PROGRESS_FILE", "/tmp/migration-progress.json"), "File to store progress")

	flag.Parse()

	// Load cloud provider configs from YAML files
	if sourceConfigFile != "" {
		sourceConfig, err := loadCloudConfig(sourceConfigFile)
		if err != nil {
			log.Fatalf("Failed to load source config: %v", err)
		}
		if sourceConfig != nil {
			config.SourceProviderConfig = *sourceConfig
		}
	}

	if destConfigFile != "" {
		destConfig, err := loadCloudConfig(destConfigFile)
		if err != nil {
			log.Fatalf("Failed to load destination config: %v", err)
		}
		if destConfig != nil {
			config.DestProviderConfig = *destConfig
		}
	}

	return config
}

func validateConfig(config *Config) error {
	if config.SourceProviderConfig.Provider == "" {
		return fmt.Errorf("source provider configuration is required (use -source-config flag)")
	}
	if config.SourceBucket == "" {
		return fmt.Errorf("source-bucket is required")
	}
	if config.DestProviderConfig.Provider == "" {
		return fmt.Errorf("destination provider configuration is required (use -dest-config flag)")
	}
	if config.DestBucket == "" {
		return fmt.Errorf("dest-bucket is required")
	}
	return nil
}

func printResults(result *MigrationResult) {
	fmt.Println("\n=== Migration Results ===")
	fmt.Printf("Total Objects: %d\n", result.TotalObjects)
	fmt.Printf("Copied Objects: %d\n", result.CopiedObjects)
	fmt.Printf("Skipped Objects: %d\n", result.SkippedObjects)
	fmt.Printf("Failed Objects: %d\n", result.FailedObjects)
	fmt.Printf("Total Bytes: %s\n", formatBytes(result.TotalBytes))
	fmt.Printf("Copied Bytes: %s\n", formatBytes(result.CopiedBytes))
	fmt.Printf("Duration: %s\n", result.Duration)
	fmt.Printf("Throughput: %s/s\n", formatBytes(int64(float64(result.CopiedBytes)/result.Duration.Seconds())))

	if result.FailedObjects > 0 {
		fmt.Println("\nFailed objects:")
		for _, obj := range result.Failures {
			fmt.Printf("  - %s: %s\n", obj.Key, obj.Error)
		}
	}
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
