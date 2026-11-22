provider "google" {
  project = var.project_id
  region  = var.region

  # Created in infra/terraform/projects; impersonated with your gcloud login.
  impersonate_service_account = "terraform@auto-consultant-515504.iam.gserviceaccount.com"
}
