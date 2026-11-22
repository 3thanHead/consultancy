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

Terraform runs as the `terraform` service account, which you impersonate with your own gcloud login. There are no keys. To be allowed to impersonate it, your account must be in the `impersonators` list in `infra/terraform/projects/terraform.tfvars`. Infrastructure changes are applied only after their PR is merged to `develop`.

```sh
gcloud auth application-default login
cp infra/terraform/projects/terraform.tfvars.example infra/terraform/projects/terraform.tfvars   # then fill it in
make tf-init tf-plan TF_DIR=infra/terraform/projects   # projects, budget, Terraform service account
make tf-init tf-plan                                   # dev environment
```

**First time only:** the service account doesn't exist yet, so the impersonated plans fail with `impersonate: status code 404`. Create it once with your own login, applying only what `service_account.tf` defines:

```sh
terraform -chdir=infra/terraform/projects apply -var impersonate=false \
  -target=google_project_service.admin -target=google_service_account.terraform \
  -target=google_service_account_iam_member.impersonators -target=google_project_iam_member.terraform_owner_dev \
  -target=google_organization_iam_member.terraform_project_creator -target=google_billing_account_iam_member.terraform
```

Everything after that runs as the service account.

- `infra/terraform/projects/` holds one GCP project per environment, a $1/month budget alert, and the Terraform service account.
- `infra/terraform/environments/dev/` holds an Artifact Registry Docker repo in a free-tier region, with a cleanup policy that keeps it under the 0.5 GB free limit. Resources are added when they are needed, not as placeholders. See [.claude/skills/infra/SKILL.md](.claude/skills/infra/SKILL.md) for the free-tier catalog and the cost-approval rule.
