# How coding agents run safely in GitHub-hosted Actions jobs

Checked on 2026-12-30, for #603 Decide how coding agents run safely in GitHub-hosted Actions jobs, part of #600 Design the software factory architecture.

**Outcome (2026-12-30):** the owner went through each choice below and decided it. The decision is in `docs/decisions.md`. It builds on "Run coding agents in GitHub-hosted Actions jobs, not on a home lab runner" (2026-12-28), which settled the runner.

## The question

Agents that write code, starting with the fix agent (#623), run Claude Code headless in GitHub Actions jobs on GitHub-hosted runners. Each client is a separate business, so no client's code, data or secrets may reach another client's job. This page settles which Claude credential a job uses, what else a job may hold, what starts a run, what the runs cost in Actions minutes, and whether this repo stays public. The owner wants to spend nothing beyond the Claude Pro plan and GitHub Free at first.

## 1. The Claude credential

**Choice: the owner's Pro plan token, for now.** Each job signs in with a token from `claude setup-token`, so runs use the plan's limits instead of API billing.

What Anthropic's pages say (checked 2026-12-30):

- `claude setup-token` prints a one-year OAuth token for CI and saves it nowhere. It works on Pro, Max, Ultra, Team and Enterprise, and can only call the model: it can't open Remote Control sessions or fetch claude.ai connectors ([authentication](https://code.claude.com/docs/en/authentication.md), [CLI reference](https://code.claude.com/docs/en/cli-reference.md)).
- With the token, "runs use your Claude subscription instead of API billing" ([GitHub Actions](https://code.claude.com/docs/en/github-actions)). The 5-hour and weekly limits are shared across Claude and Claude Code ([Pro and Max plans](https://support.claude.com/en/articles/11145838-using-claude-code-with-your-pro-or-max-plan)), so agent runs come out of the same limits as the owner's own work.
- `ANTHROPIC_API_KEY` outranks the token. If both reach a job, the run is billed at API rates. Agent jobs get the token only, never an API key.
- The GitHub Actions page advises against an OAuth token for org-wide secrets, because it is "tied to the subscription of the person who ran `claude setup-token`", and recommends a Console API key. The legal page says plan limits "assume ordinary, individual usage", and that plan credentials may not be routed "on behalf of" other users ([legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)). It doesn't address a consultant's own agent fixing a client's repo. This is a reading of the pages, not legal advice.

**What changes it later:**

- **Usage:** if agent runs crowd out the owner's own work, the owner moves to a larger plan (Max) first, before paying for anything else.
- **A few clients:** once there are a few clients, move client repos to a Console API key with a monthly spend cap the owner approves. That separates client work from the plan, follows Anthropic's advice for shared use, and keeps a hard limit on cost.

We also looked at an API key in client repos with the plan token kept here, and at an API key everywhere. Both cost money per token from the first run.

## 2. Keeping clients apart

**Choice: one plan token per client repo, and no cloud access in agent jobs.**

A job can reach client data four ways. Each is isolated:

| Way in | How it's isolated |
|---|---|
| The machine | A GitHub-hosted runner is a fresh VM for every job, thrown away afterwards. Nothing from one client's job is on disk in the next. |
| The repo token (`GITHUB_TOKEN`) | GitHub issues it for one job and one repo, and it expires when the job ends. It can't read another repo. |
| Cloud access | None. Agent jobs get no GCP credentials. Only the deploy workflow, after the owner merges, uses the client's own deploy identity (#609), which reaches only that client's projects. |
| The Claude token | It can only call the model, not read GitHub, GCP or claude.ai chats. A leak would use up the owner's plan limits but expose no client data. |

What never goes into an agent job:

- the factory's GitHub App token, which can reach every repo (it stays in the workflows service, #612);
- any secret that belongs to another client, or to more than one;
- runs started by people outside the organization. Forking private repos is already off in link-and-signal (`members_can_fork_private_repositories: false`, checked 2026-12-30). Agent workflows never use `pull_request_target`, and the organization keeps "Send secrets to workflows from pull requests" off ([fork policies](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository)).

**One token per repo.** Each client repo holds its own `CLAUDE_CODE_OAUTH_TOKEN` as a repo secret, and every token is on the owner's one Anthropic account and Pro limits. Anthropic's pages state no limit on how many tokens an account can create. The only documented way to revoke one is "Log out of all devices" in claude.ai Settings > Account, which revokes every token and session at once ([log out of all sessions](https://support.claude.com/en/articles/10310342-how-do-i-log-out-of-all-active-sessions)). The same page lists sign-ins one by one under "Where you're logged in", but doesn't say setup tokens appear there. The owner can check by creating two tokens and looking. What this means:

- the setup workflow can't create the token: when a client repo is set up (#612, #614), the owner runs `claude setup-token` and adds the token as that repo's secret;
- each token expires after a year, so each needs a rotation reminder;
- if a token leaks and single revocation doesn't work, the owner logs out of all devices and re-issues every repo's token.

## 3. What starts a run, and what it may change

**Choice: the owner starts each fix run by adding the `agent: fix` label to a `BUG:` ticket.** The nightly and release runs still open `BUG:` tickets on their own, but a run starts only when the owner labels one. Every run uses the Pro plan's limits, so the owner decides when a fix is worth it. #622 still caps runs and adds a kill switch. This replaces "with no one starting it" in #623.

The job's repo token gets only what a fix needs: `contents: write` to push its branch, `pull-requests: write` to open the PR, `issues: write` to comment on the ticket, and nothing else. claude-code-action checks that the person who triggers it has write access, and rejects bot actors unless they're listed in `allowed_bots` ([GitHub Actions](https://code.claude.com/docs/en/github-actions)).

**The gap on Free:** private repos on GitHub Free have no branch protection, so nothing enforces that an agent pushes only to its own branch. Its token could push to `develop`. Until the Team plan arrives with the prod gate (#617), these soften it:

- claude-code-action works on its own branch;
- pushes made with a job's `GITHUB_TOKEN` don't start other workflows, so a stray push doesn't deploy by itself;
- the owner reviews and merges every fix PR.

The owner chose to accept this gap until #617 rather than pay about $4 a month for Team earlier.

## 4. Actions minutes and the spending limit

**Choice: this repo stays public, and the organization's Actions spending stops at $0.**

**Prices** (checked 2026-12-30, [GitHub Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions), [runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing)):

- **Included:** a Free organization includes $12 of hosted-runner compute a month for private repos ($18 on Team), stated as money, not minutes. At $0.006 a minute on the standard Linux 2-core runner, that's about 2,000 minutes (3,000 on Team).
- **Rounding:** GitHub rounds each job up to the whole minute.
- **Public repos** use standard hosted runners for free.

**What this repo uses**, measured over the 30 days to 2026-12-30 from the Actions API. Each job's start and end time, rounded up per job as GitHub bills, over 734 runs and 1,442 jobs on `ubuntu` runners:

| Workflow | Jobs | Minutes |
|---|---|---|
| CI (Go, web, Terraform, security scan, end-to-end) | 860 | 1,350 |
| Claude review (median 4 minutes a run, 90th percentile 6) | 138 | 538 |
| Board status | 209 | 209 |
| Cost check | 102 | 104 |
| Terraform | 94 | 96 |
| Nightly sanity | 18 | 53 |
| Images | 17 | 33 |
| Release QA | 4 | 10 |
| **Total** | **1,442** | **2,393** |

**Why this repo stays public:** private, its 2,393 minutes alone would exceed the 2,000 included, about $2.40 a month over with nothing left for client repos. Public, it costs $0 and every included minute goes to client repos. The cost of staying public is that anyone can read our docs, decisions and the starter code for client projects, as they can today. Client repos are always private.

**Client repos, estimated:** a fix run is likely 10 to 15 minutes, since it's a Claude review plus building and testing the fix. Client CI is likely about 5 minutes a PR, because the shared CI (#345) tests only the services a PR changes. At 20 PRs and 5 fix runs a month, one client uses about 175 minutes, so the included 2,000 cover about ten such clients. These are estimates: measure the first real runs and update this page.

**The $0 limit:** GitHub blocks hosted runners once the included amount is used up if the organization has no payment method, or has a $0 budget with "Stop usage when budget limit is reached" ([budgets](https://docs.github.com/en/billing/how-tos/set-up-budgets)). Without that box ticked, a budget only sends emails and usage keeps billing. So:

- keep the organization without a payment method, or add a $0 Actions budget with the stop box ticked when a payment method is added (Team needs one);
- when the allowance runs out, client CI and agent runs stop until the next billing cycle; any budget above $0 is the owner's approval;
- GitHub emails at 90% and 100% of the included amount.

## 5. The home lab

No CI or agent job needs the home lab. Hosted runners can't reach it, and the home lab keeps serving only the consultancy's own operations (`docs/decisions.md`, 2026-12-28).

## Settings to apply

When the first client repo is set up (#612, #614, #619):

1. Organization, Actions, General: keep "Send write tokens to workflows from pull requests" and "Send secrets to workflows from pull requests" off for private repos.
2. Organization, Billing: no payment method, or a $0 Actions budget with "Stop usage when budget limit is reached".
3. Each client repo: its own `CLAUDE_CODE_OAUTH_TOKEN` repo secret, with no `ANTHROPIC_API_KEY`, and the `agent: fix` label.
4. Agent workflow: triggered by the `agent: fix` label on an issue, with `contents`, `pull-requests` and `issues` set to `write` and every other permission off.
