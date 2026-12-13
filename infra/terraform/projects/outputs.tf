output "project_ids" {
  description = "Project ID per environment, the admin project and the agents project."
  value       = merge({ admin = google_project.admin.project_id, agents = google_project.agents.project_id }, { for env, p in google_project.env : env => p.project_id })
}

output "terraform_service_accounts" {
  description = "Terraform's service account per root (shared, dev, prod) and the planner (plan)."
  value       = { for k, sa in google_service_account.terraform : k => sa.email }
}
