# The public site as dev runs it: one Cloud Run service that only the people in
# var.dev_users can open, by signing in with Google (IAP, straight on Cloud
# Run: no load balancer, no cost). It lives in this root, not in
# modules/environment, because prod has no site until the owner approves the
# launch, and prod's is planned on Firebase Hosting (decisions.md, 2026-12-26).
#
# The gateway runs beside the site in the same instance and is reached on
# localhost, so it has no address of its own to protect.
#
# Terraform owns the service's settings; the Images workflow rolls out each
# merge's images (.github/workflows/images.yml).

resource "google_project_service" "run" {
  service            = "run.googleapis.com"
  disable_on_destroy = false
}

resource "google_project_service" "iap" {
  service            = "iap.googleapis.com"
  disable_on_destroy = false
}

# What the site and its gateway run as. It has no roles yet: nothing they do
# needs one.
resource "google_service_account" "site" {
  account_id   = "public-site"
  display_name = "Public site"
  description  = "Runs the public site and the gateway beside it on Cloud Run. No keys."
}

# Lets CI roll out revisions that run as this account.
resource "google_service_account_iam_member" "site_deploy" {
  service_account_id = google_service_account.site.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:${module.environment.deploy_service_account}"
}

# The newest image of each, for creating the service. After that CI sets them,
# and Terraform ignores the difference.
data "google_artifact_registry_docker_image" "site" {
  for_each = toset(["site", "gateway"])

  location      = var.region
  repository_id = "consultancy"
  image_name    = each.key
}

resource "google_cloud_run_v2_service" "site" {
  name     = "site"
  location = var.region
  ingress  = "INGRESS_TRAFFIC_ALL"

  # Nobody gets past Google's sign-in without the role below.
  iap_enabled = true

  # It keeps no data, so it can be recreated. CI still refuses to delete it.
  deletion_protection = false

  # Free tier: nothing runs while nobody visits, and never more than one copy.
  scaling {
    min_instance_count = 0
    max_instance_count = 1
  }

  template {
    service_account = google_service_account.site.email

    containers {
      name       = "site"
      image      = data.google_artifact_registry_docker_image.site["site"].self_link
      depends_on = ["gateway"]

      ports {
        container_port = 80
      }
      env {
        name  = "GATEWAY_URL"
        value = "http://localhost:8080"
      }
      resources {
        limits            = { cpu = "1", memory = "256Mi" }
        cpu_idle          = true
        startup_cpu_boost = false
      }
    }

    containers {
      name  = "gateway"
      image = data.google_artifact_registry_docker_image.site["gateway"].self_link

      env {
        name  = "APP_ENV"
        value = "dev"
      }
      # Refuses the staff routes until the gateway can check who signed in
      # through IAP (#27).
      env {
        name  = "STAFF_AUTH"
        value = "off"
      }
      resources {
        limits            = { cpu = "1", memory = "256Mi" }
        cpu_idle          = true
        startup_cpu_boost = false
      }
      startup_probe {
        period_seconds    = 1
        failure_threshold = 30
        http_get {
          path = "/readyz"
          port = 8080
        }
      }
    }
  }

  lifecycle {
    ignore_changes = [
      client,
      client_version,
      template[0].containers[0].image,
      template[0].containers[1].image,
    ]
  }

  depends_on = [google_project_service.run, google_project_service.iap]
}

# Google's own account for IAP, which passes signed-in visitors to the service.
# Only the beta provider can ask for it.
resource "google_project_service_identity" "iap" {
  provider = google-beta
  service  = "iap.googleapis.com"

  depends_on = [google_project_service.iap]
}

resource "google_cloud_run_v2_service_iam_member" "site_iap" {
  name     = google_cloud_run_v2_service.site.name
  location = google_cloud_run_v2_service.site.location
  role     = "roles/run.invoker"
  member   = google_project_service_identity.iap.member
}

resource "google_iap_web_cloud_run_service_iam_member" "site_users" {
  for_each = toset(var.dev_users)

  cloud_run_service_name = google_cloud_run_v2_service.site.name
  location               = google_cloud_run_v2_service.site.location
  role                   = "roles/iap.httpsResourceAccessor"
  member                 = each.key
}
