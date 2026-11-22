variable "name" {
  description = "Service name (e.g. leads). Used as the Cloud Run service name."
  type        = string
}

variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "region" {
  description = "GCP region. Keep to a free-tier region (us-central1, us-east1, us-west1)."
  type        = string
}

variable "image" {
  description = "Initial container image. CI deploys real images afterwards (Terraform ignores image changes)."
  type        = string
  default     = "us-docker.pkg.dev/cloudrun/container/hello"
}

variable "env" {
  description = "Plain (non-secret) environment variables for the container."
  type        = map(string)
  default     = {}
}

variable "public" {
  description = "Allow unauthenticated invocations (allUsers). Only the gateway should be public."
  type        = bool
  default     = false
}

# Free-tier guardrails: scale to zero and cap instances so a traffic spike
# can't run up a bill. Raising these needs explicit cost approval.
variable "max_instances" {
  description = "Maximum Cloud Run instances. Keep low to stay within the free tier."
  type        = number
  default     = 1

  validation {
    condition     = var.max_instances >= 1 && var.max_instances <= 2
    error_message = "max_instances above 2 risks leaving the free tier; get cost approval and change this validation deliberately."
  }
}

variable "memory" {
  description = "Memory limit per instance."
  type        = string
  default     = "256Mi"
}
