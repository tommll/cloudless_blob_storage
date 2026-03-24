terraform {
  required_version = ">= 1.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 3.0"
    }
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.0"
    }
  }

  backend "s3" {
    bucket         = "atoms-terraform-state"
    key            = "cloudless-blob/terraform.tfstate"
    region         = "us-east-1"
    encrypt        = true
    dynamodb_table = "terraform-locks"
  }
}

# Provider configurations
provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = "cloudless-blob"
      ManagedBy   = "terraform"
      Environment = var.environment
    }
  }
}

provider "azurerm" {
  features {}
  subscription_id = var.azure_subscription_id
}

provider "google" {
  project = var.gcp_project_id
  region  = var.gcp_region
}

provider "kubernetes" {
  config_path = var.kubeconfig_path
}

# Variables
variable "environment" {
  description = "Environment name (dev, staging, prod)"
  type        = string
  default     = "prod"
}

variable "aws_region" {
  description = "AWS region"
  type        = string
  default     = "us-east-1"
}

variable "azure_subscription_id" {
  description = "Azure subscription ID"
  type        = string
}

variable "azure_location" {
  description = "Azure location"
  type        = string
  default     = "eastus"
}

variable "gcp_project_id" {
  description = "GCP project ID"
  type        = string
}

variable "gcp_region" {
  description = "GCP region"
  type        = string
  default     = "us-central1"
}

variable "kubeconfig_path" {
  description = "Path to kubeconfig"
  type        = string
  default     = "~/.kube/config"
}

# Modules
module "aws_buckets" {
  source = "./modules/aws-buckets"

  environment = var.environment
  region      = var.aws_region
  buckets     = var.aws_buckets
}

module "azure_buckets" {
  source = "./modules/azure-buckets"

  environment   = var.environment
  location      = var.azure_location
  resource_group_name = "cloudless-blob-${var.environment}"
  buckets       = var.azure_buckets
}

module "gcp_buckets" {
  source = "./modules/gcp-buckets"

  environment = var.environment
  project_id  = var.gcp_project_id
  location    = var.gcp_region
  buckets     = var.gcp_buckets
}

module "kubernetes_infra" {
  source = "./modules/kubernetes"

  environment = var.environment
  namespace   = "cloudless-blob"

  postgres_storage_class = "fast-ssd"
  postgres_storage_size  = "50Gi"

  gateway_replicas     = 3
  gateway_image        = "atoms/bucket-gateway:${var.app_version}"
  operator_image       = "atoms/bucket-operator:${var.app_version}"
}

# Outputs
output "aws_bucket_arns" {
  description = "ARNs of created AWS buckets"
  value       = module.aws_buckets.bucket_arns
}

output "azure_storage_account" {
  description = "Azure storage account name"
  value       = module.azure_buckets.storage_account_name
}

output "gcp_bucket_names" {
  description = "GCP bucket names"
  value       = module.gcp_buckets.bucket_names
}

output "gateway_endpoint" {
  description = "Bucket gateway service endpoint"
  value       = module.kubernetes_infra.gateway_endpoint
}

# Bucket definitions
variable "aws_buckets" {
  description = "AWS S3 buckets to create"
  type = map(object({
    versioning_enabled = bool
    lifecycle_rules    = list(object({
      id                   = string
      prefix               = string
      expiration_days      = number
      transition_to_glacier = number
    }))
  }))
  default = {}
}

variable "azure_buckets" {
  description = "Azure Blob containers to create"
  type = map(object({
    public_access = string
  }))
  default = {}
}

variable "gcp_buckets" {
  description = "GCP Storage buckets to create"
  type = map(object({
    storage_class = string
    versioning    = bool
  }))
  default = {}
}

variable "app_version" {
  description = "Application version tag"
  type        = string
  default     = "latest"
}
