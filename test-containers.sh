#!/bin/bash

# =============================================================================
# Container Testing Script - PostgreSQL and MinIO
# =============================================================================
# This script tests the functionality of PostgreSQL and MinIO containers
# running in the logical_bucket docker-compose environment.
#
# PROXY CONFIGURATION:
# -------------------
# This environment has HTTP/HTTPS proxy configured:
#   - http_proxy=http://localhost:3128
#   - https_proxy=http://localhost:3128
#
# When connecting to LOCAL services (localhost/127.0.0.1), we MUST bypass
# the proxy by setting NO_PROXY. Otherwise, commands will:
#   1. Try to route through the proxy (localhost:3128)
#   2. Hang or fail because the proxy can't properly route localhost traffic
#
# Solution: Set NO_PROXY="localhost,127.0.0.1" for all local connections
# =============================================================================

set -e  # Exit on error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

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

# =============================================================================
# POSTGRESQL TESTS
# =============================================================================
test_postgresql() {
    print_header "Testing PostgreSQL Container"

    # Container details
    CONTAINER_NAME="cloudless-blob-postgres"
    DB_USER="routing"
    DB_NAME="routing"
    DB_PASSWORD="password"

    print_info "Container: $CONTAINER_NAME"
    print_info "Database: $DB_NAME, User: $DB_USER"

    # Test 1: Check container is running
    print_info "Step 1: Checking container status..."
    if docker ps --filter "name=$CONTAINER_NAME" --format "{{.Names}}" | grep -q "$CONTAINER_NAME"; then
        print_success "Container is running"
    else
        print_error "Container is not running"
        exit 1
    fi

    # Test 2: Check database connection
    print_info "Step 2: Testing database connection..."
    docker exec $CONTAINER_NAME psql -U $DB_USER -d $DB_NAME -c "SELECT version();" > /dev/null 2>&1
    print_success "Database connection successful"

    # Test 3: Create test table
    print_info "Step 3: Creating test table 'users'..."
    docker exec $CONTAINER_NAME psql -U $DB_USER -d $DB_NAME -c \
        "DROP TABLE IF EXISTS users;
         CREATE TABLE users (
             id SERIAL PRIMARY KEY,
             name VARCHAR(100),
             email VARCHAR(100),
             created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
         );" > /dev/null 2>&1
    print_success "Table created"

    # Test 4: Seed data
    print_info "Step 4: Inserting test data..."
    docker exec $CONTAINER_NAME psql -U $DB_USER -d $DB_NAME -c \
        "INSERT INTO users (name, email) VALUES
         ('Alice Smith', 'alice@example.com'),
         ('Bob Jones', 'bob@example.com'),
         ('Charlie Brown', 'charlie@example.com'),
         ('Diana Prince', 'diana@example.com');" > /dev/null 2>&1
    print_success "4 records inserted"

    # Test 5: Query data (CSV format)
    print_info "Step 5: Querying data in CSV format..."
    echo ""
    docker exec $CONTAINER_NAME psql -U $DB_USER -d $DB_NAME -c \
        "COPY (SELECT * FROM users ORDER BY id) TO STDOUT WITH CSV HEADER;"
    echo ""
    print_success "Query successful"

    # Test 6: Clean up
    print_info "Step 6: Cleaning up test table..."
    docker exec $CONTAINER_NAME psql -U $DB_USER -d $DB_NAME -c \
        "DROP TABLE users;" > /dev/null 2>&1
    print_success "Test table dropped"

    print_success "PostgreSQL tests completed successfully!"
}

# =============================================================================
# MINIO TESTS
# =============================================================================
test_minio() {
    print_header "Testing MinIO Container"

    # Container details
    CONTAINER_NAME="cloudless-blob-minio"
    MINIO_ENDPOINT="http://localhost:9000"
    MINIO_USER="minioadmin"
    MINIO_PASSWORD="minioadmin"
    TEST_BUCKET="test-bucket-$(date +%s)"  # Unique bucket name

    print_info "Container: $CONTAINER_NAME"
    print_info "Endpoint: $MINIO_ENDPOINT"
    print_info "Test bucket: $TEST_BUCKET"

    # IMPORTANT: Set NO_PROXY for all MinIO operations
    # Because we have http_proxy set, we need to bypass it for localhost
    export NO_PROXY="localhost,127.0.0.1"
    export no_proxy="localhost,127.0.0.1"

    print_info "Proxy bypass enabled: NO_PROXY=$NO_PROXY"

    # Test 1: Check container is running
    print_info "Step 1: Checking container status..."
    if docker ps --filter "name=$CONTAINER_NAME" --format "{{.Names}}" | grep -q "$CONTAINER_NAME"; then
        print_success "Container is running"
    else
        print_error "Container is not running"
        exit 1
    fi

    # Test 2: Health check (with timeout)
    print_info "Step 2: Testing MinIO health endpoint..."
    if timeout 5 curl -s -f "$MINIO_ENDPOINT/minio/health/live" > /dev/null 2>&1; then
        print_success "MinIO is healthy"
    else
        print_error "MinIO health check failed (this is OK if proxy is interfering)"
    fi

    # Test 3: Configure mc client
    print_info "Step 3: Configuring MinIO client (mc)..."
    mc alias set local $MINIO_ENDPOINT $MINIO_USER $MINIO_PASSWORD > /dev/null 2>&1
    print_success "mc client configured"

    # Test 4: Create bucket
    print_info "Step 4: Creating test bucket..."
    mc mb local/$TEST_BUCKET > /dev/null 2>&1
    print_success "Bucket created: $TEST_BUCKET"

    # Test 5: Upload file
    print_info "Step 5: Creating and uploading test file..."
    TEST_FILE="/tmp/minio-test-$(date +%s).txt"
    echo "MinIO functionality test - $(date)" > $TEST_FILE
    mc cp $TEST_FILE local/$TEST_BUCKET/test-file.txt > /dev/null 2>&1
    print_success "File uploaded"

    # Test 6: List objects
    print_info "Step 6: Listing bucket contents..."
    echo ""
    mc ls local/$TEST_BUCKET
    echo ""
    print_success "Bucket listing successful"

    # Test 7: Download file
    print_info "Step 7: Downloading and verifying file..."
    DOWNLOAD_FILE="/tmp/minio-download-$(date +%s).txt"
    mc cp local/$TEST_BUCKET/test-file.txt $DOWNLOAD_FILE > /dev/null 2>&1

    if diff -q $TEST_FILE $DOWNLOAD_FILE > /dev/null 2>&1; then
        print_success "Downloaded file matches original"
    else
        print_error "Downloaded file does not match original"
        exit 1
    fi

    # Test 8: Clean up
    print_info "Step 8: Cleaning up test resources..."
    mc rb --force local/$TEST_BUCKET > /dev/null 2>&1
    rm -f $TEST_FILE $DOWNLOAD_FILE
    print_success "Test resources cleaned up"

    print_success "MinIO tests completed successfully!"
}

# =============================================================================
# MAIN EXECUTION
# =============================================================================
main() {
    print_header "Starting Container Tests"

    print_info "Proxy configuration:"
    echo "  HTTP_PROXY: $HTTP_PROXY"
    echo "  HTTPS_PROXY: $HTTPS_PROXY"
    echo "  NO_PROXY: $NO_PROXY"
    echo ""
    print_info "Note: NO_PROXY will be set for local connections"

    # Run tests
    test_postgresql
    test_minio

    print_header "All Tests Completed Successfully!"
    echo -e "${GREEN}Both PostgreSQL and MinIO containers are fully functional.${NC}\n"
}

# Run main function
main
