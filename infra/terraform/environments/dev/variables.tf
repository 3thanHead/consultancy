variable "project_id" {
  description = "GCP project ID (see infra/terraform/projects/main.tf)."
  type        = string
  default     = "consultancy-dev-960073"
}

variable "region" {
  description = "GCP region. Must be a free-tier region (checked by the module)."
  type        = string
  default     = "us-central1"
}

variable "dev_users" {
  description = "People who may open dev's sites, as user:EMAIL, with accounts in our Google organization. Nobody until it's set."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for m in var.dev_users : can(regex("^user:[^@:\\s]+@[^@:\\s]+\\.[a-z]+$", m))])
    error_message = "Set dev_users to a list such as [\"user:you@example.com\"]."
  }
}
