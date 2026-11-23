variable "org_id" {
  description = "Organization that owns the projects."
  type        = string
}

variable "billing_account" {
  description = "Billing account the projects are linked to (XXXXXX-XXXXXX-XXXXXX)."
  type        = string
}

variable "admins" {
  description = "People who may impersonate the Terraform service account (infrastructure write access), as user:EMAIL."
  type        = list(string)

  validation {
    condition     = length(var.admins) > 0 && alltrue([for m in var.admins : can(regex("^user:[^@:\\s]+@[^@:\\s]+\\.[a-z]+$", m))])
    error_message = "Set admins to a non-empty list such as [\"user:you@gmail.com\"]."
  }
}

variable "impersonate" {
  description = "Run as the Terraform service account. Set false only for the first apply, which creates it."
  type        = bool
  default     = true
}
