---
name: infra
description: Add or change Google Cloud infrastructure in infra/terraform. Free-tier resources come first, and anything that can cost money needs the user's explicit approval. Use for any Terraform, GCP, gcloud, deployment, database, storage, networking or hosting work.
---

# Infrastructure (GCP, free tier first)

The project runs on **Google Cloud's free tier**. Treat cost as a hard constraint.

## Non-negotiable rules

1. **Free tier first.** For every resource, pick the free-tier option from the table below. If no free option exists, look for a free alternative (a different GCP service, scale-to-zero, a smaller size, or an external free service) before proposing anything paid.
2. **Anything that costs money needs permission first.** Stop and ask with AskUserQuestion _before_ writing the Terraform or running a command if any of these is true:
   - the resource is not on the free list below;
   - its configuration exceeds a free limit (size, region, instance count, min instances, storage);
   - realistic usage could exceed a free quota (state the usage assumption);
   - you are unsure whether it is free.

   The question must include the resource, why it is needed, the estimated monthly cost (with a link to the pricing page), and the free alternative you considered. "Not now" must be one of the options. A yes covers only that resource at that size. It does not carry over to later changes.

   CI backs this up: the Cost check (`.github/workflows/cost-check.yml`) estimates each PR's cost, and fails on "May cost money" until the owner adds the `cost approved` label. Asking first still applies; the check catches what slips through. Never add or re-add that label yourself.

3. **CI applies on merge; you don't apply.** The Terraform workflow (`.github/workflows/terraform.yml`) plans every PR that touches `infra/terraform/`. Each root applies from one branch only: a merge to `develop` applies `environments/dev`, and a merge to `main` applies the shared `projects` root and `environments/prod`. Every other run plans. Each root is its own CI job, with its own check, job summary and PR comment (`.github/scripts/terraform.sh`). Each apply runs the exact plan it prints, and refuses a plan that deletes or replaces anything unless the workflow is run by hand with **allow_destroy** ticked. A weekly scheduled run fails if any root has drifted from its code (`main` for `projects` and prod, `develop` for dev). `main` never applies dev, because it lags `develop` and would roll dev back. Merging is the owner's approval: into `develop` for dev, and the release PR (`develop` → `main`) for the shared root. So each infrastructure PR must show its plan and estimated cost before it's reviewed, and the release PR must list the infrastructure changes it will apply. Don't run `terraform apply` locally, except the one-time setup in the README, and that only with the owner's go-ahead. Never apply from a feature branch, even with `-target`.
4. **Never apply without approval.** `terraform plan` and `make tf-plan` are fine. `terraform apply`/`destroy`, `make tf-apply`, and any `gcloud` command that creates, deploys, updates or deletes resources always need the user's go-ahead. `.claude/settings.json` forces a permission prompt for these; don't work around it (for example by wrapping the command in a script).
5. **Free limits change.** Before relying on a limit, check https://cloud.google.com/free/docs/free-cloud-features. If it differs from this file, tell the user and update this file.
6. **Local first.** Every GCP dependency needs a local default: an env-selected implementation or emulator, with the GCP setting supplied only by Terraform. `make dev` must keep working with no GCP access. See "Local-first rule" in `CLAUDE.md`.
7. **Minimal, no placeholders.** Add a resource only when something real uses it. No sample images, commented-out blocks, disabled `count = 0` stubs, or modules for a single use.
8. **Keep the guardrails** unless the user approves removing them: the free-region validation and the Artifact Registry cleanup policies.
9. **When Cloud Run is added** (once CI pushes real images): `min_instance_count = 0`, `cpu_idle = true`, `max_instance_count` of 1 or 2, a dedicated service account per service, and only the gateway public. The internal services grant `roles/run.invoker` to the gateway's service account, and the gateway runs with `UPSTREAM_AUTH=google`.

## Free-tier catalog (verify against the link above)

