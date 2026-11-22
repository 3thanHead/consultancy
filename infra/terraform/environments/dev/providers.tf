provider "google" {
  project = var.project_id
  region  = var.region

  default_labels = {
    project     = "auto-consultant"
    environment = var.environment
    managed-by  = "terraform"
  }
}
