# Consultancy

A consultancy platform: lead discovery, appointment booking, contract e-signature, and a customer-facing web app.

## Layout

- `services/`: Go backend services, one Go module each, tied together by `go.work`
  - `gateway` (:8080): public API for the web app; reverse-proxies `/api/v1/<resource>` to services
  - `workflows` (:8081): runs workflows defined in YAML (`services/workflows/templates`), each with declared inputs and outputs and a series of steps that call Go adapter actions; see `services/workflows/README.md`. Other domain services (leads, scheduling, contracts) are added with the add-go-service skill when their first real feature starts.
  - `Dockerfile`: shared multi-stage build (`--build-arg SERVICE=<name>`)
- `pkg/`: shared Go library (config, logging, HTTP server with health checks and graceful shutdown). Stdlib-first.
- `web/`: React + TypeScript + Vite frontend (React Router, Vitest, ESLint, Prettier)
- `infra/terraform/`: Google Cloud infrastructure on the **free tier**; `projects/` (per-environment projects and the billing budget), `environments/dev` and `environments/prod` roots, and `modules/environment` (what each environment has). Minimal: only resources in real use, no placeholders.
- `.claude/skills/`: project skills (add-go-service, add-web-page, github-project, github-review, infra, run-checks)

## Tickets

Work is tracked on the "Consultancy" GitHub project board (project 9). Use the `github-project` skill for any ticket, epic or board work. Priority order is platform init, then platform, then the rest.

## Pull requests

PRs go into `develop`, and the owner reviews and merges them. Tag every commit with `Refs #N` for its tickets, and list them in the PR description with `Closes #N` or `Refs #N`, so issues link to the PR. CI runs a Claude review on every PR into `develop` (`.github/workflows/claude-review.yml`); its summary goes in a `## Claude review` section of the PR description. It also runs a Cost check (`.github/workflows/cost-check.yml`), which writes a `## Cost check` section there and fails on a change that may cost money until the owner adds the `cost approved` label; never add that label yourself. After opening a PR, run the `github-review` skill: wait for that review (or review by hand if it was skipped), fix the important findings, reply to every thread, then leave the PR for the owner. Release PRs (`develop` → `main`) skip the review: their code was reviewed on the way into `develop`. The Cost check still runs on them, because merging one applies the shared root and prod. The Board status workflow moves each PR's tickets on the board (In Review, then QA; a ticket moves to Done by hand or through a separate QA process, not on release); see the `github-project` skill.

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
- Secrets: never in git. Each one is an env var: in `.env` locally, and a Secret Manager reference on the Cloud Run service in the cloud. Load it with `config.SecretString`, which returns a `config.Secret` that never prints, logs or encodes its value; call `Reveal()` only where the value is used. Add it to `.env.example` with a local value, never a real one.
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

## Current status (updated 2026-11-28)

Keep this section current: update it when work is merged, applied or decided. It's where to pick up from.

**Live in GCP** (applied by hand in the README's one-time setup; state in the `consultancy-dev-960073-tfstate` bucket, one prefix per root):
- `projects` root: the dev (`consultancy-dev-960073`) and prod (`consultancy-prod-960073`) projects, linked to billing; the $1/month budget alert; the `terraform` service account, owner of both projects, which the `admins` list can impersonate; GitHub Workload Identity Federation; the state bucket. The org-level `projectCreator` grant is made by hand and kept out of Terraform (#246, merged into #247).
- `environments/dev`: the Artifact Registry repository.
- `environments/prod`: nothing yet; its first apply adds the Artifact Registry repository.

**Released to `main` (#242), not applied yet:** the separate dev and prod roots with per-branch applies (#247) and the admin project (#253, #170). The admin project moves Terraform's service accounts (one per root, tied to its branch; people can impersonate only the read-only `terraform-plan`), the GitHub sign-in and the state (`consultancy-admin-960073-tfstate`) out of the dev project. The owner applies it with the README's one-time setup; until then `make auth` and the docs describe accounts that don't exist yet. After the setup, the old bucket is deleted by hand and a follow-up PR drops the `removed` blocks.

**CI:** the Claude review and Board status run (`CLAUDE_CODE_OAUTH_TOKEN` and `PROJECT_TOKEN` are set). The Terraform workflow is skipped until the one-time setup sets the `GCP_WORKLOAD_IDENTITY_PROVIDER` variable and `TF_VAR_*` secrets.

**Merged into `develop`, not yet released:** the Cost check, with the review and cost reports as sections of the PR description (#256, #255), and parent tickets moving to QA with their sub-issues (#258, #257).

**Merged into `develop` too:** releases only comment on their tickets; tickets move from QA to Done by hand, or through a separate QA process (not built yet) (#44, #260). The Cost check estimates the dev and prod projects' monthly cost (#261).

**In progress:** the workflow engine (#269, under #4): YAML workflows, the run state machine, the step runner and the adapter registry (#267, #58, #270, #271), with Postgres run storage (#272, from #279) in the same PR, #277; the other integration adapters (#273–#276) are in Backlog. Database (#173): decided on 2026-11-28 to use Neon's free plan (one project each for dev and prod, $0); Cloud SQL costs about $9/month per instance. Connecting to it is #278. Secrets (#181): `config.Secret` (#182) is merged. Database secrets (#183): each environment has a `database-url` secret for its Neon connection string, defined in Terraform without a value; admins add the value with gcloud (README, "Database connection strings"), and services read version `latest`. Locally, services use the docker-compose Postgres, never Neon. Deferred to Backlog until something uses it: the CI deploy account (#45, with #194 and #29; the GitHub sign-in it needs is already in #253).

**Waiting on the owner:**
- Release `develop` to `main`. The Cost check runs on release PRs too (#264), and no longer skips when `cost-check.yml` differs from `main` (it uses the workflow's token, not the Claude App's).
- Run the README's one-time setup from `main`. Each apply needs the owner's go-ahead.
- After the release, test the Cost check with a paid change on a throwaway PR.
- The old release rule moved #43, #170, #244, #249 and #251 to Done, which closed them. #170 isn't verified (the admin project isn't applied); reopen any that aren't.
- Open questions on tickets:
  - close #6 as a duplicate of #2?
  - split the operations epic?
  - create a ticket for the skills work (#239 has none)?
