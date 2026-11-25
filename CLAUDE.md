# Consultancy

A consultancy platform: lead discovery, appointment booking, contract e-signature, and a customer-facing web app.

## Layout

- `services/`: Go backend services, one Go module each, tied together by `go.work`
  - `gateway` (:8080): public API for the web app; reverse-proxies `/api/v1/<resource>` to services
  - `leads` (:8081): lead discovery, enrichment, qualification
  - `scheduling` (:8082): appointments and calendar integration
  - `contracts` (:8083): contract generation and e-signature
  - `Dockerfile`: shared multi-stage build (`--build-arg SERVICE=<name>`)
- `pkg/`: shared Go library (config, logging, HTTP server with health checks and graceful shutdown). Stdlib-first.
- `web/`: React + TypeScript + Vite frontend (React Router, Vitest, ESLint, Prettier)
- `infra/terraform/`: Google Cloud infrastructure on the **free tier**; `projects/` (per-environment projects and the billing budget) and `environments/<env>/` roots. Minimal: only resources in real use, no placeholders.
- `.claude/skills/`: project skills (add-go-service, add-web-page, github-project, github-review, infra, run-checks)

## Tickets

Work is tracked on the "Consultancy" GitHub project board (project 9). Use the `github-project` skill for any ticket, epic or board work. Priority order is platform init, then platform, then the rest.

## Pull requests

PRs go into `develop`, and the owner reviews and merges them. Tag every commit with `Refs #N` for its tickets, and list them in the PR description with `Closes #N` or `Refs #N`, so issues link to the PR. CI runs a Claude review on every PR into `develop` (`.github/workflows/claude-review.yml`). After opening a PR, run the `github-review` skill: wait for that review (or review by hand if it was skipped), fix the important findings, reply to every thread, then leave the PR for the owner. Release PRs (`develop` → `main`) skip the review: their code was reviewed on the way into `develop`.

## Commands

Use the Makefile for everything (`make help`). Key ones:

- `make dev`: run every service + the web app locally (no GCP, no Docker); loads `.env`
- `make ci`: everything CI runs. Run before committing.
- `make run-<service>`, `make test-<service>`, `make build-<service>`
- `make web-dev`, `make web-test`, `make web-lint`
- `make up` / `make down`: full local stack via docker compose (includes Postgres)
- `make tf-validate`, `make tf-plan TF_ENV=dev`

## Conventions

- Go: service code lives in `internal/`; HTTP handlers in `internal/httpapi`, domain logic in `internal/<domain>`. Routes are versioned (`/v1/...`). Configuration comes only from env vars via `pkg/config`. Log with `log/slog`.
- Shared Go code goes in `pkg/` only when two or more services need it.
- Web: talk to the backend only through `web/src/api/client.ts`; use the `@/` alias for `src/` imports.
- Terraform: pin provider versions; never commit state or `*.tfvars`.
- Branching: feature branches off `develop`; `main` is release.

## Local-first rule (important)

The whole app must run locally with `make dev` and no GCP account, credentials or network access to Google. When adding anything cloud-specific (Firestore, Secret Manager, Pub/Sub, ID tokens, etc.):

- put it behind an interface with a local implementation (in-memory, file, local Postgres, or the official emulator in `docker-compose.yml`);
- select it by env var, with the local option as the default (e.g. `UPSTREAM_AUTH=none`); only Terraform sets the GCP values;
- add the variable to `.env.example` with its local value;
- tests must not call GCP.

## Cloud cost rule (important)

Infrastructure runs on GCP's free tier. Use free-tier resources first and get the user's explicit approval (state the estimated cost) before adding or resizing anything that can cost money, and before any `terraform apply` or resource-changing `gcloud` command. See the `infra` skill.

## Current status (updated 2026-11-22)

Keep this section current: update it when work is merged, applied or decided. It's where to pick up from.

**Live in GCP:** only the $1/month budget alert and the Budget API on `auto-consultant-515504` (#171). They're tracked in the local, gitignored `infra/terraform/projects/terraform.tfstate`; don't delete it. Nothing else has been applied: there's no Terraform service account, no state bucket, no GitHub sign-in and no prod project. So `make auth` can't impersonate yet; use `make auth GCP_IMPERSONATE=` until setup is done.

**On `develop`, not yet released to `main`** (#238–#241):
- the `projects/` root (projects, budget, `terraform` service account, GitHub Workload Identity Federation, state bucket);
- `make auth`;
- the admin-group access (`admin_group` tfvar);
- the Terraform workflow, which plans on PRs and `develop` and applies on `main`;
- the `github-project` and `github-review` skills.

**Next: restructure Terraform per environment** (decided with the owner on 2026-11-22; not started):
- **Roots:** a shared root (projects, billing links, budget, service accounts, GitHub sign-in, state), `environments/dev` and a new `environments/prod`.
- **Apply:** `environments/dev` applies on merge to `develop`, into the dev project. `environments/prod` applies on merge to `main`, into the prod project. The shared root applies on merge to `main`. App deploys from `develop` and `main` follow the same split later.
- **Admin project:** a new `auto-consultant-admin` project holds the service accounts, the GitHub sign-in and the state bucket, with no app resources. This takes the shared pieces out of the dev project.
- **One service account per environment, tied to its branch:**
  - the dev account is owner of dev only, usable from `develop` and PRs;
  - the prod account is owner of prod only, usable only from `main`;
  - a read-only prod planner lets PRs show prod plans;
  - the shared root's account is used only from `main` and by the admin group.
- **State:** one bucket in the admin project, one prefix per root, with IAM conditions so each account can write only its own prefix.
- This replaces the single `terraform` service account and the dev-project bucket from #238. They were never applied, so nothing needs migrating except the budget's local state.

**Waiting on the owner:**
- Create the admin Google group at groups.google.com: `auto-consultant-admins@googlegroups.com`, invite-only, with the owner as owner and member. The org has no Cloud Identity directory, so Terraform can't create it.
- Release `develop` to `main` once the restructure is merged, then do the README's one-time setup. Each apply needs the owner's go-ahead.
- Open questions on tickets:
  - close #6 as a duplicate of #2?
  - split the operations epic?
  - create a ticket for the skills work (#239 has none)?
