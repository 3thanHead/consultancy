variable "org_id" {
  description = "Organization that owns the projects."
  type        = string
}

variable "billing_account" {
  description = "Billing account the projects are linked to (XXXXXX-XXXXXX-XXXXXX)."
  type        = string
}

variable "admin_group" {
  description = "Email of the Google group whose members may impersonate the Terraform service account (infrastructure write access)."
  type        = string

  validation {
    condition     = can(regex("^[^@:\\s]+@[^@:\\s]+\\.[a-z]+$", var.admin_group))
    error_message = "Set admin_group to a Google group's email, such as auto-consultant-admins@googlegroups.com (no \"group:\" prefix)."
  }
}

variable "impersonate" {
  description = "Run as the Terraform service account. Set false only for the first apply, which creates it."
  type        = bool
  default     = true
}
