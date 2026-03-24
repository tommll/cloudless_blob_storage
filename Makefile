# Cloudless Blob Makefile

.PHONY: help build test deploy clean

# Variables
DOCKER_REGISTRY ?= atoms
VERSION ?= latest
AWS_REGION ?= us-east-1
NAMESPACE ?= cloudless-blob

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

##@ Build

build-gateway: ## Build bucket-gateway binary
	cd bucket-gateway && go build -o bin/bucket-gateway .

build-operator: ## Build bucket-operator binary
	cd bucket-operator && go build -o bin/bucket-operator .

build-migrator: ## Build bucket-migrator binary
	cd bucket-migrator && go build -o bin/bucket-migrator .

build-all: build-gateway build-operator build-migrator ## Build all binaries

##@ Docker

docker-gateway: ## Build bucket-gateway Docker image
	docker build -t $(DOCKER_REGISTRY)/bucket-gateway:$(VERSION) -f bucket-gateway/Dockerfile .

docker-operator: ## Build bucket-operator Docker image
	docker build -t $(DOCKER_REGISTRY)/bucket-operator:$(VERSION) -f bucket-operator/Dockerfile .

docker-migrator: ## Build bucket-migrator Docker image
	docker build -t $(DOCKER_REGISTRY)/bucket-migrator:$(VERSION) -f bucket-migrator/Dockerfile .

docker-all: docker-gateway docker-operator docker-migrator ## Build all Docker images

docker-push: docker-all ## Push all Docker images to registry
	docker push $(DOCKER_REGISTRY)/bucket-gateway:$(VERSION)
	docker push $(DOCKER_REGISTRY)/bucket-operator:$(VERSION)
	docker push $(DOCKER_REGISTRY)/bucket-migrator:$(VERSION)

##@ Testing

test-gateway: ## Run gateway tests
	cd bucket-gateway && go test -v ./...

test-operator: ## Run operator tests
	cd bucket-operator && go test -v ./...

test-migrator: ## Run migrator tests
	cd bucket-migrator && go test -v ./...

test-all: test-gateway test-operator test-migrator ## Run all tests

test-integration: ## Run integration tests
	@echo "Running integration tests..."
	cd tests && go test -v -tags=integration ./...

test-azure: ## Run Azure integration tests (requires Azurite)
	@echo "Running Azure Blob Storage integration tests..."
	cd bucket-gateway && go test -v -run TestAzureClient

test-azure-real: ## Run tests against real Azure (set AZURE_STORAGE_ACCOUNT and AZURE_STORAGE_KEY)
	@echo "Running tests against real Azure Blob Storage..."
	cd bucket-gateway && USE_REAL_AZURE=true go test -v -run TestAzureClient

benchmark-azure: ## Run Azure client benchmarks
	@echo "Running Azure client benchmarks..."
	cd bucket-gateway && go test -bench=BenchmarkAzureClient -benchmem -run=^$$

##@ Migration Testing

test-migrator-integration: ## Run migrator integration tests (requires Docker)
	@echo "Running bucket-migrator integration tests..."
	@echo "Checking if Docker services are running..."
	@docker ps | grep -q cloudless-blob-minio || (echo "❌ MinIO not running. Start with: make local-env-start" && exit 1)
	@docker ps | grep -q cloudless-blob-azurite || (echo "❌ Azurite not running. Start with: make local-env-start" && exit 1)
	@echo "✅ Docker services are running"
	cd bucket-migrator && go test -tags=integration -v -run TestMigration

test-migrator-quick: ## Run quick migrator integration test
	@echo "Running quick migration test (MinIO to MinIO)..."
	cd bucket-migrator && go test -tags=integration -v -run TestMigration_MinIO_to_MinIO

test-migrator-cross-cloud: ## Run cross-cloud migration test (MinIO to Azurite)
	@echo "Running cross-cloud migration test..."
	cd bucket-migrator && go test -tags=integration -v -run TestMigration_MinIO_to_Azurite

test-migrator-sync: ## Run incremental sync test
	@echo "Running incremental sync test..."
	cd bucket-migrator && go test -tags=integration -v -run TestMigration_Sync

test-migrator-performance: ## Run migration performance tests
	@echo "Running migration performance tests..."
	cd bucket-migrator && go test -tags=integration -v -run TestMigration_LargeFile -run TestMigration_ManySmallFiles

setup-test-buckets: ## Setup test buckets in MinIO and Azurite
	@chmod +x scripts/setup-test-buckets.sh
	@./scripts/setup-test-buckets.sh

test-migrator-full: local-env-start setup-test-buckets test-migrator-integration ## Full migration test suite
	@echo "✅ Full migration test suite completed!"

##@ Deployment

terraform-init: ## Initialize Terraform
	cd deployments/terraform && terraform init

terraform-plan: ## Plan Terraform changes
	cd deployments/terraform && terraform plan

terraform-apply: ## Apply Terraform changes
	cd deployments/terraform && terraform apply

k8s-namespace: ## Create Kubernetes namespace
	kubectl create namespace $(NAMESPACE) --dry-run=client -o yaml | kubectl apply -f -

k8s-secrets: ## Apply Kubernetes secrets
	kubectl apply -f deployments/kubernetes/secrets.yaml

k8s-postgres: ## Deploy PostgreSQL
	kubectl apply -f deployments/kubernetes/postgres-deployment.yaml

