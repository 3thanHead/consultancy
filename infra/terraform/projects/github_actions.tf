# GitHub Actions signs in to GCP with Workload Identity Federation (no keys)
# and impersonates the Terraform service account, like a person does. The
# Terraform workflow plans on pull requests and develop, and applies on merge to main.
#
# Only workflows in this repository can use it. Anyone who can push a branch
# here can therefore run Terraform as the service account; split out a
# read-only plan account if more people get push access.

locals {
  github_repo = "3thanHead/auto-consultant"
  # Every workflow run in this repository.
  github_principal = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.repository/${local.github_repo}"
}

resource "google_iam_workload_identity_pool" "github" {
  project                   = local.projects.dev.id
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"

  depends_on = [google_project_service.admin]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  project                            = local.projects.dev.id
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github"
  display_name                       = "GitHub"

  attribute_mapping = {
    "google.subject"       = "assertion.sub"
    "attribute.repository" = "assertion.repository"
    "attribute.ref"        = "assertion.ref"
  }
  attribute_condition = "assertion.repository == \"${local.github_repo}\""

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
}

resource "google_service_account_iam_member" "github_actions" {
  service_account_id = google_service_account.terraform.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = local.github_principal
}

# The gcs backend signs in as the GitHub identity itself (it doesn't
# impersonate), so it needs direct access to the state objects.
resource "google_storage_bucket_iam_member" "github_actions_state" {
  bucket = google_storage_bucket.tfstate.name
  role   = "roles/storage.objectAdmin"
  member = local.github_principal
}

output "github_workload_identity_provider" {
  description = "Value for the GCP_WORKLOAD_IDENTITY_PROVIDER repository variable."
  value       = google_iam_workload_identity_pool_provider.github.name
}
