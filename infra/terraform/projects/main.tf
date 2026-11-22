# One GCP project per environment. Staging is added when it is needed (#43).
# Projects cost nothing; the free tier is shared across the billing account.
locals {
  projects = {
    dev  = { id = "auto-consultant-515504", name = "Auto Consultant Dev" }
    prod = { id = "auto-consultant-prod", name = "Auto Consultant Prod" }
  }
}

provider "google" {}

# The dev project was created in the console before Terraform managed it.
import {
  to = google_project.env["dev"]
  id = "auto-consultant-515504"
}

resource "google_project" "env" {
  for_each = local.projects

  project_id      = each.value.id
  name            = each.value.name
  org_id          = var.org_id
  billing_account = var.billing_account
  deletion_policy = "PREVENT"
}
