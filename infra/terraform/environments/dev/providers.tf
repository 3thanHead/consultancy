provider "google" {
  project = var.project_id
  region  = var.region

  # Runs as GOOGLE_IMPERSONATE_SERVICE_ACCOUNT: terraform-dev in CI applies,
  # terraform-plan otherwise (see infra/terraform/projects/providers.tf).
}

# Only for google_project_service_identity, which the main provider lacks.
provider "google-beta" {
  project = var.project_id
  region  = var.region
}
