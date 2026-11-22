variable "org_id" {
  description = "Organization that owns the projects."
  type        = string
}

variable "billing_account" {
  description = "Billing account the projects are linked to (XXXXXX-XXXXXX-XXXXXX)."
  type        = string
}
