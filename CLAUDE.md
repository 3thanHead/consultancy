# Consultancy

A consultancy platform: lead discovery, appointment booking, contract e-signature, and a customer-facing web app.

## Layout

- `services/`: Go backend services, one Go module each, tied together by `go.work`
  - `gateway` (:8080): public API for the web app; reverse-proxies `/api/v1/<resource>` to services
  - `workflows` (:8081): runs workflows defined in YAML (`services/workflows/templates`), each with declared inputs and outputs, a series of steps (Go adapter actions, Go scripts in `services/workflows/scripts/`, or Bash `run:` scripts) and an optional cron `schedule:`; see `services/workflows/README.md`. Other domain services (leads, scheduling, contracts) are added with the add-go-service skill when their first real feature starts.
  - `Dockerfile`: shared multi-stage build (`--build-arg SERVICE=<name>`)
- `pkg/`: shared Go library (config, logging, HTTP server with health checks and graceful shutdown). Stdlib-first.
- `web/`: React + TypeScript + Vite frontend (React Router, Vitest, ESLint, Prettier)
- `docs/decisions.md`: why the platform is built the way it is; one short entry per decision, newest first. Add one when a major choice is made.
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

**Live in GCP** (state in the `consultancy-admin-960073-tfstate` bucket, one prefix per root; CI applies on merge):
- `projects` root: the admin (`consultancy-admin-960073`), dev (`consultancy-dev-960073`) and prod (`consultancy-prod-960073`) projects, linked to billing; the $1/month budget alert; Terraform's service accounts in the admin project (`terraform-shared`, `terraform-dev` and `terraform-prod`, each tied to its branch, and the read-only `terraform-plan`, the only one people can impersonate); GitHub Workload Identity Federation; the state bucket; admins' `secretVersionManager` on the environment projects. The org-level `projectCreator` grant for `terraform-shared` is made by hand and kept out of Terraform. The one-time setup was done on 2026-11-28, and the old dev-project bucket is deleted.
- `environments/dev` and `environments/prod`: the Artifact Registry repository and the `database-url` secret, each with the Neon connection string as its one enabled version.

**CI:** the Claude review, Cost check, Board status and Terraform workflows all run. Terraform applies `environments/dev` on merges into `develop`, and `projects` and `environments/prod` on merges into `main`, only when the merge changes Terraform or its workflow.

**Next infrastructure PR:** drop the `removed` blocks marked "Drop ... once" in `infra/terraform/projects/` now that the setup is applied.

**In progress:** Database (#173): Neon's free plan, one project each for dev and prod (decision in `docs/decisions.md`). The `database-check` workflow (`database/ping`) checks a service's connection, and `/readyz` fails while the workflows service's database is down. The cloud side (a Cloud Run service reading the `database-url` secret) waits for Cloud Run (#29). The workflow engine (#269, under #4) is merged; Bash and Go script steps (#286) and schedules (#287) are in review, and its other integration adapters (#273–#276) are in Backlog. Deferred to Backlog until something uses it: the CI deploy account (#45, with #194 and #29).

**Waiting on the owner:**
- Test the Cost check with a paid change on a throwaway PR.
- The old release rule moved #43, #170, #244, #249 and #251 to Done, which closed them. Reopen any that aren't verified (#170, the admin project, is applied now).
- Open questions on tickets:
  - close #6 as a duplicate of #2?
  - split the operations epic?
  - create a ticket for the skills work (#239 has none)?
