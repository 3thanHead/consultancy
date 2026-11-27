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
├── services/            # Go services (each its own module)
│   ├── gateway/         # public API, proxies to internal services
│   ├── leads/           # lead discovery & qualification
│   ├── scheduling/      # appointment booking
│   ├── contracts/       # contracts & e-signature
│   └── Dockerfile       # shared service image build
├── pkg/                 # shared Go library (config, logging, server)
├── web/                 # React + TS frontend
├── infra/terraform/     # projects/, environments/<env>/, modules/ (GCP)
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

## Code review

Every non-draft PR into `develop` gets an automatic bug-focused review from Claude Code ([claude-review.yml](.github/workflows/claude-review.yml)). Once CI finishes, it checks the PR against `CLAUDE.md` and the skills. It confirms each suspected issue before reporting it, posts an inline comment for every important finding, and posts one summary comment (with nits and the CI result), which it replaces on later pushes. Release PRs into `main` aren't reviewed, because their code was reviewed on the way into `develop`. It runs on the owner's Claude subscription, so there's no per-use API cost.

Setup (once, by the owner):

1. Install the [Claude GitHub App](https://github.com/apps/claude) on this repo.
2. Run `claude setup-token` (Pro or Max) and store the token: `gh secret set CLAUDE_CODE_OAUTH_TOKEN --repo 3thanHead/consultancy`.

Until the secret exists, the review skips itself. The action also only runs when the workflow matches the copy on `main`, so reviews start once it has been released.

## Board status

The [Board status workflow](.github/workflows/board-status.yml) keeps the project board in step with pull requests, from the tickets each PR lists with `Closes #N` or `Refs #N`:

| Pull request | Ticket status |
|---|---|
| Into `develop`, opened or marked ready | In Review |
| Into `develop`, merged | QA for `Closes` tickets; back to In Progress for `Refs` tickets |
| Into `develop`, turned into a draft or closed without merging | Back to In Progress (from In Review only) |
| Release into `main`, merged | Done for the tickets the released PRs close; the board then closes them |

A ticket stays In Review while another open PR closes it (or, for a `Refs` ticket, references it). A PR that only `Refs` a ticket never moves it out of QA; only a PR that closes it (a fix after QA fails, say) moves it back to In Review. When every sub-issue of a parent reaches QA or Done, the parent moves to QA too. Done tickets never move.

Setup (once, by the owner): the workflow's own token can't edit a user-owned project, so create a [personal access token (classic)](https://github.com/settings/tokens) with the `project` and `repo` scopes and store it: `gh secret set PROJECT_TOKEN --repo 3thanHead/consultancy`. Until the secret exists, the workflow skips itself.


## Infrastructure (GCP free tier)

Infrastructure is applied by CI. The [Terraform workflow](.github/workflows/terraform.yml) plans every PR that touches `infra/terraform/`. Each root applies from one branch only: a merge to `develop` applies `environments/dev`, and a merge to `main` applies the shared `projects` root and `environments/prod`. Every other run plans. Each root is a separate job, with its own check and its own PR comment showing its plan. Merging is the approval (into `develop` for dev, the release PR into `main` for the shared root), so every infrastructure PR must show its plan and cost. Each apply runs the exact plan it prints, and refuses a plan that deletes or replaces anything unless the workflow is run by hand with **allow_destroy** ticked. A weekly scheduled run fails if any root has drifted from its code (`main` for `projects` and prod, `develop` for dev).

- `infra/terraform/projects/` holds one GCP project per environment, a $1/month budget alert, the Terraform service account, GitHub's keyless sign-in, and the state bucket.
- `infra/terraform/environments/dev/` and `environments/prod/` are the per-environment roots. Both use `infra/terraform/modules/environment/`: an Artifact Registry Docker repo in a free-tier region, with a cleanup policy that keeps it small (the 0.5 GB free limit is shared by both).

Resources are added when they are needed, not as placeholders. See [.claude/skills/infra/SKILL.md](.claude/skills/infra/SKILL.md) for the free-tier catalog and the cost-approval rule.

**Credentials:** Terraform runs as the `terraform` service account, and there are no keys.
- Run `make auth` to sign in with your own Google account. It sets up gcloud and Terraform to act as the `terraform` service account, the only one to impersonate. Only the people in the `admins` list in `terraform.tfvars` can impersonate it, which makes that list the only way to get infrastructure write access. To add or remove an admin, change the list (and the `TF_VAR_ADMINS` secret) and release it to `main`.
- CI impersonates it through Workload Identity Federation, which works only for workflows in this repo.

State is in the `consultancy-dev-960073-tfstate` bucket, with one prefix per root.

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
   gcloud storage buckets create gs://consultancy-dev-960073-tfstate --project=consultancy-dev-960073 \
     --location=us-central1 --default-storage-class=STANDARD --uniform-bucket-level-access --public-access-prevention
   ```
2. Move the existing local state into the bucket, and set up the environment roots' backends:
   ```sh
   terraform -chdir=infra/terraform/projects init -migrate-state
   terraform -chdir=infra/terraform/environments/dev init -migrate-state
   terraform -chdir=infra/terraform/environments/prod init
   ```
3. Apply `projects` once with your own login, which creates the service account. Then let it create projects in the org (Terraform doesn't manage this grant, because that would need read access to the whole org IAM policy), and switch to impersonating it:
   ```sh
   terraform -chdir=infra/terraform/projects apply -var impersonate=false
   gcloud organizations add-iam-policy-binding ORG_ID --role=roles/resourcemanager.projectCreator \
     --member=serviceAccount:terraform@consultancy-dev-960073.iam.gserviceaccount.com
   make auth
   ```
4. In the repo settings, under **Actions**:
   - add the variable `GCP_WORKLOAD_IDENTITY_PROVIDER`, set to the output of `terraform -chdir=infra/terraform/projects output -raw github_workload_identity_provider`;
   - add the secrets `TF_VAR_ORG_ID`, `TF_VAR_BILLING_ACCOUNT` and `TF_VAR_ADMINS`, set to the values in your `terraform.tfvars` (`TF_VAR_ADMINS` is the list as JSON, such as `["user:you@gmail.com"]`).
5. Run the Terraform workflow (Actions → Terraform → Run workflow) on `develop`, which applies the dev environment, and on `main`, which applies the prod environment and shows the `projects` root has no changes.
