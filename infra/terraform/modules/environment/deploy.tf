# CI's deploy account for this environment: pushes images to the registry and
# rolls out Cloud Run revisions. It lives in the environment's own project, so
# dev gets it on a merge to develop (decisions.md, 2026-12-22). No keys (the
# org blocks key creation): GitHub Actions signs in through the Workload
# Identity Federation pool in the admin project (projects/github_actions.tf),
# which only this repo can use, and only runs on var.deploy_branch can act as
# this account. Terraform itself still runs as the terraform-* accounts.

resource "google_project_service" "iam" {
  project            = var.project_id
  service            = "iam.googleapis.com"
  disable_on_destroy = false
}

# GitHub Actions gets the deploy account's short-lived token from this API.
resource "google_project_service" "iamcredentials" {
  project            = var.project_id
  service            = "iamcredentials.googleapis.com"
  disable_on_destroy = false
}

resource "google_service_account" "deploy" {
  project      = var.project_id
  account_id   = "deploy"
  display_name = "CI deploy"
  description  = "Pushes images and deploys Cloud Run from GitHub Actions on ${var.deploy_branch} only. No keys."

  depends_on = [google_project_service.iam]
}

resource "google_service_account_iam_member" "deploy_github" {
  service_account_id = google_service_account.deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${var.github_pool}/attribute.ref/refs/heads/${var.deploy_branch}"
}

# Push and tag images in this environment's repo only, not every repo in the project.
resource "google_artifact_registry_repository_iam_member" "deploy_writer" {
  project    = var.project_id
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.deploy.member
}

# Deploy new revisions of this project's Cloud Run services. Running a revision
# as a service's own account also needs roles/iam.serviceAccountUser on that
# account, granted per service when the services are added (#47).
resource "google_project_iam_member" "deploy_run" {
  project = var.project_id
  role    = "roles/run.developer"
  member  = google_service_account.deploy.member
}
