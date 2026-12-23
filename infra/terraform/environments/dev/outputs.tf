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
