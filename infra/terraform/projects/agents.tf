# The agents' AI model APIs (the Gemini API today) get a project of their
# own, with no billing account, so its API keys can only ever use free
# tiers: Gemini bills the project a key comes from, and a project with no
# billing gets rate-limit errors (429) instead of charges. The other
# projects can have billing without it reaching Gemini. The agents service
# itself runs in dev and prod, not here: Cloud Run needs billing. Used by
# the agents service (#15, #521, #531).
#
# The key itself is made by hand (README, "Gemini API key"), so its value is
# never in Terraform state or git.

locals {
  agents_project = "consultancy-agents-960073"
  agents_apis = [
    "generativelanguage.googleapis.com", # the Gemini API
    "apikeys.googleapis.com",            # to create the key
  ]
}

resource "google_project" "agents" {
  project_id = local.agents_project
  name       = "Consultancy Agents"
  org_id     = var.org_id
  # No billing_account, on purpose: see the top of this file.
  deletion_policy = "PREVENT"
}

# What the project really has, read on every plan. The precondition below
# fails the plan if someone links a billing account by hand.
data "google_project" "agents" {
  project_id = google_project.agents.project_id
}

resource "google_project_service" "agents" {
  for_each = toset(local.agents_apis)

  project            = google_project.agents.project_id
  service            = each.value
  disable_on_destroy = false

  lifecycle {
    precondition {
      condition     = try(length(data.google_project.agents.billing_account), 0) == 0
      error_message = "${local.agents_project} has a billing account linked, which moves its Gemini API key onto paid rates. Unlink it: gcloud billing projects unlink ${local.agents_project}"
    }
  }
}

# Admins create and rotate the key, and nothing else: no owner or editor.
resource "google_project_iam_member" "admins_agents_keys" {
  for_each = toset(var.admins)

  project = google_project.agents.project_id
  role    = "roles/serviceusage.apiKeysAdmin"
  member  = each.value
}
