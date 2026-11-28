resource "google_project_service" "secretmanager" {
  project            = var.project_id
  service            = "secretmanager.googleapis.com"
  disable_on_destroy = false
}

# DATABASE_URL: the connection string for this environment's Neon database
# (#173). Terraform defines the secret, never its value, so the string stays
# out of state and git. The admins add each value as a new version by hand
# (README, "Database connection strings"); they can add and destroy versions
# but not read them (projects/service_accounts.tf). Services read the latest version
# (the database_url_secret output), so a new version takes effect on their
# next start.
#
# Free tier: 6 active secret versions and 10,000 access operations a month
# across the billing account. One version per environment is 2 of the 6;
# destroy a replaced version after rotating, so old ones don't add up.
resource "google_secret_manager_secret" "database_url" {
  project   = var.project_id
  secret_id = "database-url"

  # One region, the environment's own: billed per version per location.
  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }

  depends_on = [google_project_service.secretmanager]
}
