output "image_repository" {
  description = "Artifact Registry Docker repo path."
  value       = module.environment.image_repository
}

output "database_url_secret" {
  description = "The latest version of the DATABASE_URL secret, for a Cloud Run env var's secret reference."
  value       = module.environment.database_url_secret
}

output "deploy_service_account" {
  description = "The account CI deploys as (service_account in google-github-actions/auth)."
  value       = module.environment.deploy_service_account
}

output "site_url" {
  description = "Where dev's public site is. It asks for a Google sign-in."
  value       = google_cloud_run_v2_service.site.uri
}
