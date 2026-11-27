# Terraform runs as this service account. The people in var.admins (set in
# terraform.tfvars, so no email is committed) impersonate it with their own
# gcloud login (roles/iam.serviceAccountTokenCreator). That list is the only
# way people get infrastructure write access: add or remove admins there.
# No keys are created (the org blocks service account key creation).
#
# It lives in the dev project for now. Move it to a separate admin project
# before prod holds client data, so a dev compromise can't reach prod.

locals {
  # Calls made as the service account are billed and quota-checked against
  # its own project, so these APIs must be on there.
  admin_apis = [
    "cloudbilling.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "sts.googleapis.com",
  ]
}

resource "google_project_service" "admin" {
  for_each = toset(local.admin_apis)

  project            = local.projects.dev.id
  service            = each.value
  disable_on_destroy = false
}

resource "google_service_account" "terraform" {
  project      = local.projects.dev.id
  account_id   = "terraform"
  display_name = "Terraform"
  description  = "Runs Terraform. Impersonated by admins; no keys."

  depends_on = [google_project_service.admin]
}

resource "google_service_account_iam_member" "admins" {
  for_each = toset(var.admins)

  service_account_id = google_service_account.terraform.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = each.value
}

# Manage everything inside each environment's project.
resource "google_project_iam_member" "terraform_owner" {
  for_each = google_project.env

  project = each.value.project_id
  role    = "roles/owner"
  member  = google_service_account.terraform.member
}

# The service account creates environment projects with
# roles/resourcemanager.projectCreator on the org. That grant is made once by
# hand (README, one-time setup), not here: managing it needs read access to the
# whole org IAM policy, which the service account deliberately lacks. This
# block drops it from state without revoking it.
removed {
  from = google_organization_iam_member.terraform_project_creator

  lifecycle {
    destroy = false
  }
}

# Link projects to the billing account, and manage the budget.
resource "google_billing_account_iam_member" "terraform" {
  for_each = toset(["roles/billing.user", "roles/billing.costsManager"])

  billing_account_id = var.billing_account
  role               = each.value
  member             = google_service_account.terraform.member
}
