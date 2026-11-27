# GitHub Actions signs in to GCP with Workload Identity Federation (no keys)
# and impersonates a Terraform service account, like a person does. Only
# workflows in this repository can sign in, and each account is tied to the
# branch that applies its root. A pull request's ref is refs/pull/N/merge, so
# pull requests only ever get the read-only planner.

locals {
  github_repo = "3thanHead/consultancy"
  github_pool = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}"

  # Who may impersonate each account (service_accounts.tf).
  github_principals = {
    shared = "${local.github_pool}/attribute.ref/refs/heads/main"
    dev    = "${local.github_pool}/attribute.ref/refs/heads/develop"
    prod   = "${local.github_pool}/attribute.ref/refs/heads/main"
    plan   = "${local.github_pool}/attribute.repository/${local.github_repo}"
  }
}

resource "google_iam_workload_identity_pool" "github" {
  project                   = google_project.admin.project_id
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"

  depends_on = [google_project_service.admin_project]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  project                            = google_project.admin.project_id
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

resource "google_service_account_iam_member" "github" {
  for_each = local.github_principals

  service_account_id = google_service_account.terraform[each.key].name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = each.value
}

output "github_workload_identity_provider" {
  description = "Value for the GCP_WORKLOAD_IDENTITY_PROVIDER repository variable."
  value       = google_iam_workload_identity_pool_provider.github.name
}
