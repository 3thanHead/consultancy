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
| GitHub tokens | The job's own `GITHUB_TOKEN` is for one job and one repo, and expires when the job ends. The token the agent pushes with is minted by the workflows service for that one repo and expires after an hour (section 3). Neither can read another repo. |
| Cloud access | None. Agent jobs get no GCP credentials. Only the deploy workflow, after the owner merges, uses the client's own deploy identity (#609), which reaches only that client's projects. |
| The Claude token | It can only call the model, not read GitHub, GCP or claude.ai chats. A leak would use up the owner's plan limits but expose no client data. |

What never goes into an agent job:

- the factory's GitHub App key, which can mint tokens for every repo (it stays in the workflows service, #612);
- any secret that belongs to another client, or to more than one;
- runs started by people outside the organization. Forking private repos is already off in link-and-signal (`members_can_fork_private_repositories: false`, checked 2026-12-30). Agent workflows never use `pull_request_target`, and the organization keeps "Send secrets to workflows from pull requests" off ([fork policies](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository)).

**One token per repo.** Each client repo holds its own `CLAUDE_CODE_OAUTH_TOKEN` as a repo secret, and every token is on the owner's one Anthropic account and Pro limits. Anthropic's pages state no limit on how many tokens an account can create. The only documented way to revoke one is "Log out of all devices" in claude.ai Settings > Account, which revokes every token and session at once ([log out of all sessions](https://support.claude.com/en/articles/10310342-how-do-i-log-out-of-all-active-sessions)). The same page lists sign-ins one by one under "Where you're logged in", but doesn't say setup tokens appear there. The owner can check by creating two tokens and looking. What this means:

- the setup workflow can't create the token: when a client repo is set up (#612, #614), the owner runs `claude setup-token` and adds the token as that repo's secret;
- each token expires after a year, so each needs a rotation reminder;
- if a token leaks and single revocation doesn't work, the owner logs out of all devices and re-issues every repo's token.

## 3. What starts a run, and what it may change

**Choice: fix runs start on their own at night, up to 3 a night across all repos, and each fix PR goes through the Claude review and up to 2 rounds of fixes before it reaches the owner.** The owner first chose to start each run with a label, then changed it the same day: nights are when the plan's limits go unused, and the owner doesn't want to manage runs.

**The nightly loop** is a scheduled workflow template in the workflows service (#4), which already runs templates on a schedule and holds the factory's GitHub App key (#612):

1. **Pick:** after the nightly sanity runs (07:00 UTC), it lists every open `BUG:` ticket, whether a sanity run opened it or someone filed it by hand with the `bug` label. It skips tickets that already have an open fix PR. It takes them in priority order, which is the order on each ticket's project board. Across boards it takes the top ticket from each board in turn, so one client's backlog can't use every night's runs. It stops at 3 a night. The cap is one setting, shared by every repo, because every repo uses the owner's one Pro plan.
2. **Token:** for each ticket, it mints a GitHub App installation token limited to **that one repo**, with `contents`, `pull-requests` and `issues` write and nothing else. The token expires after an hour. It stores the token as the repo's `AGENT_GITHUB_TOKEN` secret, then starts the repo's fix workflow. A PR opened with the job's own `GITHUB_TOKEN` would start no workflows, so CI and the Claude review would never run on it; the App token starts them as for any other PR. The App key itself never leaves the workflows service, because it can mint tokens for every repo.
3. **Fix:** the job reproduces the failure, fixes it, and opens a PR into `develop` (not a draft) that closes the ticket. The job gets no cloud credentials.
4. **Review rounds:** when CI and the Claude review finish, the loop starts a fix round with a fresh token. The agent fixes the important findings, replies to every review thread, and pushes, which starts a new review. It does at most 2 rounds, like a Claude Code session following the `github-review` skill. Then the PR is the owner's to review and merge, with any findings still open listed on the PR. The CI review itself stays comment-only: only the fix agent acts on it, and only on its own PRs.
5. **Limits:** a job can't check how much of the plan's limits is left before it starts; it finds out when Claude refuses a request. When that happens, the job stops cleanly, the ticket stays open, and the next night picks it up. Overnight the 5-hour window is unused, but the weekly limit is shared with the owner's daytime work, which is what the cap of 3 protects. A night's use is up to 3 fixes, 6 review-fix rounds and the Claude reviews they start. #622 adds the kill switch and logs each run.

Until the workflows service runs in the cloud, there is no nightly loop; `BUG:` tickets wait for the owner.

**Who can start the fix workflow:** only the workflows service, with `workflow_dispatch` and a token that expires in an hour. claude-code-action checks that whoever triggers it has write access, and rejects bot actors unless they're listed in `allowed_bots` ([GitHub Actions](https://code.claude.com/docs/en/github-actions)), so the App must be listed there.

**The gap on Free:** private repos on GitHub Free have no branch protection, so nothing enforces that an agent pushes only to its own branch. Its token could push to `develop`. Until the Team plan arrives with the prod gate (#617), these soften it:

- the agent works on its own branch, and its token lasts an hour;
- deploys start only from the owner's merges and releases (#615);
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
3. Each client repo: its own `CLAUDE_CODE_OAUTH_TOKEN` repo secret, and no `ANTHROPIC_API_KEY`.
4. Agent workflow: started only by `workflow_dispatch` from the workflows service. It pushes and opens its PR with the one-hour `AGENT_GITHUB_TOKEN`, its own `GITHUB_TOKEN` has every permission off except `contents: read`, and the factory App is listed in `allowed_bots`.
5. Workflows service: the factory App can write repo secrets and start workflows, so it can store each run's token and start the fix workflow; the nightly cap is one setting, 3 to start.
