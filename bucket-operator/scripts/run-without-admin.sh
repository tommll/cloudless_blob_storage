#!/bin/bash

# Bucket Operator - Run Without Cluster Admin Permissions
# This script helps you run the operator when you don't have cluster-admin permissions

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
BUCKET_CRD="buckets.storage.atoms.co"
MIGRATION_CRD="migrations.storage.atoms.co"
BUCKET_CRD_FILE="config/crd/bases/storage.atoms.co_buckets.yaml"
MIGRATION_CRD_FILE="config/crd/bases/storage.atoms.co_migrations.yaml"
SAMPLE_FILE="config/samples/bucket_minio.yaml"

echo -e "${BLUE}=========================================${NC}"
echo -e "${BLUE}Bucket Operator${NC}"
echo -e "${BLUE}Running Without Cluster Admin Permissions${NC}"
echo -e "${BLUE}=========================================${NC}"
echo ""

# Function to print step headers
print_step() {
    echo -e "${BLUE}[Step $1]${NC} $2"
}

# Function to print success
print_success() {
    echo -e "${GREEN}✓${NC} $1"
}

# Function to print error
print_error() {
    echo -e "${RED}✗${NC} $1"
}

# Function to print warning
print_warning() {
    echo -e "${YELLOW}⚠${NC} $1"
}

# Function to print info
print_info() {
    echo -e "${BLUE}ℹ${NC} $1"
}

# Check if kubectl is available
print_step 1 "Checking prerequisites..."
if ! command -v kubectl &> /dev/null; then
    print_error "kubectl not found. Please install kubectl first."
    exit 1
fi
print_success "kubectl is installed"

if ! command -v go &> /dev/null; then
    print_error "go not found. Please install Go 1.21 or higher."
    exit 1
fi
print_success "go is installed ($(go version | awk '{print $3}'))"
echo ""

# Check cluster connectivity
print_step 2 "Checking Kubernetes cluster connectivity..."
if ! kubectl cluster-info &> /dev/null; then
    print_error "Cannot connect to Kubernetes cluster"
    echo ""
    echo "Please ensure:"
    echo "  1. You have a valid kubeconfig"
    echo "  2. You can access the cluster"
    echo ""
    echo "Try running: kubectl cluster-info"
    exit 1
fi
CLUSTER_URL=$(kubectl cluster-info | grep "Kubernetes control plane" | awk '{print $NF}')
print_success "Connected to cluster: $CLUSTER_URL"
CURRENT_CONTEXT=$(kubectl config current-context)
print_info "Current context: $CURRENT_CONTEXT"
echo ""

# Check if CRDs are installed
print_step 3 "Checking if CRDs are installed..."
BUCKET_CRD_INSTALLED=false
MIGRATION_CRD_INSTALLED=false

if kubectl get crd "$BUCKET_CRD" &> /dev/null; then
    print_success "Bucket CRD '$BUCKET_CRD' is already installed!"
    BUCKET_CRD_INSTALLED=true
else
    print_warning "Bucket CRD '$BUCKET_CRD' is not installed"
fi

if kubectl get crd "$MIGRATION_CRD" &> /dev/null; then
    print_success "Migration CRD '$MIGRATION_CRD' is already installed!"
    MIGRATION_CRD_INSTALLED=true
else
    print_warning "Migration CRD '$MIGRATION_CRD' is not installed"
fi
echo ""

# If CRDs are not installed, provide instructions for admin
if [ "$BUCKET_CRD_INSTALLED" = false ] || [ "$MIGRATION_CRD_INSTALLED" = false ]; then
    print_step 4 "Requesting CRD installation from cluster admin..."
    echo ""
    echo -e "${YELLOW}═══════════════════════════════════════════════════${NC}"
    echo -e "${YELLOW}ACTION REQUIRED: Contact Your Cluster Administrator${NC}"
    echo -e "${YELLOW}═══════════════════════════════════════════════════${NC}"
    echo ""
    echo "Since you don't have cluster-admin permissions, please send the"
    echo "following information to your Kubernetes cluster administrator:"
    echo ""
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${GREEN}Email Template:${NC}"
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo ""
    echo "Subject: Request to Install Bucket Operator CRDs"
    echo ""
    echo "Hi [Admin Name],"
    echo ""
    echo "I'm developing the Bucket Operator and need the following CRDs installed:"
    echo ""
    echo "CRD Names:"
    echo "  - $BUCKET_CRD"
    echo "  - $MIGRATION_CRD"
    echo ""
    echo "CRD Files:"
    echo "  - $(pwd)/$BUCKET_CRD_FILE"
    echo "  - $(pwd)/$MIGRATION_CRD_FILE"
    echo ""
    echo "Installation commands:"
    echo "  kubectl apply -f $(pwd)/$BUCKET_CRD_FILE"
    echo "  kubectl apply -f $(pwd)/$MIGRATION_CRD_FILE"
    echo ""
    echo "Or from the bucket-operator directory:"
    echo "  make install"
    echo ""
    echo "These CRDs allow management of cloud storage buckets and migrations"
    echo "across different cloud providers."
    echo ""
    echo "Please let me know once they're installed."
    echo ""
    echo "Thank you!"
    echo ""
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo ""

    # Create a file for the admin
    ADMIN_SCRIPT="install-crd-admin.sh"
    cat > "$ADMIN_SCRIPT" << 'EOF'
#!/bin/bash
# This script should be run by a Kubernetes cluster administrator
# to install the Bucket Operator CRDs

