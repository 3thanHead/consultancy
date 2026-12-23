# Everything an environment has lives in modules/environment, so dev and prod
# stay the same shape. Applied from main by CI.
module "environment" {
  source = "../../modules/environment"

  project_id    = var.project_id
  region        = var.region
  deploy_branch = "main"
}
