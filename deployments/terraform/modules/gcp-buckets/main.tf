variable "environment" {
  type = string
}

variable "project_id" {
  type = string
}

variable "location" {
  type = string
}

variable "buckets" {
  type = map(object({
    storage_class = string
    versioning    = bool
  }))
}

# GCS Buckets
resource "google_storage_bucket" "buckets" {
  for_each = var.buckets

  name          = "atoms-${var.environment}-${each.key}"
  location      = var.location
  storage_class = each.value.storage_class
  project       = var.project_id

  uniform_bucket_level_access = true

  versioning {
    enabled = each.value.versioning
  }

  encryption {
    default_kms_key_name = google_kms_crypto_key.bucket_key.id
  }

  lifecycle_rule {
    condition {
      age = 90
    }
    action {
      type          = "SetStorageClass"
      storage_class = "NEARLINE"
    }
  }

  lifecycle_rule {
    condition {
      age = 365
    }
    action {
      type          = "SetStorageClass"
      storage_class = "COLDLINE"
    }
  }

  labels = {
    environment = var.environment
    managed_by  = "cloudless-blob"
  }
}

# KMS Key for encryption
resource "google_kms_key_ring" "bucket_keyring" {
  name     = "cloudless-blob-${var.environment}"
  location = var.location
  project  = var.project_id
}

resource "google_kms_crypto_key" "bucket_key" {
  name     = "bucket-encryption-key"
  key_ring = google_kms_key_ring.bucket_keyring.id

  rotation_period = "7776000s" # 90 days

  lifecycle {
    prevent_destroy = true
  }
}

# Service Account for bucket-gateway
resource "google_service_account" "bucket_gateway" {
  account_id   = "cloudless-blob-gateway-${var.environment}"
  display_name = "Cloudless Blob Gateway"
  project      = var.project_id
}

# Grant storage access to service account
resource "google_storage_bucket_iam_member" "bucket_gateway_access" {
  for_each = google_storage_bucket.buckets

  bucket = each.value.name
  role   = "roles/storage.objectAdmin"
  member = "serviceAccount:${google_service_account.bucket_gateway.email}"
}

# Grant KMS decrypt permission
resource "google_kms_crypto_key_iam_member" "bucket_gateway_kms" {
  crypto_key_id = google_kms_crypto_key.bucket_key.id
  role          = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
  member        = "serviceAccount:${google_service_account.bucket_gateway.email}"
}

# Workload Identity binding (for GKE)
resource "google_service_account_iam_member" "workload_identity" {
  service_account_id = google_service_account.bucket_gateway.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[cloudless-blob/bucket-gateway]"
}

# Outputs
output "bucket_names" {
  value = {
    for k, v in google_storage_bucket.buckets : k => v.name
  }
}

output "bucket_urls" {
  value = {
    for k, v in google_storage_bucket.buckets : k => v.url
  }
}

output "service_account_email" {
  value = google_service_account.bucket_gateway.email
}

output "kms_key_id" {
  value = google_kms_crypto_key.bucket_key.id
}
