variable "project_id" {
  description = "GCP project ID of this environment (see infra/terraform/projects/main.tf)."
  type        = string
}

variable "region" {
  description = "GCP region. Must be a free-tier region."
  type        = string

  validation {
    condition     = contains(["us-central1", "us-east1", "us-west1"], var.region)
    error_message = "Use a free-tier region (us-central1, us-east1, us-west1). Other regions need cost approval."
  }
}

variable "github_pool" {
  description = "Resource name of the GitHub Actions Workload Identity Federation pool in the admin project (projects/github_actions.tf)."
  type        = string
  default     = "projects/435054246564/locations/global/workloadIdentityPools/github"
}

variable "deploy_branch" {
  description = "The only branch whose GitHub Actions runs can use this environment's deploy account."
  type        = string

  validation {
    condition     = contains(["develop", "main"], var.deploy_branch)
    error_message = "Deploys run only from develop (dev) or main (prod)."
  }
}
