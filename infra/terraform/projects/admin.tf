# The admin project holds what the consultancy runs once and shares between
# dev and prod: what Terraform runs on (its service accounts, GitHub's
# sign-in and the state bucket), and shared operations such as the domain
# and its DNS. What runs per environment (services, databases, secrets)
# stays in dev and prod. Projects cost nothing.
#
# The owner creates it by hand in the one-time setup (README), because the
# state bucket in it has to exist before Terraform can run; it's imported here.

locals {
  admin_project = "consultancy-admin-960073"

  # Calls made as a service account are quota-checked against its own project
  # (this one), so the APIs Terraform calls must be enabled here.
  admin_apis = [
    "billingbudgets.googleapis.com",
    "cloudbilling.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "dns.googleapis.com", # also hosts the domain's zone (dns.tf)
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "serviceusage.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ]
}

import {
  to = google_project.admin
  id = "consultancy-admin-960073"
}

resource "google_project" "admin" {
  project_id      = local.admin_project
  name            = "Consultancy Admin"
  org_id          = var.org_id
  billing_account = var.billing_account
  deletion_policy = "PREVENT"
}

resource "google_project_service" "admin_project" {
  for_each = toset(local.admin_apis)

  project            = google_project.admin.project_id
  service            = each.value
  disable_on_destroy = false
}

# These APIs were enabled on the dev project while it held the shared pieces.
# Stop managing them there without disabling them. Drop these blocks once the
# move to the admin project has been applied.
removed {
  from = google_project_service.admin

  lifecycle {
    destroy = false
  }
}

removed {
  from = google_project_service.billingbudgets

  lifecycle {
    destroy = false
  }
}

removed {
  from = google_project_service.storage

  lifecycle {
    destroy = false
  }
}
