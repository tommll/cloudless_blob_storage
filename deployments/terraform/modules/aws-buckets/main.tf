variable "environment" {
  type = string
}

variable "region" {
  type = string
}

variable "buckets" {
  type = map(object({
    versioning_enabled = bool
    lifecycle_rules    = list(object({
      id                   = string
      prefix               = string
      expiration_days      = number
      transition_to_glacier = number
    }))
  }))
}

# S3 Buckets
resource "aws_s3_bucket" "buckets" {
  for_each = var.buckets

  bucket = "atoms-${var.environment}-${each.key}"

  tags = {
    Name        = each.key
    Environment = var.environment
    ManagedBy   = "cloudless-blob"
  }
}

# Versioning
resource "aws_s3_bucket_versioning" "versioning" {
  for_each = var.buckets

  bucket = aws_s3_bucket.buckets[each.key].id

  versioning_configuration {
    status = each.value.versioning_enabled ? "Enabled" : "Suspended"
  }
}

# Server-side encryption
resource "aws_s3_bucket_server_side_encryption_configuration" "encryption" {
  for_each = var.buckets

  bucket = aws_s3_bucket.buckets[each.key].id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
    bucket_key_enabled = true
  }
}

# Block public access
resource "aws_s3_bucket_public_access_block" "public_access_block" {
  for_each = var.buckets

  bucket = aws_s3_bucket.buckets[each.key].id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Lifecycle rules
resource "aws_s3_bucket_lifecycle_configuration" "lifecycle" {
  for_each = {
    for k, v in var.buckets : k => v
    if length(v.lifecycle_rules) > 0
  }

  bucket = aws_s3_bucket.buckets[each.key].id

  dynamic "rule" {
    for_each = each.value.lifecycle_rules

    content {
      id     = rule.value.id
      status = "Enabled"

      filter {
        prefix = rule.value.prefix
      }

      expiration {
        days = rule.value.expiration_days
      }

      dynamic "transition" {
        for_each = rule.value.transition_to_glacier > 0 ? [1] : []

        content {
          days          = rule.value.transition_to_glacier
          storage_class = "GLACIER"
        }
      }
    }
  }
}

# IAM role for bucket-gateway to access S3
resource "aws_iam_role" "bucket_gateway" {
  name = "cloudless-blob-gateway-${var.environment}"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Principal = {
          Federated = "arn:aws:iam::${data.aws_caller_identity.current.account_id}:oidc-provider/${var.oidc_provider}"
        }
        Action = "sts:AssumeRoleWithWebIdentity"
        Condition = {
          StringEquals = {
            "${var.oidc_provider}:sub" = "system:serviceaccount:cloudless-blob:bucket-gateway"
          }
        }
      }
    ]
  })
}

resource "aws_iam_role_policy" "bucket_gateway_s3" {
  name = "s3-access"
  role = aws_iam_role.bucket_gateway.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "s3:GetObject",
          "s3:PutObject",
          "s3:DeleteObject",
          "s3:ListBucket",
          "s3:HeadObject"
        ]
        Resource = [
          for bucket in aws_s3_bucket.buckets : "${bucket.arn}/*"
        ]
      },
      {
        Effect = "Allow"
        Action = [
          "s3:ListBucket"
        ]
        Resource = [
          for bucket in aws_s3_bucket.buckets : bucket.arn
        ]
      }
    ]
  })
}

data "aws_caller_identity" "current" {}

variable "oidc_provider" {
  description = "OIDC provider for IRSA"
  type        = string
  default     = ""
}

# Outputs
output "bucket_arns" {
  value = {
    for k, v in aws_s3_bucket.buckets : k => v.arn
  }
}

output "bucket_names" {
  value = {
    for k, v in aws_s3_bucket.buckets : k => v.id
  }
}

output "gateway_role_arn" {
  value = aws_iam_role.bucket_gateway.arn
}
