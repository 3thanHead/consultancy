# Consultancy

A consultancy platform: lead generation and outreach, contracting and billing, a customer portal, solution delivery for client projects, AI agents, and a home lab for open-source models and IoT. The home lab runs only our own operations that would cost too much to run often on hosted models, such as lead generation and social media content; client work never runs there.

This file holds the standards to follow. Where work stands lives on the project board, not here.

## Layout

- `apps/`: everything that runs, one folder per project. A `go.mod` makes it a Go service (tied together by `go.work`), a `package.json` a web app (an npm workspace, with one lockfile at the root).

  Go services:
  - `gateway` (:8080): public API for the web app; reverse-proxies `/api/v1/<resource>` to services
  - `workflows` (:8081): also the "integrations service" on the architecture whiteboards; runs workflows defined in YAML (`apps/workflows/templates`), each with declared inputs and outputs, a series of steps (Go adapter actions, Go scripts in `apps/workflows/scripts/`, or Bash `run:` scripts) and an optional cron `schedule:`; see `apps/workflows/README.md`.
  - `lead` (:8082): the leads, their company and contact, in its own `lead` database; the gateway lets only staff reach it (`STAFF_AUTH`) and tells it who they are. See `apps/lead/README.md`.
  - `agents` (:8083): every AI agent, each a package in `internal/agents/<name>`, built with Google's Agent Development Kit (ADK) for Go. A fake model is the default; `AGENTS_MODEL` names the provider and the model in one setting: `ollama/gpt-oss-agents` runs `gpt-oss:20b` on Ollama, for free local testing, and `openai/gpt-6-luna` runs OpenAI's model for customer chatbots and automations, which costs money per call: never use it with a real key without the owner's approval. Prompts live in Markdown files in each agent's `prompts/` folder, embedded and rendered as Go templates, never in Go code. Shared agent code sits in packages at the root of `apps/agents/internal/` (`agentkit`, `registry`, `lead`, `llm`, `search`, `webpage`, `knowledge`); build or change an agent with the add-agent skill. Each agent describes its input as a JSON Schema (`agentkit.InputSchema`). Internal: staff reach it only through the gateway's `/api/v1/agents`, from `agents-web`. See `apps/agents/README.md`.
  - `homelab-workers` (:8084): runs on a home lab worker, not in the cloud: Ollama behind a bearer token, listening only on 127.0.0.1 for the tunnel, passing only model calls. See `apps/homelab-workers/README.md`.
  - `intake` (:8085): the "consultancy web service" on the architecture whiteboards: takes the public site's intake form (`/api/v1/intake`, open to anyone, rate-limited per visitor by the gateway), checks it, drops what fills the honeypot and makes a `contact_us` lead in the lead service. Booking discovery calls (#96) comes next. See `apps/intake/README.md`.
  - Other domain services (customer portal, admin, home lab, IoT) are added with the add-go-service skill when their first real feature starts.

  Web apps (`make web-*` runs on every one):
  - `site`: the public website. React + TypeScript + Vite (React Router, Vitest, ESLint, Prettier)
  - `staff`: the staff dashboards, a section each (`leads` so far). The same stack.
  - `agents-web`: where staff chat with any agent, or run it from a form built from its input schema. Its own app, not a staff section, by the owner's choice (`docs/decisions.md`, 2026-12-20). The same stack.
- `packages/`: code shared by two or more apps. `packages/go` is the Go library (config, logging, HTTP server with health checks and graceful shutdown; stdlib-first); shared TypeScript goes in `packages/<name>`, one npm workspace each.
- New projects go in `apps/<name>`, never in a new top-level folder. Names are unique across `apps/`: a service takes the plain name and its own UI adds `-web` (`portal`, `portal-web`), every AI agent is a package in the one `apps/agents` app (`apps/agents/internal/agents/<name>`), and home lab code is `homelab-<part>`. Every staff dashboard is a section of `apps/staff`. Create a folder only when its first code arrives. The README has the full list, and `docs/decisions.md` the reasons. Scaffold services with the add-go-service skill and pages, staff dashboards and apps with add-web-page.
- `infra/docker/`: the shared image builds, run from the repo root: `go.Dockerfile` (`--build-arg SERVICE=<name>`) and `web.Dockerfile` (`--build-arg APP=<name>`, for docker-compose).
- `docs/system-architecture.md`: the whole system as an overview and one Mermaid diagram per layer, with the business flows and a node catalog; each node has an `epic: system` ticket. Update the diagrams, the catalog and the node's ticket in the same PR when the design changes.
- `docs/initial-architecture.md`: the owner's original whiteboards as Mermaid diagrams (2026-12-05), kept as the source of the system diagram.
- `docs/business-process.md`: how we find, agree, build and evolve client work around the client request pipeline. Update it when the business process changes.
- `docs/services.md`: what we sell, who each service is for, and the signs a business needs it; the leads agent reads it on every run, and each `##` heading is a service a lead can match. Update it when what we sell changes.
- `docs/decisions.md`: why the platform is built the way it is; one short entry per decision, newest first. Add one when a major choice is made.
- `infra/terraform/`: Google Cloud infrastructure on the **free tier**; `projects/` (per-environment projects and the billing budget), `environments/dev` and `environments/prod` roots, and `modules/environment` (what each environment has). Minimal: only resources in real use, no placeholders.
- `.claude/skills/`: project skills (add-agent, add-go-service, add-web-page, architecture-decisions, github-project, github-review, infra, playwright-tests, run-checks, session-board)

