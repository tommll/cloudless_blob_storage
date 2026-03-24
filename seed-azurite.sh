#!/bin/bash

# =============================================================================
# Azurite Data Seeding Script
# =============================================================================
# This script seeds data to the Azurite (Azure Blob Storage emulator) based on
# a configuration file.
#
# Configuration file format (seed-data.txt):
# ----------------------------------------
# Lines starting with # are comments
# Format: container_name|source_file_path|blob_name
#
# Example:
#   # Upload files to 'documents' container
#   documents|/tmp/readme.txt|readme.txt
#   documents|/tmp/invoice.pdf|invoices/2024/invoice.pdf
#   images|/tmp/logo.png|assets/logo.png
#
# PROXY CONFIGURATION:
# -------------------
# Since this environment has a proxy configured, we set NO_PROXY for localhost
# to ensure Azure CLI can connect directly to Azurite on localhost:10000
# =============================================================================

set -e  # Exit on error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Azurite configuration (from docker-compose.yml)
AZURITE_ACCOUNT="devstoreaccount1"
AZURITE_KEY="Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
AZURITE_ENDPOINT="http://127.0.0.1:10000/devstoreaccount1"
CONTAINER_NAME="cloudless-blob-azurite"

# Configuration file
CONFIG_FILE="${1:-seed-data.txt}"

# Bypass proxy for localhost connections
export NO_PROXY="localhost,127.0.0.1"
export no_proxy="localhost,127.0.0.1"

# Helper functions
print_header() {
    echo -e "\n${BLUE}========================================${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}========================================${NC}\n"
}

print_success() {
    echo -e "${GREEN}✓ $1${NC}"
}

print_info() {
    echo -e "${YELLOW}ℹ $1${NC}"
}

print_error() {
    echo -e "${RED}✗ $1${NC}"
}

# Check if Azure CLI is installed
check_azure_cli() {
    if ! command -v az &> /dev/null; then
        print_error "Azure CLI is not installed"
        echo ""
        echo "Please install Azure CLI:"
        echo "  macOS: brew install azure-cli"
        echo "  Linux: curl -sL https://aka.ms/InstallAzureCLIDeb | sudo bash"
        echo ""
        echo "Or use the Python script alternative (seed-azurite.py)"
        exit 1
    fi
    print_success "Azure CLI found"
}

# Check if Azurite container is running
check_azurite() {
    print_info "Checking Azurite container status..."
    if docker ps --filter "name=$CONTAINER_NAME" --format "{{.Names}}" | grep -q "$CONTAINER_NAME"; then
        print_success "Azurite container is running"
    else
        print_error "Azurite container is not running"
        echo ""
        echo "Start it with: docker-compose up -d azurite"
        exit 1
    fi
}

# Check if configuration file exists
check_config() {
    if [ ! -f "$CONFIG_FILE" ]; then
        print_error "Configuration file not found: $CONFIG_FILE"
        echo ""
        echo "Usage: $0 [config_file]"
        echo "Default: $0 seed-data.txt"
        echo ""
        echo "Create a configuration file with format:"
        echo "  container_name|source_file_path|blob_name"
        echo ""
        echo "Example seed-data.txt:"
        echo "  # Upload test files"
        echo "  test-container|/tmp/test.txt|test.txt"
        echo "  documents|/tmp/readme.md|readme.md"
        exit 1
    fi
    print_success "Configuration file found: $CONFIG_FILE"
}

# Create container if it doesn't exist
create_container() {
    local container=$1

    # Check if container exists
    if az storage container exists \
        --name "$container" \
        --account-name "$AZURITE_ACCOUNT" \
        --account-key "$AZURITE_KEY" \
        --blob-endpoint "$AZURITE_ENDPOINT" \
        --only-show-errors \
        --output tsv 2>/dev/null | grep -q "True"; then
        print_info "Container '$container' already exists"
    else
        print_info "Creating container '$container'..."
        az storage container create \
            --name "$container" \
            --account-name "$AZURITE_ACCOUNT" \
            --account-key "$AZURITE_KEY" \
            --blob-endpoint "$AZURITE_ENDPOINT" \
            --only-show-errors \
            --output none
        print_success "Container '$container' created"
    fi
}

# Upload blob
upload_blob() {
    local container=$1
    local source_file=$2
    local blob_name=$3

    if [ ! -f "$source_file" ]; then
        print_error "Source file not found: $source_file"
        return 1
    fi

    print_info "Uploading '$source_file' -> '$container/$blob_name'..."
    az storage blob upload \
        --container-name "$container" \
        --file "$source_file" \
        --name "$blob_name" \
        --account-name "$AZURITE_ACCOUNT" \
        --account-key "$AZURITE_KEY" \
        --blob-endpoint "$AZURITE_ENDPOINT" \
        --overwrite \
        --only-show-errors \
        --output none
    print_success "Uploaded: $blob_name"
}

