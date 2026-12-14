# The consultancy's domain and its DNS. Both are shared by dev and prod, so
# the domain is registered in the admin project and its zone lives there
# (decisions.md, 2026-12-13). The owner buys the domain by hand through Cloud
# Domains, choosing this zone (README, "Domain and DNS"); Terraform never
# buys or renews it.
#
# Two zones, about $0.20 a month each (approved by the owner, #533):
# - the domain's zone in the admin project, which holds prod's records;
# - dev.<domain> in the dev project, delegated from it, so the dev root can
#   manage dev's records from develop, without a release.
# This root creates both zones and the delegation; the environment roots add
# their own records. DNSSEC is on for both, and the domain's zone vouches
# for the dev zone with a DS record.

locals {
  domain = "linkandsignal.com"
}

# Cloud Domains, where the owner buys and renews the domain.
resource "google_project_service" "admin_domains" {
  project            = google_project.admin.project_id
  service            = "domains.googleapis.com"
  disable_on_destroy = false
}

resource "google_dns_managed_zone" "domain" {
  project     = google_project.admin.project_id
  name        = replace(local.domain, ".", "-")
  dns_name    = "${local.domain}."
  description = "The consultancy's domain, shared by dev and prod. Prod's records live here; dev's are in the delegated dev zone."

  dnssec_config {
    state = "on"
  }

  depends_on = [google_project_service.admin_project]
}

resource "google_project_service" "dev_dns" {
  project            = google_project.env["dev"].project_id
  service            = "dns.googleapis.com"
  disable_on_destroy = false
}

resource "google_dns_managed_zone" "dev" {
  project     = google_project.env["dev"].project_id
  name        = "dev-${replace(local.domain, ".", "-")}"
  dns_name    = "dev.${local.domain}."
  description = "dev.${local.domain}, delegated from the domain's zone in the admin project. The dev root manages its records."

  dnssec_config {
    state = "on"
  }

  depends_on = [google_project_service.dev_dns]
}

# Hand dev.<domain> to the dev zone.
resource "google_dns_record_set" "dev_delegation" {
  project      = google_project.admin.project_id
  managed_zone = google_dns_managed_zone.domain.name
  name         = google_dns_managed_zone.dev.dns_name
  type         = "NS"
  ttl          = 3600
  rrdatas      = google_dns_managed_zone.dev.name_servers
}

# Vouch for the dev zone's DNSSEC keys, so the chain of trust reaches it.
data "google_dns_keys" "dev" {
  project      = google_project.env["dev"].project_id
  managed_zone = google_dns_managed_zone.dev.name
}

resource "google_dns_record_set" "dev_ds" {
  project      = google_project.admin.project_id
  managed_zone = google_dns_managed_zone.domain.name
  name         = google_dns_managed_zone.dev.dns_name
  type         = "DS"
  ttl          = 3600
  rrdatas      = [for k in data.google_dns_keys.dev.key_signing_keys : k.ds_record if k.is_active]
}
