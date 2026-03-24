# Image URL to use all building/pushing image targets
IMG ?= bucket-operator:latest

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

.PHONY: all
all: build

.PHONY: build
build: ## Build manager binary.
	go build -o bin/manager main.go

.PHONY: run
run: ## Run the operator locally (outside cluster).
	go run ./main.go

.PHONY: install
install: ## Install CRDs into the K8s cluster specified in ~/.kube/config.
	kubectl apply -f config/crd/bases/storage.atoms.co_buckets.yaml
	kubectl apply -f config/crd/bases/storage.atoms.co_migrations.yaml

.PHONY: uninstall
uninstall: ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config.
	kubectl delete -f config/crd/bases/storage.atoms.co_buckets.yaml --ignore-not-found=true
	kubectl delete -f config/crd/bases/storage.atoms.co_migrations.yaml --ignore-not-found=true

.PHONY: deploy-sample-aws
deploy-sample-aws: ## Deploy sample AWS Bucket resource.
	kubectl apply -f config/samples/bucket_aws.yaml

.PHONY: test-provision-minio-bucket
test-provision-minio-bucket:
	kubectl apply -f config/crd/bases/storage.atoms.co_buckets.yaml
	kubectl delete bucket my-minio-bucket
	kubectl apply -f config/samples/bucket_minio.yaml

.PHONY: deploy-sample-azure
deploy-sample-azure: ## Deploy sample Azure Bucket resource.
	kubectl apply -f config/samples/bucket_azure.yaml

.PHONY: deploy-sample-minio
deploy-sample-minio: ## Deploy sample MinIO Bucket resource.
	kubectl apply -f config/samples/bucket_minio.yaml

.PHONY: deploy-sample-gcp
deploy-sample-gcp: ## Deploy sample GCP Bucket resource.
	kubectl apply -f config/samples/bucket_gcp.yaml

.PHONY: deploy-migration
deploy-migration: ## Deploy sample Migration resource.
	kubectl apply -f config/samples/migration-azure-to-minio.yaml

.PHONY: docker-build
docker-build: ## Build docker image.
	docker build -t ${IMG} .

.PHONY: docker-push
docker-push: ## Push docker image.
	docker push ${IMG}

.PHONY: tidy
tidy: ## Run go mod tidy.
	go mod tidy

.PHONY: test
test: ## Run unit tests.
	go test ./controllers/... -v

.PHONY: run-without-admin
run-without-admin: ## Run operator without cluster-admin permissions (guided setup).
	./scripts/run-without-admin.sh

.PHONY: test-interactive
test-interactive: ## Run interactive tests (requires operator running in another terminal).
	./scripts/test-while-running.sh

.PHONY: dev
dev: ## Quick start for local development.
	./scripts/local-dev.sh

.PHONY: clean
clean: ## Clean up test resources.
	kubectl delete bucket --all --ignore-not-found=true
	kubectl delete migration --all --ignore-not-found=true

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)
