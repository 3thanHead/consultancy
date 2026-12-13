# Decisions

Why the platform is built the way it is. Each entry records one decision: what we chose, what else we looked at, and what it means for the code. Add new ones at the top, and don't rewrite old ones: if a decision changes, add a new entry that says which one it replaces.

## 2026-12-12: One agents app, in TypeScript with LangGraph, on free Gemini Flash-Lite

**Decision:** all AI agents live in one app, `agents/`, with a folder per agent in `agents/src/`. They're written in TypeScript with LangGraph and use Gemini Flash-Lite on the free tier. The first is `consultancy-leads`. This replaces the `agents/<name>/` row (a Go binary each) in "Lay the monorepo out by kind of component, with one staff app" (2026-12-10), and the plan to run the lead agent on Ollama models in the home lab; the rest of that entry stays. (#15, #87)

**Why:** LangGraph makes an agent a graph of fixed steps, so code decides what happens and the model only makes the judgment calls. The owner chose it. Its official versions are Python and TypeScript, and we don't use Python, while TypeScript already has its tools and checks here for the web apps. Google's Agent Development Kit for Go does much the same and would have kept the agents in Go. One app lets the agents share the Gemini client and its request limits. Flash-Lite has the largest free daily limit of the Gemini models we looked at.

**What it means:** the agents can call only the Flash-Lite models listed in code, and count their requests in a file, so the limits hold for one machine; running them on more than one needs a shared count. Nothing in code can check that the key's project has no billing account, so that stays a setup step. Google may use free tier prompts, so agents send only public information, with emails and phone numbers removed. A fake model is the default, and tests never call Gemini.

## 2026-12-12: The gateway identifies staff and tells the services

