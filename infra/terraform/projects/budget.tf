# Spending alerts for the whole billing account (every project on it).
# Budgets only alert; they don't stop charges. Alerts email the billing
# account's admins.

# The Budget API needs a quota project when called with user credentials.
resource "google_project_service" "billingbudgets" {
  project            = local.projects.dev.id
  service            = "billingbudgets.googleapis.com"
  disable_on_destroy = false
}

provider "google" {
  alias                 = "billing"
  user_project_override = true
  billing_project       = local.projects.dev.id
}

resource "google_billing_budget" "account" {
  provider        = google.billing
  billing_account = var.billing_account
  display_name    = "Monthly spend alert"

  amount {
    specified_amount {
      currency_code = "USD"
      units         = "1" # whole units only
    }
  }

  # Alert on gross cost so free-trial credits can't hide real charges.
  budget_filter {
    credit_types_treatment = "EXCLUDE_ALL_CREDITS"
  }

  threshold_rules {
    threshold_percent = 0.5
  }
  threshold_rules {
    threshold_percent = 0.9
  }
  threshold_rules {
    threshold_percent = 1.0
  }

  depends_on = [google_project_service.billingbudgets]
}
