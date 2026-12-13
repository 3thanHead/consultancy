output "project_ids" {
  description = "Project ID per environment, the admin project and the agents project."
  value       = merge({ admin = google_project.admin.project_id, agents = google_project.agents.project_id }, { for env, p in google_project.env : env => p.project_id })
}

output "terraform_service_accounts" {
  description = "Terraform's service account per root (shared, dev, prod) and the planner (plan)."
  value       = { for k, sa in google_service_account.terraform : k => sa.email }
}

output "domain_name_servers" {
  description = "The domain's name servers: Cloud Domains sets them when it uses the zone, and `dig NS` should show them."
  value       = google_dns_managed_zone.domain.name_servers
}

output "dev_dns_zone" {
  description = "The dev zone's name and project, for the dev root's records."
  value       = { name = google_dns_managed_zone.dev.name, project = google_dns_managed_zone.dev.project, dns_name = google_dns_managed_zone.dev.dns_name }
}
