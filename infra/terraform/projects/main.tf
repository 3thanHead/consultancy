# One GCP project per environment: dev and prod. There is no staging for now.
# Projects cost nothing; the free tier is shared across the billing account.
locals {
  projects = {
    dev  = { id = "consultancy-dev-960073", name = "Consultancy Dev" }
    prod = { id = "consultancy-prod-960073", name = "Consultancy Prod" }
  }
}

# The dev project was created in the console before Terraform managed it.
import {
  to = google_project.env["dev"]
  id = "consultancy-dev-960073"
}

resource "google_project" "env" {
  for_each = local.projects

  project_id      = each.value.id
  name            = each.value.name
  org_id          = var.org_id
  billing_account = var.billing_account
  deletion_policy = "PREVENT"
}
