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

3. **Never apply without approval.** `terraform plan` and `make tf-plan` are fine. `terraform apply`/`destroy`, `make tf-apply`, and any `gcloud` command that creates, deploys, updates or deletes resources always need the user's go-ahead. `.claude/settings.json` forces a permission prompt for these; don't work around it (for example by wrapping the command in a script).
4. **Free limits change.** Before relying on a limit, check https://cloud.google.com/free/docs/free-cloud-features. If it differs from this file, tell the user and update this file.
5. **Local first.** Every GCP dependency needs a local default: an env-selected implementation or emulator, with the GCP setting supplied only by Terraform. `make dev` must keep working with no GCP access. See "Local-first rule" in `CLAUDE.md`.
6. **Keep the guardrails** unless the user approves removing them: the free-region validation, the `max_instances` validation, scale to zero (`min_instance_count = 0`), `cpu_idle = true`, the Artifact Registry cleanup policies, and the budget alert.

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

**Relational database:** Cloud SQL is **not free**. Free options, in order: Firestore if the data model fits; Postgres on the free e2-micro VM; an external free-tier Postgres (Neon, Supabase). Ask the user before choosing.

## Known paid services (always ask first)

Cloud SQL, AlloyDB, Memorystore, GKE nodes, load balancers or API Gateway, Cloud NAT, Serverless VPC Access connectors, Cloud Armor, static external IPs, Cloud CDN, Cloud Run min instances > 0 or always-on CPU, Vertex AI or other AI APIs, Cloud Tasks above its free quota, non-free regions, premium network tier egress, and paid Google Workspace APIs.

## Layout and conventions

- `infra/terraform/modules/service/`: one Cloud Run service plus its runtime service account. Reuse it for every Go service.
- `infra/terraform/environments/dev/`: root module (`apis.tf`, `registry.tf`, `main.tf`, `budget.tf`).
- Variables go in `terraform.tfvars` (gitignored); copy `terraform.tfvars.example`.
- Only the gateway is public (`public = true`). Internal services grant `roles/run.invoker` to the gateway's service account only.
- Pin provider versions (`~> 7.0`) and commit `.terraform.lock.hcl`.
- After changes, run `make tf-fmt tf-validate`, then `make tf-plan` and summarize what will be created and what it costs (expected: $0) for the user before any apply.
