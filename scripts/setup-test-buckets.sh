#!/bin/bash

# Setup script for creating test buckets/containers in MinIO and Azurite
# This script should be run after starting docker-compose

set -e

# Disable proxy for localhost connections
export NO_PROXY="localhost,127.0.0.1"
export no_proxy="localhost,127.0.0.1"

echo "🔧 Setting up test buckets for migration tests..."

# MinIO configuration
MINIO_ENDPOINT="http://127.0.0.1:9000"
MINIO_ACCESS_KEY="minioadmin"
MINIO_SECRET_KEY="minioadmin"
MINIO_ALIAS="local-minio"

# Azurite configuration
AZURITE_ENDPOINT="http://127.0.0.1:10000/devstoreaccount1"
AZURITE_CONNECTION_STRING="DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"

# Test bucket names
TEST_BUCKETS=("test-source-bucket" "test-dest-bucket" "test-migration-bucket")

echo ""
echo "📦 Setting up MinIO buckets..."

# Check if MinIO container is running
if docker ps --filter "name=cloudless-blob-minio" --format "{{.Names}}" | grep -q cloudless-blob-minio; then
    # Create test buckets using docker exec (bypasses proxy issues)
    for bucket in "${TEST_BUCKETS[@]}"; do
        echo "  Creating MinIO bucket: $bucket"
        docker exec cloudless-blob-minio mc mb /data/$bucket 2>/dev/null || echo "    (bucket may already exist)"
    done

    echo "✅ MinIO buckets created"
else
    echo "⚠️  MinIO container not running. Start with: make local-env-start"
fi

echo ""
echo "☁️  Setting up Azurite containers..."

# Check if Azurite container is running
if docker ps --filter "name=cloudless-blob-azurite" --format "{{.Names}}" | grep -q cloudless-blob-azurite; then
    # Create test containers using curl (bypasses proxy issues)
    for container in "${TEST_BUCKETS[@]}"; do
        echo "  Creating Azurite container: $container"
        # Use curl to create container via REST API
        curl -s -X PUT "http://127.0.0.1:10000/devstoreaccount1/$container?restype=container" \
            -H "x-ms-date: $(date -u +"%a, %d %b %Y %H:%M:%S GMT")" \
            -H "x-ms-version: 2021-08-06" > /dev/null 2>&1 || echo "    (container may already exist)"
    done

    echo "✅ Azurite containers created"
else
    echo "⚠️  Azurite container not running. Start with: make local-env-start"
fi

echo ""
echo "✅ Test environment setup complete!"
echo ""
echo "Next steps:"
echo "  1. Run migration tests: make test-migrator-integration"
echo "  2. Or run directly: cd bucket-migrator && go test -tags=integration -v"
echo ""
