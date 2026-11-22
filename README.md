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

```sh
cp infra/terraform/environments/dev/terraform.tfvars.example infra/terraform/environments/dev/terraform.tfvars
gcloud auth application-default login
make tf-init && make tf-plan
```

Terraform holds only what is actually used: an Artifact Registry Docker repo in a free-tier region, with a cleanup policy that keeps it under the 0.5 GB free limit. Resources are added when they are needed, not as placeholders. See [.claude/skills/infra/SKILL.md](.claude/skills/infra/SKILL.md) for the free-tier catalog and the cost-approval rule.
