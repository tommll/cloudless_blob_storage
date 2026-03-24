#!/bin/bash

# Test PostgreSQL connection and operations
# Usage: ./scripts/test-postgres.sh

set -e

# Colors for output
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}Testing PostgreSQL Connection...${NC}\n"

# Get to root directory
cd "$(dirname "$0")/.."

# Load environment variables from .env if it exists
if [ -f .env ]; then
    echo "Loading environment from .env file..."
    export $(cat .env | grep -v '^#' | grep -v '^$' | xargs)
fi

# Set defaults if not in environment
export POSTGRES_HOST=${POSTGRES_HOST:-localhost}
export POSTGRES_PORT=${POSTGRES_PORT:-5432}
export POSTGRES_USER=${POSTGRES_USER:-routing}
export POSTGRES_PASSWORD=${POSTGRES_PASSWORD:-password}
export POSTGRES_DB=${POSTGRES_DB:-routing}

# Run the db tests
cd db
go test -v

echo -e "\n${GREEN}Test completed successfully!${NC}"
