# Where our repos and client repos live on GitHub

Checked on 2026-12-28, for #602 Decide the GitHub organization layout for our repos and client repos, part of #600 Design the software factory architecture.

**Outcome (2026-12-28):** the owner chose option B and created the [link-and-signal](https://github.com/link-and-signal) organization on the Free plan, with the square icon as its profile picture (`docs/brand/link-and-signal-github-avatar.png`). The decision is in `docs/decisions.md`.

**Update (2026-12-28):** coding agents run in GitHub-hosted Actions jobs, not on a self-hosted runner on the home lab (`docs/decisions.md`, #603). The home lab runner and runner groups below no longer apply. Option B still holds for its other reasons.

## The question

Today everything is in the owner's personal account: `3thanHead/consultancy` is a **public** repo, with no branch protection and no deployment environments, and the board is a user project (project 9). The software factory (`docs/decisions.md`, 2026-12-28) adds a private repo for each client project, a board for each, a self-hosted runner on the home lab for agent jobs, a one-command setup that creates repos from a template, and a transfer of the repos to the client at offboarding (#347). Where should all of this live?

## What GitHub offers today

From GitHub's docs, read on 2026-12-28 ([plans](https://docs.github.com/en/get-started/learning-about-github/githubs-plans), [environments](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments), [transfers](https://docs.github.com/en/repositories/creating-and-managing-repositories/transferring-a-repository), [runner groups](https://github.blog/changelog/2024-10-17-actions-runner-groups-now-available-for-organizations-on-free-plan)):

| | Personal, Free | Personal, Pro | Organization, Free | Organization, Team |
|---|---|---|---|---|
| Private repos | Unlimited, limited features | Unlimited | Unlimited, limited features | Unlimited |
| Protected branches and required reviews in **private** repos | No | Yes | No | Yes |
| Deployment environments (required reviewers, branch rules, environment secrets) in **private** repos | No | Yes | No | Yes |
| Self-hosted runners | Per repo only | Per repo only | Org-wide, with runner groups | Org-wide, with runner groups |
| Hosted Actions in private repos, included each month | $12 of compute | $18 | $12 | $18 |
| Packages storage | 500 MB | 2 GB | 500 MB (as Free) | 2 GB |
| Price | $0 | About $4 a month | $0 | About $4 per member a month |

- **Public repos** get protected branches, environments and hosted Actions free on every plan. That's why this repo has needed none of it so far.
- **Prices:** GitHub's docs don't state them. About $4 a month for Pro and per member for Team comes from third-party pages checked in September 2026 ([Activepieces](https://www.activepieces.com/blog/comparing-github-pricing-2026-plans-and-hidden-costs)), so recheck github.com/pricing before buying.
- **Self-hosted runners are free.** GitHub announced a $0.002 a minute fee for private repos from March 2026, then postponed it with no new date. Pages from November and December 2026 still say it isn't charged ([RunsOn](https://runs-on.com/blog/github-self-hosted-runner-fee-2026/), [devclass](https://www.devclass.com/development/2025/12/17/github-to-charge-for-self-hosted-runners-from-march-2026/1734518)). It could come back.
- **Transfers** keep issues, pull requests, history, webhooks and repo secrets, and redirect the old URLs. The target must not already have a repo with the same name. Moving a private repo to a Free owner drops its protected branches. The docs don't say whether environments or runner access move, so test that on a throwaway repo first.

## What the factory needs from GitHub

1. **Private client repos with a prod gate.** #617 deploys a client's prod only after an approval recorded in a protected environment. In a private repo, that needs Pro (personal) or Team (organization).
2. **One runner shared safely by many repos.** The home lab runner (#619) should serve every client repo without being registered in each one. It must be closed to public repos, where a stranger's pull request could run code on it. Runner groups do this, and only organizations have them.
3. **Repos and boards created by automation.** The setup workflow (#612) creates repos from the template and their boards. A GitHub App installed on an organization can do that with narrow, short-lived permissions. A personal account needs a personal access token with wide scopes, as the Board status workflow already does (`PROJECT_TOKEN`).
4. **A clean handoff.** At offboarding the client gets their repos (#347). That's a transfer to the client's own organization or account, which works from either a personal account or an organization.

## Options

### A. Stay in the personal account

- **Cost:** $0, or about $4 a month for Pro, which private client repos need for the prod gate.
- **For:** nothing to move.
- **Against:** no runner groups, so the runner has to be registered in every client repo, and nothing stops a public repo from targeting it. No GitHub App boundary, so automation runs on a personal token that can reach everything the owner can. Staff added later get access to the owner's whole account one repo at a time. Client work sits next to personal projects.

### B. One organization for the consultancy (recommended)

- **Cost:** $0 on Free. About $4 a month (one member, the owner) on Team once the first private client repo needs the prod gate. Each staff member who works in the repos adds a seat.
- **For:**
  - **Runner groups:** one group for agent jobs, closed to public repos and open to the client repos, with the runner registered once.
  - **A GitHub App** installed on the organization creates repos from the template, boards and tickets (#612, #443), with only the permissions it needs.
  - **Template repos, org secrets and variables** are shared by every client repo.
  - **Teams** give staff access to only the client repos they work on.
  - **Offboarding** is one transfer per repo to the client.
  - The organization carries the Link & Signal name, not a person's.
- **Against:**
  - **Moving this repo** touches about 250 references: Go module paths, scripts, workflows, skills and the Workload Identity condition. That's one mechanical PR, done with the transfer.
  - **Team for the prod gate.** Free gives no environments or branch protection in private repos, so private client repos need Team.

### C. One organization per client

- **Cost:** $0 each on Free, but Team, needed for the prod gate, is billed per member in every organization.
- **For:** the strongest separation, and offboarding hands over the whole organization.
- **Against:** the runner, the GitHub App, the templates and the secrets are set up again for every client, which works against a one-command setup. The cost grows with every client. Clients who host their own code (#428) already have an organization of their own, and the transfer from option B reaches it anyway.

## Recommendation

**Option B: one GitHub organization for the consultancy, named for Link & Signal** (now `link-and-signal`).

1. **Create the organization on Free.** It costs $0. Done on 2026-12-28. Client repos created from the template go in it, private.
2. **Move to Team only when the first private client repo needs its prod gate** (#617). At about $4 a month for the owner's seat, that needs the owner's approval when it comes. Until then, dev deploys need neither branch protection nor environments.
3. **Keep the board as it is.** User project 9 can hold issues from the organization's repos, so the board stays where it is. Client boards (#140) are made in the organization.
4. **Put the agent runner in a runner group** that allows private repos only and lists the repos it serves. Exactly how each job is kept apart is #603's question.
5. **Do client setup through a GitHub App** installed on the organization, not a personal token.

### Moving this repo into the organization

One PR, merged right before the transfer:

1. **Workload Identity:** trust the repo by its numeric ID or by the new owner, not by `3thanHead/consultancy`. Otherwise CI loses access to GCP the moment the name changes. This is a Terraform change to the shared root, so it needs an approved apply.
2. **References:** change `3thanHead/consultancy` to the new owner in the Go module paths (`go.mod`, imports), workflows, scripts and skills, and in the README's `gh secret set` lines.
3. **Secrets:** check that `CLAUDE_CODE_OAUTH_TOKEN` and `PROJECT_TOKEN` still work after the transfer. Repo secrets move with it.
4. **Test first:** try the transfer on a throwaway repo, to check what happens to environments and runner access.

Old URLs redirect, so links in issues keep working.

## Open questions for the owner

- **Keep this repo public?** Settled on 2026-12-30: it stays public, so its CI stays free and the org's included minutes go to client repos (`docs/research/coding-agent-jobs.md`, #603). The original question: As a public repo it can't use the home lab runner safely, because pull requests from forks could reach it. That matters if the fix agent (#623) should fix BUG tickets here too. Making it private keeps the runner safe, but CI then counts against the $12 or $18 of monthly Actions compute. That could cost money unless its jobs move to the home lab runner too. #603 should settle this.
- **Client access:** do clients ever get GitHub access during delivery, or only the portal? In an organization on Team, people with access to private repos may take paid seats. Check GitHub's billing rules for outside collaborators before giving any client GitHub access.
