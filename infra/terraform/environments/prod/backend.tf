terraform {
  backend "gcs" {
    bucket = "consultancy-dev-960073-tfstate"
    prefix = "environments/prod"
  }
}