**Decision:** the gateway decides who is staff. Only they reach the staff routes (`/api/v1/leads` and `/api/v1/me`), and the service behind gets their email in `X-Staff-Email`, which the gateway sets itself and drops from every client request. `STAFF_AUTH` picks how staff are identified: `local` makes everyone one test staff member, and `off` refuses everyone. (#323)

**Why:** the lead dashboard has to record who made each change, and staff sign-in through IAP (#27) comes later with the cloud work. With one check in one place, each service stays simple, and adding IAP changes only the gateway. The alternative was for every service to verify sign-ins itself, which repeats the check in each one.

**What it means:** the gateway won't start with `STAFF_AUTH=local` on Cloud Run, so a missing setting can't open the leads to the public. Until #27 adds IAP, cloud environments set `off`. Services trust the header, so they must stay private: only the gateway and other services may call them.

## 2026-12-12: Neon dev and prod are branches of one project

**Decision:** dev and prod are two branches of one Neon project on the Free plan. This replaces "one Neon project each for dev and prod" in "Neon Postgres for the primary database" (2026-11-28); the rest of that entry stays. (#173)

**Why:** this is how the owner set Neon up: one project and one API key to look after.

**What it means:** the branches have separate data and connection strings, but share the project's Free plan limits (100 CU-hours, 1 GB, 5 GB of transfer a month). Heavy use in dev can suspend prod, so the Cost check shows the whole project's use next to each branch's. Before prod has clients, move it to its own project or a paid plan. A branch starts as a copy of its parent, roles and passwords included, so give dev and prod different passwords.

## 2026-12-12: Build the business flow before the complex GCP work

**Decision:** MVP work still comes first on the board, but the rings change. After the foundations come the core services (workflows, object storage, the admin service) and the business flow (leads, email, intake, pricing, proposals, agreements, e-signature, payments, client operations, then login and the portal). Cloud runtime and operations (Cloud Run, edge routing, IAP, production deployment, observability, backups) follow them. This replaces the ring order in "Prioritize from the core of the platform outwards" (2026-12-10) and "Put MVP work first, core-outwards within it" (2026-12-11); putting `MVP` tickets first stays. The order is in the `github-project` skill.

**Why:** the owner wants the business services and workflows built first. The local-first rule makes that possible: they run with `make dev` or `make up`, using local implementations and fakes, so they don't need the cloud work.

**What it means:** Todo holds the locally buildable business flow tickets, and cloud-only tickets wait in Backlog, including cloud-only sub-issues of a parent in Todo. Nothing new is deployed until the cloud ring starts, so problems that only show up on GCP will surface later.

## 2026-12-12: One database per service, migrated by hand per environment

**Decision:** each service with a database has its own, named after it (`lead`), on the environment's Postgres server. Its migrations are plain SQL files in `services/<name>/migrations`, applied by hand with `make migrate` (local), `make migrate-dev` and `make migrate-prod`, which cover every service. Local is the docker-compose Postgres; dev and prod are Neon, from connection strings in `.env`. (#322)

**Why:** one script over `psql` is enough while there are few tables, and the owner wants to choose when each environment changes. The alternative was goose built into each service's binary, with a check at startup (PR #516): more code and wiring than the platform needs yet.

**What it means:** migrate dev, check it, then migrate prod, before deploying code that needs the change. There is no automatic rollback: write a new migration that undoes the change. Running migrations in the deploy stays open in #180. This changes "Local runs never use Neon" in one way: the `-dev` and `-prod` make targets reach Neon from your machine, but services run locally still don't.

## 2026-12-11: Put MVP work first, core-outwards within it

**Decision:** the board puts every `MVP` ticket, parent or sub-issue, above every other ticket, so each status column starts with MVP work. Each group keeps the core-outwards ring order (foundations first, AI agents and plugins last), with each parent followed by its sub-issues. The `epic: system` node tickets stay last. This replaces the order in "Prioritize from the core of the platform outwards" (2026-12-10); the rings themselves stay. The MVP scope was re-checked against the system architecture at the same time: the lead service and lead dashboard, the admin service's client accounts, the workflow engine core with Postgres-backed runs, staff access through IAP and the edge routing decision, and the pricing, written plan and exit terms (with their legal review) joined it; embedded video calls and the consultant task queue left it. The prospect workspace and the client request pipeline stay out: the first written plan is drafted by hand from discovery.

**Why:** with every ticket on the board, core-outwards put hundreds of non-MVP tickets (API contracts, audit logging, delivery tooling) ahead of what a first client needs. Ordering the rings inside the MVP still builds each piece on finished work beneath it, without delaying the first signed client.

**What it means:** pick work from the top of the board. A new parent goes in its ring, in the MVP group if it carries the `MVP` label. Adding or removing the label moves it between the groups, so re-run the order after any label change.

## 2026-12-11: Gate releases on the Playwright sanity suite, with a free soft gate

**Decision:** every PR into `main` runs the whole Playwright suite as the **Release QA** check ([release-qa.yml](../.github/workflows/release-qa.yml)). On failure the workflow turns the PR back into a draft, which GitHub won't merge, comments with the failing tests by ticket, and triages them on the board like the nightly run: tickets in QA go back to In Progress, and regressions in Done features get a `BUG:` ticket. A later passing run says the release can be marked ready; the workflow never marks it ready or merges.

**Why a soft gate:** the repo is private on GitHub Free, which has no branch protection or rulesets, so GitHub can't make a check required. GitHub Pro (about $4 a month) would allow a hard gate. A draft is the strongest block available for free. The owner can still mark a held release ready by hand, so marking it ready is a deliberate override, not an accident.

**What it means:** the Release QA check is the QA process for releases. Tests name the ticket they verify (`@ticket-N`), so a failure lands on the right ticket. `make web-e2e` runs the same suite locally. If the repo moves to GitHub Pro or goes public, make Release QA a required check on `main` (with the checks in #53) and keep the draft step as the visible signal.


## 2026-12-10: Lay the monorepo out by kind of component, with one staff app

**Decision:** each kind of component has one top-level folder, built, tested and deployed the same way as the others in it. A folder is created when its first component arrives, not before.

| Folder | Holds | Built and deployed as |
|---|---|---|
| `services/<name>/` | Go services, one module each in `go.work` | the shared `services/Dockerfile`, on Cloud Run |
| `apps/<name>/` | static web apps (React, TypeScript, Vite), npm workspaces | a static build, on Cloud Storage |
| `packages/<name>/` | TypeScript shared by two or more apps (API client, UI) | built with the apps that use it |
| `agents/<name>/` | AI agents in Go | binaries run by the home lab's agent runner |
| `homelab/<part>/` | code and config that run on the home lab, not in GCP | Bash and Go, set up on the home lab machines |
| `pkg/` | Go shared by two or more services | built into the services |
| `infra/terraform/` | all GCP infrastructure | Terraform roots, applied by CI |

Each component in [system-architecture.md](system-architecture.md) has a place:

- **Services:** `gateway`, `workflows` (the integrations service), `website` (the consultancy web service behind the public site: Contact Us and intake), `lead` (with the leads DB), `portal` (the customer portal, with the client request pipeline), `admin`, `email`, `llm-gateway`, `export` (the client data export job, a Cloud Run job), `homelab` and `iot`. Documenso has no folder: Terraform deploys its upstream image.
- **Apps:** `site` (the public website, today's `web/`), `staff` (one app behind IAP for staff, with a section for each dashboard: lead, integrations, home lab admin and system monitor), `portal` (the customer portal's UI) and `web-plugin` (the AI web plugin, a browser extension).
- **Agents:** `leads`, `content` (social media), `images`, `research` and `rnd`.
- **Home lab:** `tunnel` (the reverse SSH tunnel and relay), `workers`, `models` (serving the open-source models) and `iot` (the micro-lab network and devices).

**Why:** the platform is growing from one service and one web app into about a dozen services, several apps, agents and home lab code. Grouping by kind lets the Makefile, CI, `make dev` and the scaffolding skills loop over each folder, so adding a component doesn't mean editing shared files. Two other layouts were considered:

- **By domain** (`domains/lead/{service,dashboard,agent}`) keeps related code together, but mixes Go and TypeScript in every folder, so each build, CI job and skill has to handle every kind.
- **Minimal change** (keep `web/`, make the dashboards routes in it) is the least work, but ships the public site and the IAP-protected staff dashboards as one bundle.

The four dashboards are one staff app, not four: one build, one bucket and one IAP sign-in for the same people. A dashboard can be split out later if it needs different access.

**What it means:** `web/` moves to `apps/site/`, and the Makefile, CI, Dockerfiles and docker-compose follow (#291). The add-go-service and add-web-page skills scaffold into these folders, and add-web-page can start a new app (#293). The system architecture shows the dashboards as sections of one staff app.

## 2026-12-10: Prioritize from the core of the platform outwards

**Decision:** the board is ordered from the core of the platform outwards, in rings: foundations; runtime and access (including login); core platform services (workflows, storage, observability, backups, audit logging, the admin service); the core business domain (lead service, customer portal, request pipeline, proposals, agreements, payments); delivery; the client-facing surface (website, timeline, demos, video calls); growth tooling; the home lab; and AI agents and plugins. The `epic: system` node tickets stay last. The order is in the `github-project` skill.

**Why:** the earlier order followed the MVP path to win and sign a client, which pulled peripheral pieces such as the website and video calls ahead of the services they depend on. Building the core first means each ring builds on finished work beneath it.

**What it means:** pick work from the top of the board. A new parent goes in the ring it belongs to, not by how soon a client sees it. The `MVP` label still marks what the MVP needs, but it no longer sets the order.

## 2026-12-06: System architecture diagrams, with a ticket per node

**Decision:** [system-architecture.md](system-architecture.md) draws the whole system as an overview and one diagram per layer, built from the whiteboards in [initial-architecture.md](initial-architecture.md) and the decisions here. Each node has one ticket in a new `epic: system`, grouped by layer. A node ticket holds the node's spec as acceptance criteria and lists the tickets that build it; those keep their own epics.

**Why:** the whiteboards are separate views (VPC, internal apps, delivery, L2C, B2B), and no one place showed how they fit together or which work builds each part. The other option, moving the existing tickets into `epic: system`, would have emptied platform init, platform and home lab and reshuffled the priority order.

**What it means:** a PR that adds, removes or changes a node updates its diagrams, the node catalog and the node's ticket. The whiteboards doc stays as the record of the whiteboards.

## 2026-12-05: Re-plan around the B2B flow, one service per domain and a home lab

**Decision:** the platform follows the owner's architecture whiteboards, drawn in [initial-architecture.md](initial-architecture.md):

- One Go service on Cloud Run per domain (lead, customer portal, consultancy web, admin, home lab, IoT), with static dashboards on Cloud Storage.
- The existing `workflows` service is the whiteboards' "integrations service". It keeps its name; there is no separate integrations service.
- A home lab (open-source models, workers, agents, IoT) connects to GCP through a free-tier Compute Engine relay, IAP and a reverse SSH tunnel.
- Each managed-hosting client gets its own `<client>-dev` and `<client>-prod` GCP projects and its own repos, which are transferred at offboarding.
- E-signatures stay on self-hosted Documenso (#230).
- The project board gets two new epics: `epic: delivery` (split out of operations) and `epic: home lab`. The old lifecycle tickets are re-mapped, not closed; the lead service replaces the separate open-source CRM (#16).

**Why:** the business model changed. An offshore client operations team and a sales closer do the selling, helped by AI agents for research, outreach and content. Delivery runs on Claude Code skills and subagents. The earlier plan of a gateway, one generic workflows service and automated sales steps didn't match that.

**What it means:**

- How traffic reaches the dashboards and services, and whether the gateway stays, is still open (#294). A global load balancer costs about $18/month, so it needs the owner's approval.
- The repo layout changes to fit (#289).
- CLAUDE.md holds only standards. Where work stands is on the board.

## 2026-11-28: Neon Postgres for the primary database

**Decision:** the services use Postgres. In dev and prod it's [Neon](https://neon.com)'s free plan, with one Neon project each for dev and prod. Locally it's the docker-compose Postgres (`make up`), never Neon. (#173, #174)

**Why:** the services need a relational database at $0, and Cloud SQL, Google's managed Postgres, isn't free. These were the options:

| Option                           | Cost                                                       | Trade-offs                                                                                                                                                                |
| -------------------------------- | ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Cloud SQL                        | About $9/month per instance, so about $18 for dev and prod | Managed and inside GCP, but not free                                                                                                                                      |
| Postgres on the free e2-micro VM | $0 (one VM per billing account)                            | We'd run backups, upgrades and security ourselves, and the one free VM would be shared by dev and prod                                                                    |
| Neon free plan                   | $0                                                         | Managed Postgres with backups. It scales to zero when idle, so the first connection after a quiet spell takes a few seconds, and the free plan limits storage and compute |
| Supabase free plan               | $0                                                         | Like Neon, but a free project is paused after a week without use                                                                                                          |
| Firestore                        | $0 within its free quota                                   | A document database, so no SQL or joins, and the data model would change                                                                                                  |

Neon is plain Postgres, so the same driver and SQL work locally and in the cloud, and moving to Cloud SQL later is a change of connection string.

**What it means:**

- Each environment's connection string is in its `database-url` secret in Secret Manager. Terraform creates the secret without a value, admins add the value with gcloud, and services read the `latest` version. See "Database connection strings" in the README.
- The Neon projects themselves are made by hand in the Neon console, not with Terraform.
- Neon accepts connections from anywhere, but only with the password, over TLS (`sslmode=require`).
- Services wait up to 30 seconds for the first connection, to cover Neon waking up.
- A service that uses the database fails `/readyz` while the database is unreachable.
- Staying within the free plan's limits matters: anything paid needs the owner's approval first.
