output "gateway_url" {
  description = "Public gateway URL."
  value       = module.gateway.uri
}

output "backend_urls" {
  description = "Internal service URLs."
  value       = { for name, svc in module.backend : name => svc.uri }
}

output "image_repository" {
  description = "Artifact Registry Docker repo path."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}
