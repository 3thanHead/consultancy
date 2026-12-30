# consultancy

Consultancy platform: finds leads, books appointments, handles contract e-signature, and serves a customer-facing web app.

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
├── apps/                # everything that runs: one folder per project
│   ├── agents/          # Go: every AI agent, built with ADK
│   ├── gateway/         # Go: public API, proxies to internal services
│   ├── homelab-workers/ # Go: on a home lab worker, Ollama behind a token
│   ├── intake/          # Go: the site's intake form, which makes leads
│   ├── lead/            # Go: leads: source, stage, company and contact
│   ├── workflows/       # Go: business process state machine
│   ├── site/            # web: the public website
│   ├── staff/           # web: the staff dashboards
│   └── agents-web/      # web: chat with the agents, for staff
├── packages/            # code shared by two or more apps
│   └── go/              # Go library (config, logging, server)
├── infra/docker/        # shared image builds: go.Dockerfile, web.Dockerfile
├── package.json         # npm workspace root for apps/ and packages/
├── infra/terraform/     # projects/, environments/<env>/, modules/ (GCP)
├── docs/system-architecture.md # the whole system: diagrams, flows, node catalog
├── docs/initial-architecture.md # the original whiteboards (Mermaid)
├── docs/business-process.md  # client journey, request pipeline, revenue model
├── docs/decisions.md    # why the platform is built the way it is
├── docs/brand/          # the Link & Signal brand: logo files, colours, type
├── .claude/skills/      # Claude Code project skills
├── .github/workflows/   # CI
├── docker-compose.yml
├── go.work
└── Makefile
```

The public site and everything we publish use the Link & Signal brand: its logo files, colours, type and usage rules are in [docs/brand](docs/brand/README.md).

Everything that runs is a project in `apps/`, and everything shared is in `packages/` ([decisions](docs/decisions.md), 2026-12-12). The manifest says what a project is: a `go.mod` makes it a Go service, a `package.json` a web app. Names are unique across `apps/`:

| Kind | Folder | Examples |
|---|---|---|
| Go service on Cloud Run | `apps/<name>/` | gateway, workflows, lead, website, portal, admin, homelab |
| Web app on Cloud Storage | `apps/<name>/`, or `apps/<service>-web/` when a service has that name | site (the public website), staff (one app for every staff dashboard), agents-web (chat with the agents), portal-web |
| AI agent (ADK for Go) | `apps/agents/internal/agents/<name>/`, all in one agents app | hello, leads |
| Code that runs on the home lab | `apps/homelab-<part>/` | homelab-tunnel, homelab-workers |
| Go shared by two or more services | `packages/go/` | config, logging, server, storage |
| TypeScript shared by two or more web apps | `packages/<name>/` | API client, UI components |

Scaffold a service with the `add-go-service` skill and a page, staff dashboard or app with `add-web-page`. The Makefile, `make dev`, CI and the Cost check find every service and app on their own, so a new one needs no edits to shared files beyond `go.work`, `package-lock.json` and docker-compose.

## Prerequisites

Go 1.27+, Node 24+, Terraform 1.9+, Docker (optional, for `make up`).

## Getting started

Everything runs locally. No GCP account or Docker is needed.

```sh
make setup          # install deps
cp .env.example .env  # optional; make loads it
make dev            # all services + web apps, Ctrl-C stops all
                    #   site     http://localhost:5173 (each app sets its own port)
                    #   staff    http://localhost:5174
                    #   agents   http://localhost:5175 (agents-web)
                    #   gateway  http://localhost:8080

