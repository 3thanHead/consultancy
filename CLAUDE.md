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
- `infra/terraform/`: Google Cloud infrastructure on the **free tier**; `projects/` (per-environment projects and the billing budget), `environments/dev` and `environments/prod` roots, and `modules/environment` (what each environment has). Minimal: only resources in real use, no placeholders.
- `.claude/skills/`: project skills (add-go-service, add-web-page, github-project, github-review, infra, run-checks)

## Tickets

Work is tracked on the "Consultancy" GitHub project board (project 9). Use the `github-project` skill for any ticket, epic or board work. Priority order is platform init, then platform, then the rest.

## Pull requests

PRs go into `develop`, and the owner reviews and merges them. Tag every commit with `Refs #N` for its tickets, and list them in the PR description with `Closes #N` or `Refs #N`, so issues link to the PR. CI runs a Claude review on every PR into `develop` (`.github/workflows/claude-review.yml`); its summary goes in a `## Claude review` section of the PR description. It also runs a Cost check (`.github/workflows/cost-check.yml`), which writes a `## Cost check` section there and fails on a change that may cost money until the owner adds the `cost approved` label; never add that label yourself. After opening a PR, run the `github-review` skill: wait for that review (or review by hand if it was skipped), fix the important findings, reply to every thread, then leave the PR for the owner. Release PRs (`develop` → `main`) skip the review: their code was reviewed on the way into `develop`. The Board status workflow moves each PR's tickets on the board (In Review, then QA; the owner moves them to Done after verifying, not on release); see the `github-project` skill.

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

## Current status (updated 2026-11-27)

Keep this section current: update it when work is merged, applied or decided. It's where to pick up from.

**Live in GCP** (applied by hand in the README's one-time setup; state in the `consultancy-dev-960073-tfstate` bucket, one prefix per root):
- `projects` root: the dev (`consultancy-dev-960073`) and prod (`consultancy-prod-960073`) projects, linked to billing; the $1/month budget alert; the `terraform` service account, owner of both projects, which the `admins` list can impersonate (`make auth` works); GitHub Workload Identity Federation; the state bucket. The org-level `projectCreator` grant is made by hand and kept out of Terraform (#246, merged into #247).
- `environments/dev`: the Artifact Registry repository.
- `environments/prod`: nothing yet; its first apply adds the Artifact Registry repository.

The old local `infra/terraform/projects/terraform.tfstate` is empty now that state is in GCS.

**CI can't plan or apply yet:** the repo has no `GCP_WORKLOAD_IDENTITY_PROVIDER` variable or `TF_VAR_*` secrets (README one-time setup step 7), so the Terraform workflow is skipped.

**Merged into `develop`, not yet released to `main`:** #247 (separate `environments/dev` and `environments/prod` roots, applies per branch, plan-only applies, a destroy guard and a weekly drift check), #250 (the Claude review in CI, which starts once it is on `main`) and #252 (the Board status workflow, which moves tickets as their PRs open and merge; it needs a `PROJECT_TOKEN` secret, see the README).

**In review: the admin project (#170)**, which finishes the per-environment restructure decided with the owner on 2026-11-22. Nothing of it is applied yet; the owner applies it in the README's one-time setup, which now also covers moving off the dev project.
- A new admin project, `consultancy-admin-960073`, holds Terraform's service accounts, the GitHub sign-in and the state bucket, with no app resources. (The decision called it `auto-consultant-admin`; it follows the other projects' names since the rename.)
- One service account per root, tied to its branch by the GitHub sign-in (`attribute.ref`): `terraform-shared` (owner of all three projects, `main`), `terraform-dev` (owner of dev, `develop`), `terraform-prod` (owner of prod, `main`), and the read-only `terraform-plan` for pull requests, drift checks and admins (`make auth`). People can impersonate only the planner, so applies run only in CI.
- State moves to `consultancy-admin-960073-tfstate`; dev and prod can each write only their own prefix (IAM conditions).
- The apply deletes the old `terraform` service account and the dev project's GitHub sign-in. The old bucket is deleted by hand once the state is copied, and a follow-up PR then drops the `removed` blocks.

**Waiting on the owner:**
- Review and merge the admin project PR, then release `develop` to `main` (PR #242) and run the README's one-time setup from `main`. Each apply needs the owner's go-ahead.
- Create the `PROJECT_TOKEN` secret for the Board status workflow.
- Open questions on tickets:
  - close #6 as a duplicate of #2?
  - split the operations epic?
  - create a ticket for the skills work (#239 has none)?