# Process configuration file
process_config() {
    print_info "Processing configuration file..."

    local line_num=0
    local upload_count=0
    local container_set=()

    # First pass: create all unique containers
    while IFS='|' read -r container source_file blob_name || [ -n "$container" ]; do
        line_num=$((line_num + 1))

        # Skip empty lines and comments
        [[ -z "$container" || "$container" =~ ^#.*$ ]] && continue

        # Trim whitespace
        container=$(echo "$container" | xargs)

        # Track unique containers
        if [[ ! " ${container_set[@]} " =~ " ${container} " ]]; then
            container_set+=("$container")
            create_container "$container"
        fi
    done < "$CONFIG_FILE"

    echo ""

    # Second pass: upload blobs
    line_num=0
    while IFS='|' read -r container source_file blob_name || [ -n "$container" ]; do
        line_num=$((line_num + 1))

        # Skip empty lines and comments
        [[ -z "$container" || "$container" =~ ^#.*$ ]] && continue

        # Trim whitespace
        container=$(echo "$container" | xargs)
        source_file=$(echo "$source_file" | xargs)
        blob_name=$(echo "$blob_name" | xargs)

        # Validate
        if [ -z "$container" ] || [ -z "$source_file" ] || [ -z "$blob_name" ]; then
            print_error "Invalid line $line_num: missing fields"
            continue
        fi

        # Upload
        if upload_blob "$container" "$source_file" "$blob_name"; then
            upload_count=$((upload_count + 1))
        fi
    done < "$CONFIG_FILE"

    echo ""
    print_success "Uploaded $upload_count blob(s) to ${#container_set[@]} container(s)"
}

# Download and display blob content
show_blob_content() {
    local container=$1
    local blob_name=$2
    local max_lines=10
    local temp_file=$(mktemp)

    print_info "Content of '$blob_name' (first $max_lines lines):"
    echo -e "${YELLOW}----------------------------------------${NC}"

    # Download to temp file and display content
    if az storage blob download \
        --container-name "$container" \
        --name "$blob_name" \
        --account-name "$AZURITE_ACCOUNT" \
        --account-key "$AZURITE_KEY" \
        --blob-endpoint "$AZURITE_ENDPOINT" \
        --only-show-errors \
        --output none \
        --file "$temp_file" 2>/dev/null; then
        head -n "$max_lines" "$temp_file"
        rm -f "$temp_file"
    else
        print_error "Failed to download blob content"
        rm -f "$temp_file"
    fi

    echo -e "${YELLOW}----------------------------------------${NC}"
}

# List uploaded blobs
list_blobs() {
    print_header "Verifying Uploaded Blobs"

    # Get unique containers from config
    local containers=($(grep -v '^#' "$CONFIG_FILE" | grep -v '^$' | cut -d'|' -f1 | xargs -n1 | sort -u))

    for container in "${containers[@]}"; do
        echo -e "${BLUE}Container: $container${NC}"
        az storage blob list \
            --container-name "$container" \
            --account-name "$AZURITE_ACCOUNT" \
            --account-key "$AZURITE_KEY" \
            --blob-endpoint "$AZURITE_ENDPOINT" \
            --only-show-errors \
            --output table \
            --query "[].{Name:name, Size:properties.contentLength, LastModified:properties.lastModified}" || true
        echo ""

        # Get list of blobs in this container and show their content
        local blobs=($(az storage blob list \
            --container-name "$container" \
            --account-name "$AZURITE_ACCOUNT" \
            --account-key "$AZURITE_KEY" \
            --blob-endpoint "$AZURITE_ENDPOINT" \
            --only-show-errors \
            --query "[].name" \
            --output tsv 2>/dev/null))

        for blob in "${blobs[@]}"; do
            show_blob_content "$container" "$blob"
            echo ""
        done
    done
}

# Main execution
main() {
    print_header "Azurite Data Seeding"

    print_info "Configuration:"
    echo "  Account: $AZURITE_ACCOUNT"
    echo "  Endpoint: $AZURITE_ENDPOINT"
    echo "  Config file: $CONFIG_FILE"
    echo "  NO_PROXY: $NO_PROXY"
    echo ""

    check_azure_cli
    check_azurite
    check_config

    echo ""
    process_config

    list_blobs

    print_header "Seeding Complete!"
}

# Run main
main
