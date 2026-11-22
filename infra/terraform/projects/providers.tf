locals {
  terraform_sa = "terraform@${local.projects.dev.id}.iam.gserviceaccount.com"
}

provider "google" {
  impersonate_service_account = var.impersonate ? local.terraform_sa : null
}

# The Budget API needs a quota project when called with user credentials.
provider "google" {
  alias                       = "billing"
  impersonate_service_account = var.impersonate ? local.terraform_sa : null
  user_project_override       = true
  billing_project             = local.projects.dev.id
}
