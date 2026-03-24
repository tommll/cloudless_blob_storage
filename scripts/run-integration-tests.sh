#!/bin/bash

# Script to run integration tests inside Docker network to bypass proxy issues
# This runs the tests in a container on the same network as MinIO and Azurite

set -e

NETWORK="logical_bucket_cloudless-blob"
WORKSPACE="/workspace"

echo "🧪 Running integration tests inside Docker network..."
echo ""

# Run tests in a Go container on the same Docker network as MinIO/Azurite
docker run --rm \
  --network $NETWORK \
  -v "$(pwd):/workspace" \
  -w /workspace/bucket-migrator \
  -e MINIO_ENDPOINT="http://cloudless-blob-minio:9000" \
  -e AZURITE_ENDPOINT="http://cloudless-blob-azurite:10000/devstoreaccount1" \
  golang:1.24.0-alpine \
  sh -c '
    echo "📦 Installing dependencies..."
    apk add --no-cache git ca-certificates

    echo ""
    echo "🔍 Running integration tests..."
    echo ""

    go test -tags=integration -v -timeout 5m
  '

echo ""
echo "✅ Integration tests complete!"
