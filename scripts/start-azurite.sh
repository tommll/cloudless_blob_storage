#!/bin/bash
# Start Azurite (Azure Storage Emulator) for local development and testing

set -e

echo "🚀 Starting Azurite (Azure Storage Emulator)..."
echo ""

# Check if Docker is running
if ! docker info > /dev/null 2>&1; then
    echo "❌ Docker is not running. Please start Docker first."
    exit 1
fi

# Stop existing Azurite container if running
if docker ps -a | grep -q cloudless-blob-azurite; then
    echo "Stopping existing Azurite container..."
    docker stop cloudless-blob-azurite > /dev/null 2>&1 || true
    docker rm cloudless-blob-azurite > /dev/null 2>&1 || true
fi

# Start Azurite
echo "Starting Azurite container..."
docker run -d \
    --name cloudless-blob-azurite \
    -p 10000:10000 \
    -p 10001:10001 \
    -p 10002:10002 \
    mcr.microsoft.com/azure-storage/azurite:latest \
    azurite --blobHost 0.0.0.0 --queueHost 0.0.0.0 --tableHost 0.0.0.0 --loose

# Wait for Azurite to be ready
echo "Waiting for Azurite to be ready..."
sleep 3

# Verify Azurite is running
if docker ps | grep -q cloudless-blob-azurite; then
    echo ""
    echo "✅ Azurite is running!"
    echo ""
    echo "📍 Endpoints:"
    echo "   Blob Service:  http://127.0.0.1:10000/devstoreaccount1"
    echo "   Queue Service: http://127.0.0.1:10001/devstoreaccount1"
    echo "   Table Service: http://127.0.0.1:10002/devstoreaccount1"
    echo ""
    echo "🔑 Credentials (well-known test account):"
    echo "   Account Name: devstoreaccount1"
    echo "   Account Key:  Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
    echo ""
    echo "📝 Environment variables:"
    echo "   export AZURE_STORAGE_ACCOUNT=devstoreaccount1"
    echo "   export AZURE_STORAGE_KEY=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
    echo ""
    echo "🧪 Create a test container:"
    echo "   az storage container create --name test-container --connection-string \"DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw==;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;\""
    echo ""
    echo "📊 View logs:"
    echo "   docker logs -f cloudless-blob-azurite"
    echo ""
    echo "🛑 Stop Azurite:"
    echo "   docker stop cloudless-blob-azurite"
    echo ""
else
    echo "❌ Failed to start Azurite"
    exit 1
fi
