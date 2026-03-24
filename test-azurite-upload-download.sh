#!/bin/bash
# Test Azurite upload and download functionality using Azure CLI

set -e

echo "🧪 Testing Azurite upload/download functionality..."
echo ""

# Configuration
ACCOUNT_NAME="devstoreaccount1"
ACCOUNT_KEY="Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
CONTAINER_NAME="test-upload-download"
BLOB_NAME="test-file.txt"
TEST_CONTENT="Hello from Azurite test! $(date)"
CONNECTION_STRING="DefaultEndpointsProtocol=http;AccountName=${ACCOUNT_NAME};AccountKey=${ACCOUNT_KEY};BlobEndpoint=http://127.0.0.1:10000/${ACCOUNT_NAME};"

# Colors for output
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[0;33m'
NC='\033[0m' # No Color

# Check if Azure CLI is installed
if ! command -v az &> /dev/null; then
    echo -e "${YELLOW}⚠️  Azure CLI (az) not found. Installing with brew...${NC}"
    echo ""
    echo "If you prefer not to install Azure CLI, you can install it manually:"
    echo "  brew install azure-cli"
    echo ""
    read -p "Install Azure CLI now? (y/n) " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        brew install azure-cli
    else
        echo "Aborting. Please install Azure CLI to run this test."
        exit 1
    fi
fi

echo -e "${BLUE}Step 1: Creating test container '${CONTAINER_NAME}'...${NC}"
az storage container create \
    --name "${CONTAINER_NAME}" \
    --connection-string "${CONNECTION_STRING}" \
    --only-show-errors > /dev/null 2>&1 || echo "  (container may already exist)"
echo -e "${GREEN}✓ Container created${NC}"
echo ""

echo -e "${BLUE}Step 2: Creating test file...${NC}"
echo "$TEST_CONTENT" > /tmp/test-azurite-file.txt
echo "  Content: $TEST_CONTENT"
echo -e "${GREEN}✓ Test file created${NC}"
echo ""

echo -e "${BLUE}Step 3: Uploading blob to Azurite...${NC}"
az storage blob upload \
    --container-name "${CONTAINER_NAME}" \
    --name "${BLOB_NAME}" \
    --file /tmp/test-azurite-file.txt \
    --connection-string "${CONNECTION_STRING}" \
    --overwrite \
    --only-show-errors
echo -e "${GREEN}✓ Blob uploaded${NC}"
echo ""

echo -e "${BLUE}Step 4: Listing blobs in container...${NC}"
az storage blob list \
    --container-name "${CONTAINER_NAME}" \
    --connection-string "${CONNECTION_STRING}" \
    --output table \
    --only-show-errors
echo -e "${GREEN}✓ List retrieved${NC}"
echo ""

echo -e "${BLUE}Step 5: Downloading blob from Azurite...${NC}"
az storage blob download \
    --container-name "${CONTAINER_NAME}" \
    --name "${BLOB_NAME}" \
    --file /tmp/test-azurite-downloaded.txt \
    --connection-string "${CONNECTION_STRING}" \
    --only-show-errors
echo "  Downloaded to: /tmp/test-azurite-downloaded.txt"
echo -e "${GREEN}✓ Blob downloaded${NC}"
echo ""

echo -e "${BLUE}Step 6: Verifying content...${NC}"
DOWNLOADED_CONTENT=$(cat /tmp/test-azurite-downloaded.txt)
echo "  Original:   $TEST_CONTENT"
echo "  Downloaded: $DOWNLOADED_CONTENT"
echo ""

if [ "$TEST_CONTENT" = "$DOWNLOADED_CONTENT" ]; then
    echo -e "${GREEN}✅ SUCCESS! Content matches!${NC}"
else
    echo "❌ FAILED! Content does not match!"
    exit 1
fi

echo ""
echo -e "${BLUE}Step 7: Cleaning up...${NC}"
rm -f /tmp/test-azurite-file.txt /tmp/test-azurite-downloaded.txt
echo -e "${GREEN}✓ Cleanup complete${NC}"
echo ""
echo "🎉 All tests passed! Azurite upload/download is working correctly."
