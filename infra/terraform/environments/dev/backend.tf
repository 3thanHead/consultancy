terraform {
  backend "gcs" {
    bucket = "auto-consultant-515504-tfstate"
    prefix = "environments/dev"
  }
}
