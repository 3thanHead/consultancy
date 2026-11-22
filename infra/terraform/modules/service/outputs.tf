output "name" {
  description = "Cloud Run service name."
  value       = google_cloud_run_v2_service.this.name
}

output "location" {
  description = "Cloud Run service region."
  value       = google_cloud_run_v2_service.this.location
}

output "uri" {
  description = "Cloud Run service URL."
  value       = google_cloud_run_v2_service.this.uri
}

output "service_account_email" {
  description = "Runtime service account email."
  value       = google_service_account.this.email
}