k8s-operator: ## Deploy bucket operator
	kubectl apply -f deployments/kubernetes/operator-deployment.yaml

k8s-gateway: ## Deploy bucket gateway
	kubectl apply -f deployments/kubernetes/gateway-deployment.yaml

k8s-deploy: k8s-namespace k8s-secrets k8s-postgres k8s-operator k8s-gateway ## Deploy all Kubernetes components
	@echo "Deployment complete!"
	@echo "Check status: kubectl get pods -n $(NAMESPACE)"

k8s-delete: ## Delete all Kubernetes components
	kubectl delete -f deployments/kubernetes/ --ignore-not-found=true

##@ Development

run-gateway: ## Run gateway locally
	cd bucket-gateway && go run main.go

run-operator: ## Run operator locally
	cd bucket-operator && go run main.go

##@ Local Development (Azurite)

azurite-start: ## Start Azurite (Azure Storage Emulator) in Docker
	@chmod +x scripts/start-azurite.sh
	@./scripts/start-azurite.sh

azurite-stop: ## Stop Azurite
	@echo "Stopping Azurite..."
	@docker stop cloudless-blob-azurite 2>/dev/null || true
	@docker rm cloudless-blob-azurite 2>/dev/null || true
	@echo "✅ Azurite stopped"

azurite-logs: ## View Azurite logs
	@docker logs -f cloudless-blob-azurite

azurite-setup: azurite-start ## Start Azurite and create test container
	@sleep 2
	@chmod +x scripts/setup-test-container.sh
	@./scripts/setup-test-container.sh

local-env-start: ## Start all local services (Azurite, PostgreSQL, MinIO)
	@echo "Starting local development environment..."
	@docker-compose up -d
	@echo "Waiting for services to be ready..."
	@sleep 5
	@echo "✅ Local environment ready!"
	@echo ""
	@echo "Services:"
	@echo "  Azurite (Azure):  http://127.0.0.1:10000"
	@echo "  MinIO (AWS):      http://127.0.0.1:9000 (console: http://127.0.0.1:9001)"
	@echo "  PostgreSQL:       localhost:5432"
	@echo ""
	@echo "Run tests: make test-azure"

local-env-stop: ## Stop all local services
	@echo "Stopping local development environment..."
	@docker-compose down
	@echo "✅ Local environment stopped"

local-env-logs: ## View logs from all local services
	@docker-compose logs -f

fmt: ## Format Go code
	gofmt -s -w bucket-gateway bucket-operator bucket-migrator

lint: ## Lint Go code
	golangci-lint run ./...

generate: ## Generate CRD manifests
	cd bucket-operator && controller-gen object:headerFile="hack/boilerplate.go.txt" paths="./..."
	cd bucket-operator && controller-gen crd paths="./..." output:crd:artifacts:config=config/crd/bases

##@ Utilities

logs-gateway: ## Tail gateway logs
	kubectl logs -f -n $(NAMESPACE) -l app=bucket-gateway

logs-operator: ## Tail operator logs
	kubectl logs -f -n $(NAMESPACE) -l app=bucket-operator

logs-migrator: ## Tail migrator logs (provide JOB_NAME)
	kubectl logs -f -n $(NAMESPACE) job/$(JOB_NAME)

port-forward-gateway: ## Port-forward to gateway
	kubectl port-forward -n $(NAMESPACE) svc/bucket-gateway 8080:80

port-forward-postgres: ## Port-forward to PostgreSQL
	kubectl port-forward -n $(NAMESPACE) svc/postgres 5432:5432

shell-gateway: ## Open shell in gateway pod
	kubectl exec -it -n $(NAMESPACE) deployment/bucket-gateway -- /bin/sh

psql: ## Connect to PostgreSQL
	kubectl exec -it -n $(NAMESPACE) statefulset/postgres -- psql -U routing -d routing

##@ Examples

example-bucket: ## Create example bucket
	kubectl apply -f - <<EOF
	apiVersion: storage.atoms.co/v1alpha1
	kind: Bucket
	metadata:
	  name: example-bucket
	spec:
	  logicalName: my-test-bucket
	  provider: aws
	  region: $(AWS_REGION)
	  physicalName: atoms-test-bucket
	EOF

example-migration: ## Create example migration
	kubectl apply -f - <<EOF
	apiVersion: storage.atoms.co/v1alpha1
	kind: Migration
	metadata:
	  name: example-migration
	spec:
	  bucketRef:
	    name: example-bucket
	  source:
	    provider: aws
	    region: us-east-1
	    physicalName: atoms-test-bucket-src
	  destination:
	    provider: azure
	    region: eastus
	    physicalName: atoms-test-bucket-dest
	  strategy:
	    copyWorkers: 10
	    syncBeforeCutover: true
	EOF

##@ Cleanup

clean: ## Clean build artifacts
	rm -rf bucket-gateway/bin
	rm -rf bucket-operator/bin
	rm -rf bucket-migrator/bin

clean-docker: ## Remove Docker images
	docker rmi $(DOCKER_REGISTRY)/bucket-gateway:$(VERSION) || true
	docker rmi $(DOCKER_REGISTRY)/bucket-operator:$(VERSION) || true
	docker rmi $(DOCKER_REGISTRY)/bucket-migrator:$(VERSION) || true

clean-all: clean clean-docker ## Clean everything
