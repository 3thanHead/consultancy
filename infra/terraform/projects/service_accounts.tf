# Terraform runs as one service account per root, plus a read-only planner,
# all in the admin project. No keys are created (the org blocks service
# account key creation). Each one can be used only from the branch that
# applies its root (github_actions.tf):
# - terraform-shared applies this root, from main;
# - terraform-dev applies environments/dev, from develop;
# - terraform-prod applies environments/prod, from main;
# - terraform-plan plans every root: on pull requests, in drift checks, and
#   for the people in var.admins (set in terraform.tfvars, so no email is
#   committed). It's the only account people can impersonate, so applies
#   happen only in CI.

locals {
  terraform_accounts = {
    shared = "Applies the projects root, from main only. No keys."
    dev    = "Applies environments/dev, from develop only. No keys."
    prod   = "Applies environments/prod, from main only. No keys."
    plan   = "Plans every root, read-only. Used by pull requests, drift checks and admins. No keys."
  }

  all_projects = merge(
    { admin = google_project.admin.project_id },
    { for env, p in google_project.env : env => p.project_id },
    { agents = google_project.agents.project_id },
  )

  # Project roles per account, keyed "account/project/role".
  terraform_project_roles = merge(
    # shared creates and manages the projects themselves, and everything in
    # the admin project (service accounts, GitHub sign-in, state).
    { for p, id in local.all_projects : "shared/${p}/roles/owner" => { account = "shared", project = id, role = "roles/owner" } },
    # Each environment's account manages only its own project.
    { for env, p in google_project.env : "${env}/${env}/roles/owner" => { account = env, project = p.project_id, role = "roles/owner" } },
    # The planner reads every project: resources, IAM policies, GitHub
    # sign-in and the state bucket's settings.
    {
      for pair in setproduct(keys(local.all_projects), ["roles/viewer", "roles/iam.securityReviewer"]) :
      "plan/${pair[0]}/${pair[1]}" => { account = "plan", project = local.all_projects[pair[0]], role = pair[1] }
    },
    {
      for role in ["roles/iam.workloadIdentityPoolViewer", "roles/storage.bucketViewer"] :
      "plan/admin/${role}" => { account = "plan", project = google_project.admin.project_id, role = role }
    },
    # Their calls are quota-checked against the admin project (admin.tf).
    {
      for a in ["dev", "prod", "plan"] :
      "${a}/admin/roles/serviceusage.serviceUsageConsumer" => { account = a, project = google_project.admin.project_id, role = "roles/serviceusage.serviceUsageConsumer" }
    },
  )

  # Billing account roles per account.
  terraform_billing_roles = {
    # Link projects to the billing account, and manage the budget.
    "shared/roles/billing.user"         = { account = "shared", role = "roles/billing.user" }
    "shared/roles/billing.costsManager" = { account = "shared", role = "roles/billing.costsManager" }
    # Read the budget and the projects' billing links.
    "plan/roles/billing.viewer" = { account = "plan", role = "roles/billing.viewer" }
  }
}

resource "google_service_account" "terraform" {
  for_each = local.terraform_accounts

  project      = google_project.admin.project_id
  account_id   = "terraform-${each.key}"
  display_name = "Terraform (${each.key})"
  description  = each.value

  depends_on = [google_project_service.admin_project]
}

resource "google_project_iam_member" "terraform" {
  for_each = local.terraform_project_roles

  project = each.value.project
  role    = each.value.role
  member  = google_service_account.terraform[each.value.account].member
}

resource "google_billing_account_iam_member" "terraform" {
  for_each = local.terraform_billing_roles

  billing_account_id = var.billing_account
  role               = each.value.role
  member             = google_service_account.terraform[each.value.account].member
}

# People in var.admins can impersonate only the planner. That list is the
# only way people get infrastructure access: add or remove admins there.
resource "google_service_account_iam_member" "admins" {
  for_each = toset(var.admins)

  service_account_id = google_service_account.terraform["plan"].name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = each.value
}

# make auth sets the admin project as their quota project.
resource "google_project_iam_member" "admins_quota" {
  for_each = toset(var.admins)

  project = google_project.admin.project_id
  role    = "roles/serviceusage.serviceUsageConsumer"
  member  = each.value
}

# Admins set each environment's DATABASE_URL secret (modules/environment,
# secrets.tf): they can add, disable and destroy versions (to rotate the value
# and keep within the free tier) but not read them, so a connection string is
# written once and only the services read it. Granted on the projects here
# because the admins list lives in this root.
resource "google_project_iam_member" "admins_secret_versions" {
  for_each = {
    for pair in setproduct(var.admins, keys(google_project.env)) :
    "${pair[0]}/${pair[1]}" => { member = pair[0], project = google_project.env[pair[1]].project_id }
  }

  project = each.value.project
  role    = "roles/secretmanager.secretVersionManager"
  member  = each.value.member
}

# terraform-shared creates environment projects with
# roles/resourcemanager.projectCreator on the org. That grant is made once by
# hand (README, one-time setup), not here: managing it needs read access to the
# whole org IAM policy, which no service account has. This block drops it from
# state without revoking it.
removed {
  from = google_organization_iam_member.terraform_project_creator

  lifecycle {
    destroy = false
  }
}