## Tickets

Work is tracked on the "Consultancy" GitHub project board (project 9). Use the `github-project` skill for any ticket, epic or board work. Priority is the board order, with `MVP` work on top: the most minimal working total solution, where every business flow works once, at its thinnest, with social media content (and the object storage it needs), the software factory, the public site and then the cloud deploy first; everything else comes after (the order is in the `github-project` skill). To see where things stand, read the board (In Progress, In Review and QA) and recent merges, not this file; don't add status here. When you mention a ticket or PR, give its number, its title and a few words on the work, never the number alone (see "Talking about tickets" in the skill). Answer "what's next?" with the status report format in that skill.

Several Claude Code sessions often work at once. Before changing code, every session claims its ticket with the `session-board` skill and works only in that claim's worktree (`.claude/worktrees/`), on a branch from `origin/develop`, one PR per claim, never stacked on another branch. It takes the `stack` lock before `make dev`, `make up` or `make web-e2e`. The session board (`.claude/board/board.md`, local) says who is doing what right now; the GitHub board stays the source of what to build and its status.

## Architecture decisions

The owner makes every architecture decision: which service, provider or tool, data models, where code lives, how parts connect and are secured, anything that can cost money, and any change to `docs/decisions.md`. Before building or writing one up, walk the owner through it with the `architecture-decisions` skill: the facts, then the best options with a recommendation, one decision at a time. Write up only what the owner chose. What `CLAUDE.md`, a skill or `docs/decisions.md` already settles needs no asking.

## Pull requests

The owner decides when work enters git. Leave changes unstaged, and when work is ready, list the files, summarise the change, draft the commit message and offer **commit** or **push**. On "commit", stage only the files you changed and commit them. On "push", commit if needed, push the branch, open the PR into `develop` and reply with its link. Once a branch has an open PR, commit and push follow-up fixes to it (review findings, CI failures) without asking, and say what you pushed, unless the change needs the owner: a judgment call or a change of scope, anything that may cost money or touches infrastructure, or a review finding you disagree with. This overrides any skill step that commits or pushes on its own.

PRs always go into `develop` (`gh pr create --base develop`; the repo default is `main`), and the owner reviews and merges them. The only exception: when the owner explicitly says "open PR to main", open a release PR from `develop` into `main`. Tag every commit with `Refs #N` for its tickets, and list them in the PR description with `Closes #N` or `Refs #N`, so issues link to the PR. CI runs a Claude review on every PR into `develop` (`.github/workflows/claude-review.yml`); it posts its summary as a PR review comment. It also runs a Cost check (`.github/workflows/cost-check.yml`), which writes a `## Cost check` section in the PR description and fails on a change that may cost money until the owner adds the `cost approved` label; never add that label yourself. After opening a PR, run the `github-review` skill: wait for that review (or review by hand if it was skipped), fix the important findings, reply to every thread, then leave the PR for the owner. Release PRs (`develop` → `main`) skip the review: their code was reviewed on the way into `develop`. They get the Release QA check instead: the Playwright suite, which puts the release back in draft if it fails (README, "Branching and environments"). The Cost check still runs on them, because merging one applies the shared root and prod. The Board status workflow moves each PR's tickets on the board (In Review, then QA, then Done when a release merges with its Release QA check passed, or by hand); see the `github-project` skill.

## Commands

Use the Makefile for everything (`make help`). Key ones:

- `make dev`: run every service + the web app locally (no GCP, no Docker); loads `.env`
- `make ci`: everything CI runs. Run before committing.
- `make run-<service>`, `make test-<service>`, `make build-<service>`
- `make web-dev`, `make web-test`, `make web-lint`, `make web-e2e` (Playwright against the local stack; `make web-e2e-install` once)
- `make up` / `make down`: full local stack via docker compose (includes Postgres)
- `make tf-validate`, `make tf-plan TF_ENV=dev`

## Conventions

- Go: service code lives in `internal/`; HTTP handlers in `internal/httpapi`, domain logic in `internal/<domain>`. Routes are versioned (`/v1/...`). Configuration comes only from env vars via `packages/go/config`. Log with `log/slog`.
- `.env.example` lists every setting, set to its local default. A setting with other values (`AGENTS_MODEL`, `LEAD_STORE`) lists each one on a commented line right under it, so switching is commenting one line and uncommenting another.
- Secrets: never in git. Each one is an env var: in `.env` locally, and a Secret Manager reference on the Cloud Run service in the cloud. Load it with `config.SecretString`, which returns a `config.Secret` that never prints, logs or encodes its value; call `Reveal()` only where the value is used. Add it to `.env.example` with a local value, never a real one. CI's Security scan checks for committed secrets and vulnerable dependencies (`make security`). Only a committed secret fails the check (follow "Leaked secrets" in the README); a vulnerable dependency gets a "## Security scan" review requesting changes on the PR. Fix it in that PR, or reply in the PR saying why not.
- Shared Go code goes in `packages/go` only when two or more services need it.
- Web: each app talks to the backend only through its `src/api/client.ts`; use the `@/` alias for `src/` imports.
- End-to-end tests: every user-facing feature (a page, flow, form, dashboard section, or an API route an app calls) ships with Playwright tests in the same PR, tagged with its ticket. Write them while you build it, with the `playwright-tests` skill, and run `make web-e2e` before pushing: CI runs them only nightly and on releases; never delete, skip or weaken one to get CI green.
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
