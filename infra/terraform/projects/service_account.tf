# Terraform runs as this service account. People impersonate it with their own
# gcloud login (roles/iam.serviceAccountTokenCreator); no keys are created
# (the org blocks service account key creation).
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

resource "google_service_account_iam_member" "impersonators" {
  for_each = toset(var.impersonators)

  service_account_id = google_service_account.terraform.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = each.value
}

# Manage everything inside the dev project, which was created by hand. The
# service account creates every other project, which makes it their owner.
resource "google_project_iam_member" "terraform_owner_dev" {
  project = local.projects.dev.id
  role    = "roles/owner"
  member  = google_service_account.terraform.member
}

# Create new environment projects in the org.
resource "google_organization_iam_member" "terraform_project_creator" {
  org_id = var.org_id
  role   = "roles/resourcemanager.projectCreator"
  member = google_service_account.terraform.member
}

# Link projects to the billing account, and manage the budget.
resource "google_billing_account_iam_member" "terraform" {
  for_each = toset(["roles/billing.user", "roles/billing.costsManager"])

  billing_account_id = var.billing_account
  role               = each.value
  member             = google_service_account.terraform.member
}
