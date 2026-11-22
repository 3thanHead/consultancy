variable "org_id" {
  description = "Organization that owns the projects."
  type        = string
}

variable "billing_account" {
  description = "Billing account the projects are linked to (XXXXXX-XXXXXX-XXXXXX)."
  type        = string
}

variable "impersonators" {
  description = "Members allowed to impersonate the Terraform service account, e.g. [\"user:you@example.com\"]."
  type        = list(string)
}

variable "impersonate" {
  description = "Run as the Terraform service account. Set false only for the first apply, which creates it."
  type        = bool
  default     = true
}
