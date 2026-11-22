# auto-consultant

Automated consultancy platform: finds leads, books appointments, handles contract e-signature, and serves a customer-facing web app.

## Stack

| Area             | Tech                                      |
| ---------------- | ----------------------------------------- |
| Backend services | Go (multi-module workspace via `go.work`) |
| Web frontend     | React, TypeScript, Vite                   |
| Infrastructure   | Terraform on Google Cloud (free tier)     |
| CI               | GitHub Actions                            |
| Local stack      | Docker Compose (Postgres + services)      |

## Structure

```
.
├── services/            # Go services (each its own module)
│   ├── gateway/         # public API, proxies to internal services
│   ├── leads/           # lead discovery & qualification
│   ├── scheduling/      # appointment booking
│   ├── contracts/       # contracts & e-signature
│   └── Dockerfile       # shared service image build
├── pkg/                 # shared Go library (config, logging, server)
├── web/                 # React + TS frontend
├── infra/terraform/     # environments/<env>/ (GCP)
├── .claude/skills/      # Claude Code project skills
├── .github/workflows/   # CI
├── docker-compose.yml
├── go.work
└── Makefile
```

## Prerequisites

Go 1.27+, Node 24+, Terraform 1.9+, Docker (optional, for `make up`).

## Getting started

Everything runs locally. No GCP account or Docker is needed.

```sh
make setup          # install deps
cp .env.example .env  # optional; make loads it
make dev            # all services + web, Ctrl-C stops all
                    #   web      http://localhost:5173
                    #   gateway  http://localhost:8080

make help           # list all commands
make run-leads      # run a single service (:8081)
make up             # optional: full stack + Postgres in Docker (web on :3000)
make ci             # lint + test + build (same as CI)
```

## Branching

Work on feature branches off `develop`; merge to `main` for releases.


## Infrastructure (GCP free tier)

Infrastructure is applied by CI. The [Terraform workflow](.github/workflows/terraform.yml) plans every PR that touches `infra/terraform/` and every push to `develop`, and applies on merge to `main`, so `main` always matches the GCP projects. Merging the release PR (`develop` → `main`) is the approval, so the infrastructure PRs it contains must show their plan and cost.

- `infra/terraform/projects/` holds one GCP project per environment, a $1/month budget alert, the Terraform service account, GitHub's keyless sign-in, and the state bucket.
- `infra/terraform/environments/dev/` holds an Artifact Registry Docker repo in a free-tier region, with a cleanup policy that keeps it under the 0.5 GB free limit.

Resources are added when they are needed, not as placeholders. See [.claude/skills/infra/SKILL.md](.claude/skills/infra/SKILL.md) for the free-tier catalog and the cost-approval rule.

**Credentials:** Terraform runs as the `terraform` service account, and there are no keys.
- Run `make auth` to sign in with your own Google account. It sets up gcloud and Terraform to act as the `terraform` service account, the only one to impersonate. Only members of the admin Google group (`admin_group` in `terraform.tfvars`) can impersonate it, which makes that group the only way to get infrastructure write access. Add or remove admins in the group, not in Terraform.
- CI impersonates it through Workload Identity Federation, which works only for workflows in this repo.

State is in the `auto-consultant-515504-tfstate` bucket, with one prefix per root.

To plan locally:

```sh
make auth
cp infra/terraform/projects/terraform.tfvars.example infra/terraform/projects/terraform.tfvars   # then fill it in
make tf-init tf-plan TF_DIR=infra/terraform/projects
make tf-init tf-plan
```

### One-time setup

This is done once, by the owner, from `main` after a release that includes this setup. Until it is done, the Terraform workflow is skipped.

1. Sign in as yourself, because the service account doesn't exist yet. Then create the state bucket, which Terraform imports and manages afterwards.
   ```sh
   make auth GCP_IMPERSONATE=
   gcloud storage buckets create gs://auto-consultant-515504-tfstate --project=auto-consultant-515504 \
     --location=us-central1 --default-storage-class=STANDARD --uniform-bucket-level-access --public-access-prevention
   ```
2. Move the existing local state into the bucket, and set up the dev root's backend:
   ```sh
   terraform -chdir=infra/terraform/projects init -migrate-state
   terraform -chdir=infra/terraform/environments/dev init -migrate-state
   ```
3. Apply `projects` once with your own login, which creates the service account. Then switch to impersonating it:
   ```sh
   terraform -chdir=infra/terraform/projects apply -var impersonate=false
   make auth
   ```
4. In the repo settings, under **Actions**:
   - add the variable `GCP_WORKLOAD_IDENTITY_PROVIDER`, set to the output of `terraform -chdir=infra/terraform/projects output -raw github_workload_identity_provider`;
   - add the secrets `TF_VAR_ORG_ID`, `TF_VAR_BILLING_ACCOUNT` and `TF_VAR_ADMIN_GROUP`, set to the values in your `terraform.tfvars`.
5. Run the Terraform workflow on `main` (Actions → Terraform → Run workflow). It applies the dev environment, and shows the `projects` root has no changes.
