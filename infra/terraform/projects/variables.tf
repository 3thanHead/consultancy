variable "org_id" {
  description = "Organization that owns the projects."
  type        = string
}

variable "billing_account" {
  description = "Billing account the projects are linked to (XXXXXX-XXXXXX-XXXXXX)."
  type        = string
}

variable "admins" {
  description = "People who may impersonate the read-only Terraform planner, as user:EMAIL. Applies run only in CI."
  type        = list(string)

  validation {
    condition     = length(var.admins) > 0 && alltrue([for m in var.admins : can(regex("^user:[^@:\\s]+@[^@:\\s]+\\.[a-z]+$", m))])
    error_message = "Set admins to a non-empty list such as [\"user:you@gmail.com\"]."
  }
}
