# Budget alert guardrail. Budgets are free. They email billing admins at the
# thresholds below but DO NOT stop spending.
data "google_project" "this" {
  project_id = var.project_id
}

resource "google_billing_budget" "guardrail" {
  count = var.billing_account_id == null ? 0 : 1

  billing_account = var.billing_account_id
  display_name    = "${var.project_id} free-tier guardrail"

  budget_filter {
    projects = ["projects/${data.google_project.this.number}"]
  }

  amount {
    specified_amount {
      currency_code = "USD"
      units         = tostring(var.budget_amount_usd)
    }
  }

  threshold_rules {
    threshold_percent = 0.01 # any spend at all
  }
  threshold_rules {
    threshold_percent = 0.5
  }
  threshold_rules {
    threshold_percent = 1.0
  }

  depends_on = [google_project_service.this]
}