| Need                                          | Use                                    | Free limit (per billing account, per month)                     | Notes                                                 |
| --------------------------------------------- | -------------------------------------- | --------------------------------------------------------------- | ----------------------------------------------------- |
| Run services                                  | **Cloud Run** (request-based billing)  | 2M requests, 180k vCPU-s, 360k GiB-s, 1 GB North America egress | min instances 0, `cpu_idle = true`, cap max instances |
| Scheduled jobs                                | Cloud Scheduler + Cloud Run            | 3 jobs                                                          |                                                       |
| Container images                              | **Artifact Registry**                  | 0.5 GB storage                                                  | Keep cleanup policies on                              |
| Object/file storage, TF state                 | **Cloud Storage** (Standard, regional) | 5 GB in us-central1/us-east1/us-west1                           | Other regions/classes cost money                      |
| Document DB                                   | **Firestore**                          | 1 GiB, 50k reads / 20k writes / 20k deletes per day             | One free database per project                         |
| Small VM (e.g. self-hosted Postgres)          | **Compute Engine e2-micro**            | 1 instance, 30 GB standard PD, us-central1/us-east1/us-west1    | Avoid a static external IP on a stopped VM (billed)   |
| Secrets                                       | **Secret Manager**                     | 6 active secret versions, 10k access ops                        |                                                       |
| Messaging                                     | **Pub/Sub**                            | 10 GB                                                           |                                                       |
| Logs/metrics                                  | Cloud Logging / Monitoring             | 50 GiB logs ingestion                                           | Default retention only                                |
| Builds                                        | Cloud Build                            | 2,500 build-minutes (e2-standard-2)                             | CI builds run in GitHub Actions instead               |
| Budgets, IAM, enabling APIs, service accounts | —                                      | Free                                                            |                                                       |

