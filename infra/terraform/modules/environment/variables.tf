variable "project_id" {
  description = "GCP project ID of this environment (see infra/terraform/projects/main.tf)."
  type        = string
}

variable "region" {
  description = "GCP region. Must be a free-tier region."
  type        = string

  validation {
    condition     = contains(["us-central1", "us-east1", "us-west1"], var.region)
    error_message = "Use a free-tier region (us-central1, us-east1, us-west1). Other regions need cost approval."
  }
}