set -e

echo "Installing Bucket Operator CRDs..."
kubectl apply -f config/crd/bases/storage.atoms.co_buckets.yaml
kubectl apply -f config/crd/bases/storage.atoms.co_migrations.yaml

echo ""
echo "Verifying installation..."
kubectl get crd buckets.storage.atoms.co
kubectl get crd migrations.storage.atoms.co

echo ""
echo "✓ Bucket Operator CRDs installed successfully!"
echo ""
echo "The user can now run their operator with:"
echo "  ./scripts/run-without-admin.sh"
EOF
    chmod +x "$ADMIN_SCRIPT"

    print_info "Created admin installation script: $ADMIN_SCRIPT"
    print_info "You can share this script with your cluster administrator"
    echo ""

    # Ask if user wants to try installing anyway
    echo -e "${YELLOW}Would you like to try installing the CRDs yourself?${NC}"
    echo "(This will likely fail if you don't have cluster-admin permissions)"
    read -p "Try anyway? (y/N): " -n 1 -r
    echo ""

    if [[ $REPLY =~ ^[Yy]$ ]]; then
        echo ""
        print_info "Attempting to install CRDs..."
        INSTALL_SUCCESS=true

        if ! kubectl apply -f "$BUCKET_CRD_FILE" 2>&1; then
            INSTALL_SUCCESS=false
        fi

        if ! kubectl apply -f "$MIGRATION_CRD_FILE" 2>&1; then
            INSTALL_SUCCESS=false
        fi

        if [ "$INSTALL_SUCCESS" = true ]; then
            print_success "CRDs installed successfully!"
            BUCKET_CRD_INSTALLED=true
            MIGRATION_CRD_INSTALLED=true
        else
            print_error "Failed to install CRDs (expected if you don't have cluster-admin)"
            echo ""
            print_warning "Please contact your cluster administrator to install the CRDs"
            echo ""
            echo "Once the CRDs are installed, run this script again:"
            echo "  ./scripts/run-without-admin.sh"
            echo ""
            exit 1
        fi
    else
        echo ""
        print_info "Skipping CRD installation"
        print_warning "Please have your cluster admin install the CRDs first"
        echo ""
        echo "Once installed, run this script again:"
        echo "  ./scripts/run-without-admin.sh"
        echo ""
        exit 0
    fi
fi

# CRDs are installed, proceed with running the operator
print_step 5 "Verifying CRD details..."
kubectl get crd "$BUCKET_CRD" -o jsonpath='{.spec.group}' > /dev/null
kubectl get crd "$MIGRATION_CRD" -o jsonpath='{.spec.group}' > /dev/null
print_success "CRDs are valid and accessible"
echo ""

# Check if dependencies are ready
print_step 6 "Checking Go dependencies..."
if [ ! -f "go.sum" ]; then
    print_info "Installing dependencies..."
    go mod tidy
fi
print_success "Dependencies are ready"
echo ""

# Build the operator
print_step 7 "Building the operator..."
if [ ! -f "bin/manager" ] || [ "main.go" -nt "bin/manager" ]; then
    print_info "Building binary..."
    go build -o bin/manager main.go
    print_success "Build complete: bin/manager"
else
    print_success "Binary is up to date: bin/manager"
fi
echo ""

# Provide instructions for testing
print_step 8 "Setup complete! Ready to run the operator."
echo ""
echo -e "${GREEN}═══════════════════════════════════════════════════${NC}"
echo -e "${GREEN}Operator is ready to run!${NC}"
echo -e "${GREEN}═══════════════════════════════════════════════════${NC}"
echo ""
echo -e "${BLUE}Next steps:${NC}"
echo ""
echo "1. Start the operator (in this terminal):"
echo -e "   ${GREEN}./bin/manager${NC}"
echo ""
echo "2. In another terminal, create a Bucket resource:"
echo -e "   ${GREEN}kubectl apply -f $SAMPLE_FILE${NC}"
echo ""
echo "3. Check the status:"
echo -e "   ${GREEN}kubectl get buckets${NC}"
echo -e "   ${GREEN}kubectl describe bucket <bucket-name>${NC}"
echo ""
echo "4. Watch the operator logs in the first terminal for reconciliation messages!"
echo ""
echo -e "${YELLOW}═══════════════════════════════════════════════════${NC}"
echo ""

# Ask if user wants to start the operator now
read -p "Start the operator now? (Y/n): " -n 1 -r
echo ""

if [[ ! $REPLY =~ ^[Nn]$ ]]; then
    echo ""
    print_info "Starting the operator..."
    echo ""
    echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
    echo -e "${BLUE}Operator Logs (Press Ctrl+C to stop)${NC}"
    echo -e "${BLUE}═══════════════════════════════════════════════════${NC}"
    echo ""
    echo "In another terminal, you can now:"
    echo "  - Create resources: kubectl apply -f $SAMPLE_FILE"
    echo "  - List resources: kubectl get buckets"
    echo "  - View details: kubectl describe bucket <bucket-name>"
    echo ""
    echo -e "${BLUE}─────────────────────────────────────────────────────${NC}"
    echo ""

    # Run the operator
    ./bin/manager
else
    echo ""
    print_info "Operator not started"
    echo ""
    echo "When you're ready to start it, run:"
    echo "  ./bin/manager"
    echo ""
    echo "Or use the Makefile:"
    echo "  make run"
    echo ""
fi
