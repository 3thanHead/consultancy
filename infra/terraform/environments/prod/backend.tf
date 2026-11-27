terraform {
  backend "gcs" {
    bucket = "consultancy-admin-960073-tfstate"
    prefix = "environments/prod"
  }
}