**Neon Postgres** (outside GCP; one project with a branch each for dev and prod, Free plan): 100 CU-hours, 1 GB of storage and 5 GB of transfer a month, shared by both branches ([plans](https://neon.com/docs/introduction/plans)). At a limit the project, prod included, is suspended until the next period, not charged. The Cost check shows each branch's actual usage. Moving to a paid plan needs the user's approval.

**Relational database:** Cloud SQL is **not free**. Free options, in order: Firestore if the data model fits; Postgres on the free e2-micro VM; an external free-tier Postgres (Neon, Supabase). Ask the user before choosing.

## Known paid services (always ask first)

Cloud SQL, AlloyDB, Memorystore, GKE nodes, load balancers or API Gateway, Cloud NAT, Serverless VPC Access connectors, Cloud Armor, static external IPs, Cloud CDN, Cloud Run min instances > 0 or always-on CPU, Vertex AI or other AI APIs, Cloud Tasks above its free quota, non-free regions, premium network tier egress, and paid Google Workspace APIs.

## Layout and conventions

- `infra/terraform/projects/`: the shared root, for what spans environments: the admin project, one GCP project per environment, the billing budget, Terraform's service accounts, GitHub's sign-in and the state bucket. It applies from `main`. Plan it with `make tf-plan TF_DIR=infra/terraform/projects`.
  - Projects: admin is `consultancy-admin-960073` (`admin.tf`), dev is `consultancy-dev-960073`, prod is `consultancy-prod-960073` (`main.tf`). There is no staging project for now.
  - **What goes in the admin project:** what the consultancy runs once and shares between dev and prod, or uses to operate both: Terraform's state, service accounts and GitHub sign-in, and shared operations such as the domain, its DNS zone and operational tools. **What doesn't:** anything that runs per environment (Cloud Run services, databases, secrets, Artifact Registry): that goes in `modules/environment` for dev and prod. The admin project holds the state bucket and CI's identities, so give anything new there least-privilege access, and make nothing public except what has to be (DNS). It applies from `main` only, so a change to it ships with a release. (decisions.md, 2026-12-13)
  - **Domain and DNS** (`dns.tf`): `linkandsignal.com` is registered in the admin project, by hand through Cloud Domains, never by Terraform. Its zone is in the admin project (prod's and consultancy-wide records); `dev.linkandsignal.com` is a zone in the dev project, delegated with NS and DS records, for dev's records. Both zones have DNSSEC on, and their ~$0.40 a month is approved (#533); a new zone needs approval. Environment roots add their own records; prod's root gets `roles/dns.admin` on the main zone only, when its first record arrives (#66).
  - **No AI API project for now.** The agents use Ollama on the home lab (#310); the unbilled Gemini project `consultancy-agents-960073` was removed (#539), and `agents.tf` only holds `removed` blocks until the owner has deleted it. Never create an AI API key (Gemini or another) in admin, dev or prod, which have billing, and never call a paid AI API without the user's approval. A free-tier key needs a new project with no billing account, in Terraform, with the old project's billing precondition.
  - Budget: $1/month on the whole billing account, alerting billing admins at 50%, 90% and 100% of gross spend (credits excluded). It's live. Don't raise it without the user's approval.
  - Service accounts (`service_accounts.tf`), all in the admin project, with no keys: `terraform-shared` (owner of every project in this root, plus billing; applies this root), `terraform-dev` and `terraform-prod` (owner of their own project only; apply their environment root), and `terraform-plan` (read-only: viewer and security reviewer on every project, billing viewer, state reader). `terraform-shared`'s org-level `roles/resourcemanager.projectCreator` grant is made by hand in the one-time setup and is not in Terraform, because managing it would need read access to the whole org IAM policy. Only the people in the `admins` tfvar (a list of `user:EMAIL`, kept in the gitignored `terraform.tfvars` so no email is committed) can impersonate `terraform-plan`, and nobody can impersonate the others: applies run only in CI. Never grant Token Creator on an applying account to a person, or owner or editor to a person.
  - GitHub Actions (`github_actions.tf`): a Workload Identity Federation pool in the admin project, limited to this repo. Each applying account can be used only from its root's apply branch (`attribute.ref`: `main` for shared and prod, `develop` for dev); `terraform-plan` from any run, so pull requests (ref `refs/pull/N/merge`) only ever plan.
  - State bucket `consultancy-admin-960073-tfstate` (`state.tf`): versioned, with `prevent_destroy`. `terraform-dev` and `terraform-prod` can write only their own prefix (IAM conditions); `terraform-shared` writes `projects/` as owner of the admin project; `terraform-plan` reads all of it.
- **Credentials:** no root names a service account. Terraform runs as `GOOGLE_IMPERSONATE_SERVICE_ACCOUNT`, which the providers and the gcs backend both read. CI sets it per root and mode in `.github/scripts/terraform.sh` (the root's account to apply, `terraform-plan` otherwise). Locally, `make auth` signs you in with your own account and the `tf-*` targets set it to `terraform-plan`; `make tf-plan` runs with `-lock=false`, because the planner can't lock state. Never use a service account key. The only exception is the one-time setup (README), which runs as your own login with `GCP_IMPERSONATE=`.
- **CI secrets:** the workflow reads `TF_VAR_ORG_ID`, `TF_VAR_BILLING_ACCOUNT` and `TF_VAR_ADMINS` (secrets; a JSON list such as `["user:you@gmail.com"]`) and `GCP_WORKLOAD_IDENTITY_PROVIDER` (a variable). A new per-person variable in `projects/` needs a matching secret, or the CI plan fails.
- `infra/terraform/environments/dev/` and `environments/prod/`: one root per environment, each with its own backend prefix, provider and project ID. Both call `infra/terraform/modules/environment/`, which holds everything an environment has (today the Artifact Registry repo and the `database-url` secret: Terraform defines it, admins add its value by hand, and services read version `latest`; see the README's "Database connection strings". Never put a secret value in Terraform), so the two stay the same shape. Add environment resources to the module, not to a root. Plan one with `make tf-plan TF_ENV=prod`.
- Enable each API with `google_project_service` next to the resource that needs it, with `disable_on_destroy = false`.
- State is in the GCS bucket, one `prefix` per root (`backend.tf`). A new root needs its own `backend.tf` and an entry in the workflow's list of roots.
- Variables that differ per person (org, billing account, admins) go in `terraform.tfvars` (gitignored); copy `terraform.tfvars.example`. Fixed per-environment values such as the dev project ID are variable defaults, so no tfvars is needed there.
- Only the gateway is public (`public = true`). Internal services grant `roles/run.invoker` to the gateway's service account only.
- Pin provider versions (`~> 7.0`) and commit `.terraform.lock.hcl`.
- After changes, run `make tf-fmt tf-validate`, then `make tf-plan` and summarize what will be created and what it costs (expected: $0) in the PR description. The workflow's plan on the PR is the final check before merge.
