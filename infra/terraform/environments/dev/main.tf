# Everything an environment has lives in modules/environment, so dev and prod
# stay the same shape. Applied from develop by CI.
module "environment" {
  source = "../../modules/environment"

  project_id    = var.project_id
  region        = var.region
  deploy_branch = "develop"
}

# The registry was created before the module existed.
moved {
  from = google_project_service.artifactregistry
  to   = module.environment.google_project_service.artifactregistry
}

moved {
  from = google_artifact_registry_repository.images
  to   = module.environment.google_artifact_registry_repository.images
}
