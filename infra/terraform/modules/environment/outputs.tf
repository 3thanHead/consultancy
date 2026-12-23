output "image_repository" {
  description = "Artifact Registry Docker repo path."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}

output "database_url_secret" {
  description = "The latest version of the DATABASE_URL secret, for a Cloud Run env var's secret reference."
  value       = "${google_secret_manager_secret.database_url.id}/versions/latest"
}

output "deploy_service_account" {
  description = "The account CI deploys as (service_account in google-github-actions/auth)."
  value       = google_service_account.deploy.email
}
