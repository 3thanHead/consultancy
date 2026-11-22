variable "project_id" {
  description = "GCP project ID."
  type        = string
}

variable "environment" {
  description = "Deployment environment."
  type        = string
  default     = "dev"
}

variable "region" {
  description = "GCP region. Must be a free-tier region."
  type        = string
  default     = "us-central1"

  validation {
    condition     = contains(["us-central1", "us-east1", "us-west1"], var.region)
    error_message = "Use a free-tier region (us-central1, us-east1, us-west1). Other regions need cost approval."
  }
}

variable "backend_services" {
  description = "Internal services. Private; only the gateway may invoke them."
  type        = set(string)
  default     = ["leads", "scheduling", "contracts"]
}

variable "billing_account_id" {
  description = "Billing account ID (XXXXXX-XXXXXX-XXXXXX) for the budget alert. Null skips the budget."
  type        = string
  default     = null
}

variable "budget_amount_usd" {
  description = "Monthly budget that triggers alert emails. Alerts only; they do not cap spend."
  type        = number
  default     = 1
}
