variable "project_id" {
  description = "GCP project ID (see infra/terraform/projects/main.tf)."
  type        = string
  default     = "consultancy-prod-960073"
}

variable "region" {
  description = "GCP region. Must be a free-tier region (checked by the module)."
  type        = string
  default     = "us-central1"
}
