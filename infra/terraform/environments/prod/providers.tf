provider "google" {
  project = var.project_id
  region  = var.region

  # Runs as GOOGLE_IMPERSONATE_SERVICE_ACCOUNT: terraform-prod in CI applies,
  # terraform-plan otherwise (see infra/terraform/projects/providers.tf).
}
