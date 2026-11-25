# Remote Terraform state for every root (#42), one prefix per root. Created
# once with gcloud before the backend is used, then managed here.

resource "google_project_service" "storage" {
  project            = local.projects.dev.id
  service            = "storage.googleapis.com"
  disable_on_destroy = false
}

import {
  to = google_storage_bucket.tfstate
  # project/bucket, so the import records the project (a bare bucket name
  # leaves it unset, which forces a replacement).
  id = "consultancy-dev-960073/consultancy-dev-960073-tfstate"
}

# Free tier: Standard storage in us-central1 (5 GB). State files are a few KB;
# old versions beyond the newest 10 are deleted.
resource "google_storage_bucket" "tfstate" {
  project                     = local.projects.dev.id
  name                        = "consultancy-dev-960073-tfstate"
  location                    = "US-CENTRAL1"
  storage_class               = "STANDARD"
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      num_newer_versions = 10
      with_state         = "ARCHIVED"
    }
    action {
      type = "Delete"
    }
  }

  lifecycle {
    prevent_destroy = true
  }

  depends_on = [google_project_service.storage]
}
