# Who Terraform runs as comes from GOOGLE_IMPERSONATE_SERVICE_ACCOUNT, which
# both the providers and the gcs backend read: CI sets it per root and mode
# (.github/scripts/terraform.sh), and make sets it to the planner for people
# (make auth). Unset, Terraform uses your own gcloud login, as in the
# one-time setup.
provider "google" {}

# The Budget API needs a quota project.
provider "google" {
  alias                 = "billing"
  user_project_override = true
  billing_project       = local.admin_project
}
