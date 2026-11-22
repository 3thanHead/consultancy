output "project_ids" {
  description = "Project ID per environment."
  value       = { for env, p in google_project.env : env => p.project_id }
}
