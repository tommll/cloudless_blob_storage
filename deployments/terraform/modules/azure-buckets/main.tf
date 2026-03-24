variable "environment" {
  type = string
}

variable "location" {
  type = string
}

variable "resource_group_name" {
  type = string
}

variable "buckets" {
  type = map(object({
    public_access = string
  }))
}

# Resource Group
resource "azurerm_resource_group" "rg" {
  name     = var.resource_group_name
  location = var.location

  tags = {
    Environment = var.environment
    ManagedBy   = "cloudless-blob"
  }
}

# Storage Account
resource "azurerm_storage_account" "storage" {
  name                     = "atomsblob${var.environment}"
  resource_group_name      = azurerm_resource_group.rg.name
  location                 = azurerm_resource_group.rg.location
  account_tier             = "Standard"
  account_replication_type = "ZRS"
  account_kind             = "StorageV2"

  enable_https_traffic_only = true
  min_tls_version          = "TLS1_2"

  blob_properties {
    versioning_enabled = true

    delete_retention_policy {
      days = 7
    }

    container_delete_retention_policy {
      days = 7
    }
  }

  tags = {
    Environment = var.environment
    ManagedBy   = "cloudless-blob"
  }
}

# Blob Containers
resource "azurerm_storage_container" "containers" {
  for_each = var.buckets

  name                  = each.key
  storage_account_name  = azurerm_storage_account.storage.name
  container_access_type = each.value.public_access
}

# Network Rules (restrict access)
resource "azurerm_storage_account_network_rules" "network_rules" {
  storage_account_id = azurerm_storage_account.storage.id

  default_action = "Deny"
  bypass         = ["AzureServices"]

  # Allow access from specific IPs or VNets
  # ip_rules                   = ["1.2.3.4"]
  # virtual_network_subnet_ids = [azurerm_subnet.example.id]
}

# Managed Identity for bucket-gateway
resource "azurerm_user_assigned_identity" "bucket_gateway" {
  name                = "cloudless-blob-gateway-${var.environment}"
  resource_group_name = azurerm_resource_group.rg.name
  location            = azurerm_resource_group.rg.location
}

# Role assignment for storage access
resource "azurerm_role_assignment" "bucket_gateway_storage" {
  scope                = azurerm_storage_account.storage.id
  role_definition_name = "Storage Blob Data Contributor"
  principal_id         = azurerm_user_assigned_identity.bucket_gateway.principal_id
}

# Outputs
output "storage_account_name" {
  value = azurerm_storage_account.storage.name
}

output "storage_account_id" {
  value = azurerm_storage_account.storage.id
}

output "container_names" {
  value = {
    for k, v in azurerm_storage_container.containers : k => v.name
  }
}

output "gateway_identity_id" {
  value = azurerm_user_assigned_identity.bucket_gateway.id
}

output "primary_access_key" {
  value     = azurerm_storage_account.storage.primary_access_key
  sensitive = true
}
