# Internal domain services: private, scale-to-zero Cloud Run.
module "backend" {
  source   = "../../modules/service"
  for_each = var.backend_services

  name       = each.key
  project_id = var.project_id
  region     = var.region

  env = { APP_ENV = var.environment }

  depends_on = [google_project_service.this]
}

# Public entrypoint for the web app.
module "gateway" {
  source = "../../modules/service"

  name       = "gateway"
  project_id = var.project_id
  region     = var.region
  public     = true

  env = {
    APP_ENV        = var.environment
    UPSTREAM_AUTH  = "google"
    LEADS_URL      = module.backend["leads"].uri
    SCHEDULING_URL = module.backend["scheduling"].uri
    CONTRACTS_URL  = module.backend["contracts"].uri
  }

  depends_on = [google_project_service.this]
}

# Only the gateway's service account may call the internal services. The
# gateway sends a Google ID token in X-Serverless-Authorization (UPSTREAM_AUTH).
resource "google_cloud_run_v2_service_iam_member" "gateway_invokes_backend" {
  for_each = module.backend

  project  = var.project_id
  location = each.value.location
  name     = each.value.name
  role     = "roles/run.invoker"
  member   = "serviceAccount:${module.gateway.service_account_email}"
}
