# Remote state in GCS (5 GB-months free in us-central1/us-east1/us-west1).
# Create the bucket once, then uncomment and run `make tf-init`:
#   gcloud storage buckets create gs://<project-id>-tfstate --location=us-central1 \
#     --uniform-bucket-level-access --public-access-prevention
#
# terraform {
#   backend "gcs" {
#     bucket = "<project-id>-tfstate"
#     prefix = "dev"
#   }
# }
