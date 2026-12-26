resource "google_project_service" "artifactregistry" {
  project            = var.project_id
  service            = "artifactregistry.googleapis.com"
  disable_on_destroy = false
}

# Docker images for every service and web app, pushed by the Images workflow.
# The 0.5 GB free storage is shared by every environment on the billing
# account, so the cleanup policies keep the 3 most recent versions of each
# image and delete the rest after a day. Builds are reproducible
# (.github/scripts/images.sh), so an app that didn't change adds no version.
resource "google_artifact_registry_repository" "images" {
  project       = var.project_id
  location      = var.region
  repository_id = "consultancy"
  format        = "DOCKER"

  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 3
    }
  }

  cleanup_policies {
    id     = "delete-old"
    action = "DELETE"
    condition {
      tag_state  = "ANY"
      older_than = "86400s" # 1 day
    }
  }

  depends_on = [google_project_service.artifactregistry]
}
