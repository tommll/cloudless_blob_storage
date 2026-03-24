#!/bin/bash
# Create test container in Azurite for integration tests

set -e

echo "🧪 Setting up test container in Azurite..."

# Azurite connection string
CONNECTION_STRING="DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"

# Check if Azure CLI is installed
if ! command -v az &> /dev/null; then
    echo "⚠️  Azure CLI not found. Using curl instead..."

    # Create container using REST API
    CONTAINER_NAME="test-container"
    ACCOUNT_NAME="devstoreaccount1"
    DATE=$(date -u +"%a, %d %b %Y %H:%M:%S GMT")

    curl -X PUT "http://127.0.0.1:10000/$ACCOUNT_NAME/$CONTAINER_NAME?restype=container" \
        -H "x-ms-date: $DATE" \
        -H "x-ms-version: 2021-08-06" \
        -w "\nHTTP Status: %{http_code}\n" 2>/dev/null

    echo "✅ Test container created (or already exists)"
else
    echo "Using Azure CLI to create container..."

    # Create test container
    az storage container create \
        --name test-container \
        --connection-string "$CONNECTION_STRING" \
        --output table 2>/dev/null || echo "Container may already exist"

    echo "✅ Test container 'test-container' is ready"

    # List containers to verify
    echo ""
    echo "📦 Available containers:"
    az storage container list \
        --connection-string "$CONNECTION_STRING" \
        --output table 2>/dev/null || echo "Failed to list containers"
fi

echo ""
echo "🎉 Setup complete! You can now run integration tests."
echo ""
echo "Run tests with:"
echo "  cd bucket-gateway"
echo "  go test -v -run TestAzureClient"
echo ""
