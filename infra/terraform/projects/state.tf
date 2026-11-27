# Remote Terraform state for every root, one prefix per root. The owner
# creates the bucket by hand in the one-time setup (Terraform needs it before
# it can run); it's imported and managed here.

import {
  to = google_storage_bucket.state
  # project/bucket, so the import records the project (a bare bucket name
  # leaves it unset, which forces a replacement).
  id = "consultancy-admin-960073/consultancy-admin-960073-tfstate"
}

# Free tier: Standard storage in us-central1 (5 GB). State files are a few KB;
# old versions beyond the newest 10 are deleted.
resource "google_storage_bucket" "state" {
  project                     = google_project.admin.project_id
  name                        = "${google_project.admin.project_id}-tfstate"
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

  depends_on = [google_project_service.admin_project]
}

locals {
  # The state prefix each environment's account may write. terraform-shared
  # writes projects/ as owner of the admin project.
  state_prefixes = {
    dev  = "environments/dev"
    prod = "environments/prod"
  }
}

# Each environment's account reads and writes (and locks) only its own
# prefix. Object permissions are checked against the object's name, so the
# prefix condition holds for them. Keep the bucket-level match out of this
# grant: objectAdmin also has permissions checked against the bucket (such as
# multipart uploads), which would let it write any prefix.
resource "google_storage_bucket_iam_member" "state_writer" {
  for_each = local.state_prefixes

  bucket = google_storage_bucket.state.name
  role   = "roles/storage.objectAdmin"
  member = google_service_account.terraform[each.key].member

  condition {
    title       = "Only ${each.value}/"
    description = "State objects under ${each.value}/ only."
    expression  = "resource.name.startsWith(\"projects/_/buckets/${google_storage_bucket.state.name}/objects/${each.value}/\")"
  }
}

# Terraform lists objects to find workspaces, and listing is checked against
# the bucket. At bucket level objectViewer allows only that: reading an
# object is checked against the object, which this condition doesn't match.
resource "google_storage_bucket_iam_member" "state_lister" {
  for_each = local.state_prefixes

  bucket = google_storage_bucket.state.name
  role   = "roles/storage.objectViewer"
  member = google_service_account.terraform[each.key].member

  condition {
    title       = "List only"
    description = "Bucket-level checks only (listing objects); no object reads."
    expression  = "resource.type == \"storage.googleapis.com/Bucket\""
  }
}

# The planner reads every root's state. It doesn't lock: plans run with
# -lock=false.
resource "google_storage_bucket_iam_member" "state_reader" {
  bucket = google_storage_bucket.state.name
  role   = "roles/storage.objectViewer"
  member = google_service_account.terraform["plan"].member
}

# The old bucket in the dev project, from before the admin project. Its state
# is copied to the new bucket in the one-time setup, then the owner deletes it
# by hand (README). Drop this block once that's done.
removed {
  from = google_storage_bucket.tfstate

  lifecycle {
    destroy = false
  }
}