make help           # list all commands
make run-workflows  # run a single service (:8081)
make up             # optional: full stack + Postgres in Docker (site on :3000, staff on :3001, agents-web on :3002; agents on the AGENTS_MODEL in .env); needs psql
make ci             # lint + test + build + security (same as CI on every PR)
```

### End-to-end tests

Playwright tests each web app in a real browser against the local stack: every Go service and every app's dev server, with no GCP. Each app keeps its tests in `apps/<name>/e2e/*.spec.ts`, and [playwright.config.ts](playwright.config.ts) gives every app with an `e2e/` folder its own project, on the port in its `vite.config.ts`, and waits for every service; a new app or service needs no change to it.

```sh
make web-e2e-install                 # once per Playwright version: the Chromium it drives
make web-e2e                         # starts the stack (or reuses a running `make dev`) and runs every test
make web-e2e E2E_ARGS="--project site --headed"   # one app, with the browser visible
```

Every test names the ticket whose feature it checks, with a tag: `test("…", { tag: "@ticket-N" }, async ({ page }) => …)`. `make web-lint` (and CI's Web frontend job) fails on a test without one ([scripts/e2e-tags.sh](scripts/e2e-tags.sh)). When tests fail in the nightly run or the release gate, each failing test is listed with its ticket and the ticket's board status ([scripts/e2e-failures.sh](scripts/e2e-failures.sh)), so that ticket can be reopened or a bug filed against it.

They don't run on PRs into `develop` (they take minutes; run `make web-e2e` yourself while building a feature). CI runs them in two places only: the **Nightly sanity** run on `develop` (below) and the **Release QA** check on every PR into `main` (see Branching and environments). Both upload the HTML report, traces and screenshots as the `playwright-report` artifact on failure (kept 7 days); open a trace with `npx playwright show-trace`. In CI each test gets one retry, so a test that passes on retry is reported as flaky, not failed.

The **Nightly sanity** workflow ([sanity.yml](.github/workflows/sanity.yml)) runs every test against `develop` at 07:00 UTC and turns each failure into board work ([sanity-triage.sh](.github/scripts/sanity-triage.sh)), by the failing test's ticket tag:

- ticket in **QA**: moved back to **In Progress**, with a comment naming the failing tests and linking the run;
- ticket **Done**: a regression, so a `BUG: <test title>` ticket opens in **Todo**, labelled `bug` and the feature's epic, with a link to it (if it's already open, it gets a comment instead);
- any other status: work is under way, so it's left as is and listed in the summary.

The run fails when a test fails, so GitHub also emails its failed-run notice. The schedule runs from `main` (GitHub's rule), so it starts after the next release; run it by hand from the Actions tab before then. It edits the board with the `PROJECT_TOKEN` secret. It costs about 3 Actions minutes a night, inside the private-repo free minutes.

## Branching and environments

Work happens on feature branches off `develop`. Each branch maps to one environment, and CI deploys on merge:

| Step | Branch | What CI does | Tickets |
|---|---|---|---|
| Feature PR, open | `feature/*` → `develop` | Plans every root; review and cost check | In Review |
| Feature PR, merged | `develop` | Applies `environments/dev` to the dev project; pushes the images | QA: verify in dev |
| Release PR, merged | `develop` → `main` | Applies `projects`, then `environments/prod` | QA → Done if Release QA passed on the merged commit; otherwise stay in QA. Each gets a release comment |
| QA passed outside a release | | | Moved to Done by hand |

- A release PR is `develop` → `main`. Its description lists the infrastructure changes it will apply. Merging it is the approval for production.
- Every PR into `main` gets the **Release QA** check ([release-qa.yml](.github/workflows/release-qa.yml)): the whole Playwright suite against the local stack built from the PR. On failure the PR goes back to draft, which GitHub won't merge, with a comment listing the failing tests by ticket; failing tickets in QA go back to In Progress and regressions get a `BUG:` ticket, as in the nightly run. Fix on `develop`, and a passing run comments that the release can be marked ready. The workflow never merges. It's a soft gate because GitHub Free has no branch protection ([decisions](docs/decisions.md)).
- `main` never applies dev, and nothing is committed to `main` directly.
- A merge to `develop` also builds every service's and web app's container image and pushes it to dev's Artifact Registry, tagged with the commit SHA ([images.yml](.github/workflows/images.yml)). The images are the ones `docker-compose.yml` builds; PRs that touch them build them without pushing. The same run then deploys the merge's `site` and `gateway` images to dev's site (see "Dev's site"). The other images don't run anywhere yet (#47), and a release's images don't reach prod yet.

### Rollback

Roll back by reverting in Git and letting CI apply the result. Don't change GCP by hand: the weekly drift check flags it, and the next apply would undo it.

- **Dev:** revert the PR on GitHub ("Revert" on the merged PR, or `git revert -m 1 <merge commit>` on a branch), open the revert as a PR into `develop` and merge it. CI applies the previous state to dev.
- **Production:** revert on `develop` as for dev, then release. If `develop` holds other work that isn't ready for production, branch off `main` instead, open the revert as a PR into `main` and merge it, then merge `main` back into `develop` so the two don't diverge.
- **Reverts that delete or replace resources** (undoing an added resource, say): the apply refuses them. Check the plan in the job summary, then run the [Terraform workflow](.github/workflows/terraform.yml) by hand on that branch with **allow_destroy** ticked.
- **An apply that fails partway:** Terraform records what it finished in state. Re-run the job if the error was temporary (an API timeout); otherwise fix forward with a new PR. Never apply from your machine.
- **State:** the state bucket is versioned and keeps the last 10 versions of each root's state. Restoring an old version is a last resort for a corrupted state, done by the owner; reverting the code is almost always the right fix.

After any apply, check its job summary shows the plan you expected. The weekly drift check then confirms GCP matches the code; a manual run on `develop` or `main` applies, so don't use one just to check.

## Code review

Every non-draft PR into `develop` gets an automatic review from Claude Code ([claude-review.yml](.github/workflows/claude-review.yml)). Once CI finishes, it checks the PR against `CLAUDE.md` and the skills, and looks for bugs, for breaks the change causes elsewhere in the platform (callers, API contracts, env vars and config, build and deploy files, data and migrations, workflow templates, weakened tests), and for code smells that will cause failures later. It confirms each suspected issue before reporting it, posts an inline comment for every important finding, and posts its summary (with nits and the CI result) as a comment-only PR review on the reviewed commit, so each run shows on the Conversation tab and notifies the owner. Release PRs into `main` aren't reviewed, because their code was reviewed on the way into `develop`. It runs on the owner's Claude subscription, so there's no per-use API cost.

Setup (once, by the owner):

1. Install the [Claude GitHub App](https://github.com/apps/claude) on this repo.
2. Run `claude setup-token` (Pro or Max) and store the token: `gh secret set CLAUDE_CODE_OAUTH_TOKEN --repo 3thanHead/consultancy`.

Until the secret exists, the review skips itself. The action also only runs when the workflow matches the copy on `main`, so reviews start once it has been released.

## Cost check

Every non-draft PR into `develop` that changes Terraform, anything in `apps/` or `packages/`, or the workflows also gets a cost check from Claude Code ([cost-check.yml](.github/workflows/cost-check.yml)). It reads the change against the free-tier catalog in the `infra` skill and writes a `## Cost check` section in the PR description, next to the review's, with a verdict, an estimated monthly cost and each billable change, with its usage assumption and pricing link. It also estimates the whole monthly bill from the code, before and after the PR, in a table by project (dev and prod, plus the shared admin project if it ever costs anything), with a row for any other paid service the code uses, by name. These are estimates at realistic use, not actual spend, and free limits apply once across the billing account. Neon has its own table of actual cost (below). It replaces the section on later pushes.

| Verdict | Check |
|---|---|
| No cost | Passes |
| Free tier: billable, but realistic use stays within free limits | Passes |
| May cost money, or it can't tell | Fails until the owner adds the `cost approved` label |

The label approves the estimate shown in the section. If a later push changes the estimate, the check removes the label and the owner approves again. The [gate script](.github/scripts/cost-check.sh), taken from the base branch so a PR can't change it, writes the section and passes or fails the check from its first line. The verdict comes from Claude reading code the PR's author wrote, so it backs up the owner's review rather than replacing it.

**Neon's actual cost.** Below the estimate, the section shows what the Neon dev and prod branches have really used and cost this billing period, read from Neon's API by [neon-usage.sh](.github/scripts/neon-usage.sh) on every check, and the whole project's use of the plan limits that the two share. On the Free plan the cost is $0, and ⚠️ marks a limit that is 80% used, because Neon suspends the project, dev and prod together, when it reaches one. On a paid plan the cost is worked out from usage and Neon's rates. To turn it on, from the [Neon console](https://console.neon.tech):

1. Create an API key and save it: `gh secret set NEON_API_KEY`. Only the step that reads usage gets it.
2. Open the project's **Branches**, copy the ID of the dev and the prod branch (each starts with `br-`), and save them: `gh variable set NEON_DEV_BRANCH_ID` and `gh variable set NEON_PROD_BRANCH_ID`.

Each command prompts for the value. The script finds the project from the branches. A **project-scoped** key (the organization's **Settings** > **API keys**) is the safest, because it can't delete the project; if the section then says it couldn't read the usage, also save the project ID with `gh variable set NEON_PROJECT_ID`.

Until then, the section says what isn't tracked.

Each report sits between `<!-- name:start -->` and `<!-- name:end -->` markers in the description ([pr-section.sh](.github/scripts/pr-section.sh)), and the rest of the description is left alone. When editing a PR description, keep those sections.

It uses the same `CLAUDE_CODE_OAUTH_TOKEN` secret as the code review, but signs in to GitHub with the workflow's own token rather than the Claude GitHub App, so it runs even while `cost-check.yml` differs from `main` (the App refuses a workflow that doesn't match `main`'s copy). It also runs on release PRs into `main`, since merging one applies the shared `projects` root and prod: the release's section shows the cost of everything it ships, and a "May cost money" release needs the `cost approved` label too.

## Board status

The [Board status workflow](.github/workflows/board-status.yml) keeps the project board in step with pull requests, from the tickets each PR closes with `Closes #N`, `Fixes #N` or `Resolves #N`. Tickets a PR only `Refs` keep their status:

| Pull request | Ticket status |
|---|---|
| Into `develop`, opened or marked ready | In Review |
| Into `develop`, merged | QA |
| Into `develop`, turned into a draft or closed without merging | Back to In Progress (from In Review only) |
| Release into `main`, merged | Each open ticket the released PRs close gets a comment naming the release. If the Release QA check passed on the merged commit, tickets in QA move to Done, and so does a parent in QA whose open sub-issues are all Done; the board then closes them. Otherwise nothing moves, and the ticket goes to Done by hand once it passes QA |

A ticket stays In Review while another open PR closes it. A PR that closes a ticket in QA (a fix after QA fails, say) moves it back to In Review. When every sub-issue of a parent reaches QA or Done, the parent moves to QA too. Done tickets never move.

Setup (once, by the owner): the workflow's own token can't edit a user-owned project, so create a [personal access token (classic)](https://github.com/settings/tokens) with the `project` and `repo` scopes and store it: `gh secret set PROJECT_TOKEN --repo 3thanHead/consultancy`. Until the secret exists, the workflow skips itself.


## Infrastructure (GCP free tier)

Infrastructure is applied by CI. The [Terraform workflow](.github/workflows/terraform.yml) plans every PR that touches `infra/terraform/`. Each root applies from one branch only: a merge to `develop` applies `environments/dev`, and a merge to `main` applies the shared `projects` root and `environments/prod`. Every other run plans. Each root is a separate job, with its own check and its own PR comment showing its plan. Merging is the approval (into `develop` for dev, the release PR into `main` for the shared root), so every infrastructure PR must show its plan and cost. Each apply runs the exact plan it prints, and refuses a plan that deletes or replaces anything unless the workflow is run by hand with **allow_destroy** ticked. A weekly scheduled run fails if any root has drifted from its code (`main` for `projects` and prod, `develop` for dev).

- `infra/terraform/projects/` is the shared root. It holds the admin project (`consultancy-admin-960073`), one GCP project per environment (`consultancy-dev-960073` and `consultancy-prod-960073`), the domain's DNS zones (see "Domain and DNS"), a $1/month budget alert, Terraform's service accounts, GitHub's keyless sign-in, and the state bucket. The admin project holds what the consultancy runs once and shares between dev and prod: what Terraform runs on, and shared operations such as the domain and its DNS. What runs per environment (services, databases, secrets) stays in dev and prod.
- `infra/terraform/environments/dev/` and `environments/prod/` are the per-environment roots. Both use `infra/terraform/modules/environment/`: an Artifact Registry Docker repo in a free-tier region, with a cleanup policy that keeps it small (the 0.5 GB free limit is shared by both), and the `database-url` secret in Secret Manager (see "Database connection strings").

**Dev's site:** the public site runs on Cloud Run in the dev project, with the gateway beside it, behind a Google sign-in (IAP). Only the people in the `TF_VAR_DEV_USERS` secret can open it: a JSON list such as `["user:you@example.com"]`, of accounts in our Google organization. After changing the secret, run the Terraform workflow by hand on `develop`; removing someone needs **allow_destroy** ticked. The address is the `site_url` output at the end of dev's Terraform run. Prod has no site until the launch ([decisions](docs/decisions.md)).

Resources are added when they are needed, not as placeholders. See [.claude/skills/infra/SKILL.md](.claude/skills/infra/SKILL.md) for the free-tier catalog and the cost-approval rule.

**Credentials:** there are no keys. Terraform runs as one service account per root, all in the admin project, and GCP lets each one be used only from the branch that applies its root:

| Service account | Can do | Used by |
|---|---|---|
| `terraform-shared` | Owner of the admin, dev and prod projects; links billing and manages the budget | CI applies of `projects`, from `main` only |
| `terraform-dev` | Owner of the dev project; writes only the `environments/dev/` state | CI applies of `environments/dev`, from `develop` only |
| `terraform-prod` | Owner of the prod project; writes only the `environments/prod/` state | CI applies of `environments/prod`, from `main` only |
| `terraform-plan` | Reads everything, changes nothing | Pull requests, drift checks, and the people in `admins` |

- Run `make auth` to sign in with your own Google account. It sets up gcloud and Terraform to act as `terraform-plan`, so you can plan any root but not apply. Only the people in the `admins` list in `terraform.tfvars` can impersonate it. To add or remove an admin, change the list (and the `TF_VAR_ADMINS` secret) and release it to `main`.
- Applies run only in CI. GitHub signs in through Workload Identity Federation, which works only for workflows in this repo.

State is in the `consultancy-admin-960073-tfstate` bucket, with one prefix per root.

To plan locally:

```sh
make auth
cp infra/terraform/projects/terraform.tfvars.example infra/terraform/projects/terraform.tfvars   # then fill it in
make tf-init tf-plan TF_DIR=infra/terraform/projects
make tf-init tf-plan
```

### Migrations

Each service with a database has its own, named after the service (`lead`), on the same Postgres server. Its migrations are plain SQL files, `apps/<name>/migrations/NNNN_<what>.sql`, and you apply them by hand ([scripts/db.sh](scripts/db.sh), which needs `psql`):

| Environment | Migrate | Check the connection and migrations | Connection string in `.env` |
|---|---|---|---|
| Local (Docker; `make db-up` starts it) | `make migrate` | `make db-check` | `DATABASE_URL` |
| Neon dev | `make migrate-dev` | `make db-check-dev` | `NEON_DEV_DATABASE_URL` |
| Neon prod | `make migrate-prod` | `make db-check-prod` | `NEON_PROD_DATABASE_URL` |

- Each target covers every service's database, and migrating creates any that are missing. Migrate dev and check it before prod; `make migrate-prod` asks you to type `prod` first.
- The local targets refuse a server that isn't on this machine. End a Neon string at `?sslmode=require`.
- Each file runs in one transaction and is recorded in the database's `schema_migrations` table, so running it again is safe.
- Add a new file to change a schema; never edit one that has merged. There's no automatic rollback: write a new migration that undoes the change.

### Database connection strings

Locally, every service uses the docker-compose Postgres (`make up`, `postgres://app:app@localhost:5432/consultancy`), never a cloud database; only the `-dev` and `-prod` make targets above reach Neon from your machine. Dev and prod are two branches of one Neon project (#173), and each environment's connection string is kept in its GCP project's `database-url` secret in Secret Manager:

- Terraform creates the secret, but not its value, so the string never lands in Terraform state or in git.
- Services read its `latest` version, through the `database_url_secret` output of each environment root, so a new version takes effect the next time they start.
- Admins can add, disable and destroy versions, but can't read them (`roles/secretmanager.secretVersionManager`, granted in the `projects` root).

To get the string, open the Neon console, click **Connect**, pick the dev or prod branch, and copy the connection string (pooled, starting `postgres://` and ending `?sslmode=require`). It includes the password, so copy it straight into the prompt below, not into a file.

To set or rotate a value, once the secret exists (after the environment's apply), sign in as yourself: `make auth` impersonates the read-only planner, which can't add versions. The string is read from your terminal, so it doesn't end up in your shell history:

```sh
gcloud config unset auth/impersonate_service_account
read -rs DB_URL   # paste the Neon connection string, then Enter
printf '%s' "$DB_URL" | gcloud secrets versions add database-url --project=consultancy-dev-960073 --data-file=-   # or consultancy-prod-960073
unset DB_URL
make auth   # back to the planner
```

The free tier covers 6 active secret versions across the billing account, so after rotating, destroy the old version: `gcloud secrets versions destroy OLD_VERSION --secret=database-url --project=...`.

### Gemini API key

There is none, and the agents no longer support Gemini: it was removed from the code on 2026-12-20, and the hosted model for customer work is OpenAI's `gpt-6-luna` (agents README, "The model"). The unbilled project that held the old key, `consultancy-agents-960073`, was removed (#539). **Never create a Gemini key in the admin, dev or prod project**: Gemini bills the project a key comes from, and those three have billing. See decisions.md (2026-12-13) for how the old setup worked.

### Domain and DNS

The consultancy's domain is **linkandsignal.com**. It's shared by dev and prod, so it's registered in the admin project, and its DNS zone lives there (`infra/terraform/projects/dns.tf`):

| Zone | Project | Holds | Managed by |
|---|---|---|---|
| `linkandsignal.com` | `consultancy-admin-960073` | Prod's records, and what the whole consultancy shares (email, ownership checks) | The `projects` root, from `main` |
| `dev.linkandsignal.com` | `consultancy-dev-960073` | Dev's records, handed over from the main zone with an NS record | Created by the `projects` root; dev's records come from the dev root, from `develop` |

DNSSEC is on for both, and the main zone vouches for the dev zone with a DS record. The two zones cost about $0.40 a month, plus $0.40 per million queries (approved, #533).

**Buying the domain** is done by hand, once, after the `projects` root has applied from `main`, so that the zone exists. The domain fee (about $10–20 a year) is charged to the billing account, so expect the $1 budget alert that month. In the console, open **Cloud Domains** in `consultancy-admin-960073`, choose **Register domain** and search for `linkandsignal.com`. Then:

1. **DNS:** choose **Use Cloud DNS** and the zone `linkandsignal-com`, with **DNSSEC** on.
2. **Privacy:** keep **privacy protection** on, so your contact details aren't published.
3. **Contact details:** yours, as the owner.
4. Check the yearly price, and register.

Auto-renew and the transfer lock are on by default; leave them on. Then check that the domain uses the zone's name servers (the `domain_name_servers` output of the `projects` root):

```sh
gcloud domains registrations describe linkandsignal.com --project=consultancy-admin-960073 --format='value(state,dnsSettings.customDns.nameServers,dnsSettings.googleDomainsDns)'
dig +short NS linkandsignal.com
```

To move the domain to another registrar later: unlock it, get its authorization code (`gcloud domains registrations get-authorization-code`), and start the transfer there. That's allowed 60 days after it's bought.

### Security scan

CI's **Security scan** job runs on every PR and push to `develop` and `main`, with one step per area. A finding doesn't fail the check, except a committed secret: on a PR, the job requests changes in a "## Security scan" review that names the scans, the commit and the end of each log, and it dismisses that review once a later push scans clean. On a push to `develop` or `main` it leaves a warning and a job summary instead ([security-review.sh](.github/scripts/security-review.sh)). `make security` runs the same scans locally (it's part of `make ci`) and needs only Go and npm, with network access for the vulnerability databases.

| Step | Tool | Flags | Fix |
|---|---|---|---|
| Secrets | gitleaks (`make secrets-scan`) | a secret in any commit (this one also fails the check) | [Leaked secrets](#leaked-secrets) |
| Go dependencies | govulncheck (`make go-vulncheck`) | a known vulnerability in a Go module or the Go version that the code calls | update the module (`go get MODULE@FIXED && make go-tidy`) or the Go version in `go.work` and the `go.mod` files |
| Web dependencies | npm audit (`make web-audit`) | a high or critical advisory in any web package, dev tools included (they run in CI) | `npm audit fix` (at the repo root); never `--force` without checking the major upgrade |

Private repos don't get GitHub's own code and secret scanning (CodeQL and secret scanning need paid Advanced Security), so these checks stand in for them.

### Leaked secrets

The Security scan (above) runs [gitleaks](https://github.com/gitleaks/gitleaks) over the whole git history, fails on any committed secret and requests changes on the PR. Run it alone with `make secrets-scan`; findings are redacted in the output.

If a secret reaches a commit that has been pushed, treat it as compromised, even if the commit is removed later:

1. **Revoke it at the source first.** Generate a new value where the secret comes from (for the database, reset the role's password in the Neon console), so the leaked one stops working.
2. **Store the new value** as a new Secret Manager version (the commands above). Services read `latest`, so restart or redeploy the ones that use it.
3. **Destroy the old version** with `gcloud secrets versions destroy`, which also keeps within the free tier.
4. **Take it out of the code.** Read it from an env var with `config.SecretString` instead, with a local value in `.env`. Don't rewrite shared history: the value is already revoked.
5. **Let the scan pass again.** Add the finding's fingerprint (`commit:file:rule:line`, printed by gitleaks) to `.gitleaksignore`, with a comment saying when it was revoked.
6. **Check for misuse** in the provider's access logs since the commit was pushed, and note what happened on the ticket.

A false positive (a test value or example, not a real secret) gets a `gitleaks:allow` comment on its line, or its fingerprint in `.gitleaksignore`.

### One-time setup

This is done once, by the owner, from `main` after a release that includes this setup. Until it is done, the Terraform workflow is skipped. Run it as yourself: none of Terraform's service accounts exist yet. Steps marked **(move)** are only for moving off the earlier setup, which kept the service account and the state in the dev project; skip them on a fresh setup.

Values you need, and where to find them:

| Value | Where to find it |
| --- | --- |
| `ORG_ID` | `gcloud organizations list` (the `ID` column), or `org_id` in your `infra/terraform/projects/terraform.tfvars` |
| `BILLING_ACCOUNT` | `gcloud billing accounts list` (the `ACCOUNT_ID` column, such as `XXXXXX-XXXXXX-XXXXXX`), or `billing_account` in `terraform.tfvars` |
| Admins | `admins` in `terraform.tfvars`: each person's Google login, as `user:EMAIL` |
| GitHub sign-in (step 7) | Created in step 5; `terraform -chdir=infra/terraform/projects output -raw github_workload_identity_provider` prints it |
| Neon connection strings | Neon console → **Connect** → the dev or prod branch → copy the connection string (see "Database connection strings") |

If you have no `terraform.tfvars` yet, copy `terraform.tfvars.example` and fill it in from the commands above.

1. Sign in as yourself, with no impersonation:
   ```sh
   gcloud config unset auth/impersonate_service_account
   ```
2. Create the admin project, enable the APIs Terraform calls there, and create the state bucket. Terraform imports the project and the bucket and manages them afterwards. Then set the admin project as your quota project:
   ```sh
   gcloud projects create consultancy-admin-960073 --organization=ORG_ID --name="Admin"
   gcloud billing projects link consultancy-admin-960073 --billing-account=BILLING_ACCOUNT
   gcloud services enable --project=consultancy-admin-960073 billingbudgets.googleapis.com cloudbilling.googleapis.com \
     cloudresourcemanager.googleapis.com iam.googleapis.com iamcredentials.googleapis.com serviceusage.googleapis.com \
     storage.googleapis.com sts.googleapis.com
   gcloud storage buckets create gs://consultancy-admin-960073-tfstate --project=consultancy-admin-960073 \
     --location=us-central1 --default-storage-class=STANDARD --uniform-bucket-level-access --public-access-prevention
   gcloud storage buckets update gs://consultancy-admin-960073-tfstate --versioning
   make auth GCP_IMPERSONATE=
   ```
3. **(move)** Copy the state from the old bucket, then point every root at the new one:
   ```sh
   gcloud storage cp -r "gs://consultancy-dev-960073-tfstate/*" gs://consultancy-admin-960073-tfstate/
   ```
   On both setups, run:
   ```sh
   for r in projects environments/dev environments/prod; do terraform -chdir=infra/terraform/$r init -reconfigure; done
   ```
4. **(move)** Revoke the old `terraform` service account's grant to create projects, because the next step deletes that account:
   ```sh
   gcloud organizations remove-iam-policy-binding ORG_ID --role=roles/resourcemanager.projectCreator \
     --member=serviceAccount:terraform@consultancy-dev-960073.iam.gserviceaccount.com
   ```
5. Apply `projects` once with your own login. It creates the service accounts, GitHub's sign-in and the projects, and on a move it deletes the old service account and sign-in from the dev project. Then let `terraform-shared` create projects in the org (Terraform doesn't manage this grant, because that would need read access to the whole org IAM policy):
   ```sh
   make tf-apply TF_DIR=infra/terraform/projects GCP_IMPERSONATE=
   gcloud organizations add-iam-policy-binding ORG_ID --role=roles/resourcemanager.projectCreator \
     --member=serviceAccount:terraform-shared@consultancy-admin-960073.iam.gserviceaccount.com
   ```
6. Switch to the planner, and check that every root plans. New IAM grants can take a few minutes to work. `projects` should show no changes. `environments/dev` adds the Secret Manager API and the `database-url` secret, and `environments/prod` adds those plus its Artifact Registry repo; CI applies them in step 8. Nothing should be changed or destroyed.
   ```sh
   make auth
   make tf-plan TF_DIR=infra/terraform/projects
   make tf-plan TF_ENV=dev
   make tf-plan TF_ENV=prod
   ```
7. Give CI its sign-in and variables, in the repo's **Settings → Secrets and variables → Actions**, or with `gh` (values from the table above):
   ```sh
   gh variable set GCP_WORKLOAD_IDENTITY_PROVIDER --body "$(terraform -chdir=infra/terraform/projects output -raw github_workload_identity_provider)"
   gh secret set TF_VAR_ORG_ID            # paste ORG_ID
   gh secret set TF_VAR_BILLING_ACCOUNT   # paste BILLING_ACCOUNT
   gh secret set TF_VAR_ADMINS            # paste the admins list as JSON, such as ["user:you@gmail.com"]
   gh secret set TF_VAR_DEV_USERS         # who may open dev's site, in the same form ("Dev's site")
   ```
   `gh secret set` with no `--body` prompts for the value, so it stays out of your shell history.
8. Run the Terraform workflow (Actions → Terraform → Run workflow) on `main`, which applies the prod environment and shows the `projects` root has no changes, and on `develop`, which applies the dev environment. Leave **allow_destroy** off. From the terminal:
   ```sh
   gh workflow run terraform.yml --ref main && gh run watch
   gh workflow run terraform.yml --ref develop && gh run watch
   ```
   After this, CI applies on every merge, and the `database-url` secrets exist: add the Neon connection strings to them as in "Database connection strings".
9. **(move)** Check that the new bucket has every root's state, then delete the old bucket:
   ```sh
   gcloud config unset auth/impersonate_service_account   # the planner can't delete buckets
   gcloud storage ls -r gs://consultancy-admin-960073-tfstate
   gcloud storage rm -r gs://consultancy-dev-960073-tfstate
   make auth
   ```
   Then drop the `removed` blocks marked "Drop ... once" in `infra/terraform/projects/` in a follow-up PR.
