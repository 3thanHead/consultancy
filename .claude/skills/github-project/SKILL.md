---
name: github-project
description: Manage the "Consultancy" GitHub project board and its issues. Covers writing tickets (titles, acceptance criteria and QA), breaking work into sub-issues, epic labels, converting drafts, board status, priority order and status reports. Use for any request about tickets, issues, epics, sub-issues, drafts, the backlog or the project board, and for status questions such as "what's next?" or "where are we?".
---

# GitHub project and tickets

- **Board:** project 9 "Consultancy", owned by `3thanHead`, at https://github.com/users/3thanHead/projects/9
- **Repo:** `3thanHead/consultancy`. Every ticket is an issue here.
- **Reference flow:** [lifecycle.md](lifecycle.md) has the B2B flow and the client lifecycle flowchart, and maps each step to its ticket.

## Before you start

1. **Check access.** In a cloud session (`CLAUDE_CODE_REMOTE=true`), follow [Cloud sessions](#cloud-sessions) instead of the `gh project` commands here. Otherwise, run `gh auth status`. Board work needs the `project` scope. If it's missing, ask the user to run `gh auth refresh -s project`. It opens a browser, so you can't run it for them.
2. **Snapshot the board first. Always.** The user edits it while you work: new drafts appear, issues get converted and titles change. Re-read it right before any bulk change, and never act on an old listing:
   ```bash
   gh project item-list 9 --owner 3thanHead --limit 1000 --format json \
     --jq '.items[] | "\(.content.type)\t#\(.content.number)\t\(.status)\t\(.labels // [] | join(","))\t\(.title)"'
   ```

## Conventions

### Talking about tickets
The owner can't keep track of tickets or PRs by number. Whenever you mention one, in a reply, a status summary, a PR description or a commit message body, write it so it makes sense without opening GitHub:

- **Give the number, the title and what it means.** Write the number and the title (shortened if it's long), then a few words on the work: what it changes or what's left to do. For example: "#177 Add database migrations: nothing done yet; next is #178, which picks a migration tool for each service." Not: "next is #177, then #178."
- **Describe the work, not just its status.** Say what was built, what still has to be done, or what's blocking it. For example: "PR #491 moves the web app into `apps/site`. CI passes, and it's waiting for your review." Not: "#491 is green."
- **Lead with the work when listing several.** In a list, put a short description of the work first and the number after it, for example "Migration tooling for each service (#178)". A bare list of numbers is never enough.
- **Name the parent** when a sub-issue only makes sense as part of it, for example "#293 Update the scaffolding skills, the last open part of #289, the monorepo reorganisation."
- **Check before you describe.** Read the title and status from the board or `gh issue view`, not from memory. Titles change.

A bare number is fine only where GitHub or a script needs one: `Closes #N` and `Refs #N` lines, and arguments to `scripts/`.

### Status reports ("what's next?")
When the owner asks "what's next?", "where are we?" or anything else about status, reply with this report and nothing else. Keep the same sections, in the same order, with the same bullets in each item every time, so the owner always knows where to look.

**Gather first** (fresh, never from memory): the board snapshot above, `gh pr list --state open`, the checks and review state of each open PR, and `git status -sb` with the current branch. Also run `.claude/skills/session-board/scripts/board.sh sync` then `show`, for the sessions working right now.

**The report:** each item is a bullet with the ticket or PR in bold, and each of its fields is a nested bullet underneath, in the order shown. The last nested bullet is the action or what it waits on. No tables.

```markdown
**Branch:** `feature/293-scaffold-skills`, clean, pushed

### Needs you
- **PR #491 Move the web app to apps/site**
  - Public site moves into `apps/site`; one npm lockfile
  - To do: review and merge (CI and Claude review pass)
- **QA: #169 Bootstrap GCP projects**
  - GCP projects, APIs and billing budget (3 sub-issues)
  - To do: check it works, then move to Done

### In progress
- **#293 Update the scaffolding skills** (part of #289 Reorganize the monorepo)
  - Skills create services and apps in the new folders
  - Done: skills, Makefile and Dockerfile updated
  - Left: test with `make ci`; open the PR

### Up next
1. **#177 Add database migrations**
   - Migration tooling per service (#178), run on deploy (#180)
   - Waits on: nothing
2. **#185 Define multi-tenant data model**
   - Keep each client's data separate
   - Waits on: #177 Add database migrations
3. **#10 Add sanity test pipeline**
   - Smoke tests after deploy; required CI checks
   - Waits on: nothing

### Recommendation
Finish #293 Update the scaffolding skills: test it, then open its PR. Should I start?
```

**Rules for each section:**
- **Branch:** the current branch, then whether it's clean (or how many files are uncommitted) and whether it's pushed.
- **Needs you:** everything waiting on the owner: open PRs to review or merge, tickets in QA, and approvals such as cost or `cost approved`. For QA, list only top-level parents, with the number of sub-issues in QA; never one item per sub-issue. If nothing is waiting on the owner, write "Nothing."
- **In progress:** In Progress and In Review tickets, plus work that exists only on a branch or in an unmerged PR. For a ticket claimed on the session board, add "Session: `<claim name>`" (and "stale" if it is) as its first nested bullet, and list claims whose ticket isn't In Progress or In Review too. Flag a ticket whose board status is wrong (say, Backlog while work is under way) in its "Left" bullet.
- **Up next:** the top three Todo tickets in board order, numbered. A parent counts as one item, with its sub-issues summarised in its first nested bullet.
- **Recommendation:** one sentence naming the next step, then one question asking to go ahead.
- **Items:** first, what it is or the work, as a plain nested bullet; then, in "In progress", "Done:"; last, the action ("To do:", "Left:" or "Waits on:"). Bold the ticket line, which follows "Talking about tickets" (number plus title, shortened if long). Keep every nested bullet to a short phrase of about 12 words or fewer. Write "None" rather than leaving a bullet or section blank.

### Ticket types
- **Board items are issues, not drafts.** When asked to clean up, convert drafts to issues. GitHub can turn a draft into an issue but not an issue back into a draft.
- **New items go to Backlog.** The Status options are Backlog, Todo, In Progress, In Review, QA and Done.
- **PRs move their tickets.** The Board status workflow (`.github/workflows/board-status.yml`) sets the status of the tickets a PR closes (`Closes #N`, `Fixes #N` or `Resolves #N` in its description or commits). Tickets it only `Refs` keep their status:
  - a PR into `develop` opened or marked ready: In Review;
  - merged: QA. A ticket stays In Review while another open PR closes it;
  - a draft, or closed without merging: back to In Progress, if it was In Review;
  - a release PR into `main` merged: each open ticket the released PRs close gets a comment naming the release. If its Release QA check (the Playwright suite) passed on the merged commit, tickets in QA move to Done, and parents in QA whose open sub-issues are all Done follow; otherwise nothing moves.

  A PR that closes a ticket in QA (a fix after QA fails, say) moves it back to In Review. When a merge leaves every sub-issue of a parent in QA or Done (or closed), the parent moves to QA too, and so on up; it moves to Done with a release whose Release QA passed, or by hand after its end-to-end QA. Done tickets never move. Move the rest by hand: Backlog → Todo → In Progress as work starts (In Progress only while someone is working on it; take the next ticket from the top of Todo), back to Todo or Backlog when work stops, and QA → Done once the ticket has passed QA outside a release (the board then closes the issue); a release moves it only when its Release QA check passed. To catch a PR up by hand, run `REPO=3thanHead/consultancy .github/scripts/board-status.sh PR` (add `--dry-run` to only print the moves).
- **A parent can go to QA before all its sub-issues.** When a parent's main part is done but some sub-issues are still open, because they're people work (handing leads to the closer, say) or can follow later, the workflow keeps the parent waiting. When the owner says the main part is done, run `scripts/parent-qa.sh N` (`--dry-run` first). It moves the parent to QA and leaves each open sub-issue at its status. It also comments on the parent listing those sub-issues, so its QA pass skips them. Such a parent reaches Done by hand after its QA, because a release only moves a parent whose open sub-issues are all Done. Don't use it on a parent whose open sub-issues are part of what it promises; finish or split those first.
- **Failing tests move their tickets too.** The Nightly sanity workflow (`.github/workflows/sanity.yml`) runs every Playwright test against `develop` each night. A failing test's ticket (its `@ticket-N` tag) moves from QA back to In Progress with a comment; if the ticket is Done, a `BUG: <test title>` ticket opens in Todo, labelled `bug` and the feature's epic. Treat a `BUG:` ticket like any other: it takes its place in the board order by its epic.

### Titles
- Use the imperative, sentence case and specific wording, with product names spelled correctly. Examples: "Implement e-signature flow for document handling", "Configure IAP and IAM service account authentication".
- Keep the user's meaning. If cleaning up a title changes its meaning (for example "home compute" → "self-hosted"), say so in your reply.

### Epics
Epics are labels, and every issue has **exactly one**. Sub-issues take their parent's epic.

| Label | Scope |
|---|---|
| `epic: platform init` | Foundations other work depends on. Done first. |
| `epic: platform` | Shared platform capabilities: the workflows service (the whiteboards' "integrations service"), observability, security, QA pipeline, releases. |
| `epic: sales` | Lead to contract: lead service and dashboard, research and outbound agents, outreach, marketing, pricing, discovery, proposals, renewals. |
| `epic: client experience` | Corporate website, customer portal, login, progress monitor, demos, video. |
| `epic: operations` | Back office: the client operations team's tooling, admin service, agreements and e-signature, onboarding, billing. |
| `epic: delivery` | Solution delivery for client projects: access, QA, UAT, release, offboarding and IP transfer, managed support. |
| `epic: software factory` | How we build client solutions fast: GCP readiness for client projects, one-command client setup with a workflow template per project type, the client repo skeleton and each project type's starter services, Claude Code skills and subagents, automatic client deploys, coding agents in GitHub Actions jobs and automatic BUG fixes. |
| `epic: home lab` | The home network and its link to GCP: reverse SSH tunnel, workers, open-source models, IoT. It runs only the consultancy's own operations that would cost too much to run often on hosted models (lead generation, social media content), never client work. (The agents run on Cloud Run, in the agents service.) |
| `epic: system` | The system architecture: one ticket per node of the [system diagram](../../../docs/system-architecture.md), with the node's spec and the tickets that build it under "Built by". |

- Keep epics very high level. Only add a new epic, or split one (for example "delivery" out of operations), when the user agrees.
- When moving an issue to another epic, remove its old epic label.

### Priority
- Priority is the order on the board; there is no Priority field. **MVP work comes first:** every `MVP` ticket, parent or sub-issue, sits above every other ticket, so each board column starts with MVP work. The MVP is the most minimal working total solution: every business flow in the [system architecture](../../../docs/system-architecture.md) works once, at its thinnest, with the platform deployed to the cloud early so each piece goes live as it lands (see "MVP label" below). Inside the MVP, social media content comes first, with the object storage that keeps its images and clips (the owner's call, 2026-12-30), then the software factory (2026-12-28), then the public site (the domain is already bought), then the order follows the flows: live in the cloud, shared basics, lead to contract, onboarding and the portal, client requests, delivery, managed service and offboarding, then the home lab link. After the MVP comes everything else, then the `epic: system` node tickets, which are done when the tickets that build them are done. See [decisions.md](../../../docs/decisions.md) (2026-12-22, 2026-12-28 and 2026-12-30).
- Within a group, order by dependency. A parent is followed by its sub-issues, and sub-issues of sub-issues follow theirs; the board's hierarchy view nests them under their parent.
- Re-run the order with `scripts/reorder.sh` (below) after adding parents or changing the `MVP` label, passing every open top-level parent in the order below. The script does the rest: it walks each parent's sub-issues, nested ones included, and moves every `MVP` ticket above the others. Pass the system nodes in a second run with `--after` the last item, so they stay at the bottom. Each run moves every item one at a time and takes over 10 minutes, so run it in the background.

The order (2026-12-22), with parents in the order to pass them. A new parent goes in the group its flow belongs to:

0. **Social media content, first, then the software factory, then the public site:** #213 object storage, where the images and clips are kept; #330 social posts, whose sub-issues are ordered images (#332), FramePack video (#555), video scripts (#641), clips per scene (#642) and the DaVinci Resolve export (#643) first; then #600 software factory architecture, #605 GCP for client projects, #8 client projects in Terraform, #610 one-command client setup, #38 client repos, boards, skills and CI, #615 automatic client deploys; then #3 website, branded as Link & Signal (#547) and readable by search engines (#553), on linkandsignal.com, with the intake form (#93, part of #19) so its call to action makes a lead. #93 sits in another parent, so after the first run, order the group by hand: `reorder.sh 547 68 70 93 69 553 --after 3`.

1. **Live in the cloud:** #169 GCP bootstrap, #22 environments, #173 database, #181 secrets, #29 Cloud Run deploys, #177 migrations, #294 edge routing and gateway decision, #21 production deployment and domain, #27 IAP and IAM, #10 sanity tests and required checks, #201 logs and error alerts, #220 backups.
2. **Shared basics:** #185 tenancy, #206 gateway headers (object storage moved to group 0).
3. **Lead to contract:** #19 booking (its intake form is in group 0), #9 email, #321 lead service, #15 leads agent, #20 pricing, #104 proposals and the written plan, #30 agreements, #230 Documenso, #13 payments, #4 workflows service, #11 lifecycle, #18 client operations team.
4. **Onboarding and the portal:** #340 admin service, #28 login, #31 customer portal.
5. **Client requests:** #438 client request pipeline.
6. **Delivery:** #36 release (the factory's parents moved to group 0).
7. **Managed service and offboarding:** #39 managed support, #162 handoff and export.
8. **Home lab link:** #301 tunnel, #310 models.
9. **Everything else:** #289 monorepo layout, #266 placeholder service removal, #194 images in CI, #198 ADRs, #189 API contracts, #12 onboarding, #26 access, #2 multi-cloud access, #32 documents and IP, #14 video calls, #435 business model, #100 AI assessment, #325 outreach, #217 dependency updates, #210 audit logging, #17 feature flags, #223 LLM options, #305 home lab service, #313 agents service and review, #317 IoT, #541 session board, #543 parent-QA script, #619 coding agents in GitHub Actions, #623 automatic BUG fixes, #628 project types.
10. **System nodes:** #350, #354, #365, #369, #376, #382, #389, #402, #407, #410, #418, #425, #430.

Take the next ticket from the top of Todo. When Todo has no MVP work left, move the next MVP tickets from the top of Backlog into Todo. Cloud tickets are no exception, because deploying comes first, but anything that can cost money still needs the owner's approval before it's added or applied (`infra` skill).

### Bug label
`bug` marks a defect in a feature that already works, or did: a regression, or something that never met its acceptance criteria. It tells bugs apart from new work on the board and in `gh issue list --label bug`.
- **Every bug gets it:** the `BUG:` tickets the nightly and release sanity runs open have it, and so does any bug filed by hand. Title a hand-filed bug `BUG: <what broke>` too.
- It sits alongside the epic label, like `MVP`; it is not an epic. A bug takes the epic of the feature it breaks, and goes in Todo, not Backlog.
- A bug's acceptance criteria say what works again, and that a test (`playwright-tests` skill) covers it.

### MVP label
`MVP` marks the functional necessities for the most minimal working total solution: every business flow in the [system architecture](../../../docs/system-architecture.md) works once, at its thinnest, deployed in dev and prod. In the MVP:
- the platform deploys from `develop` and releases to prod, on the domain, with staff behind IAP, logs and alerts;
- the branded public site on linkandsignal.com, which search engines can read, and social posts, with images and video made on the home lab (a video from a script, put together in DaVinci Resolve), bring prospects; the intake form makes a lead; the leads agent adds more;
- staff work leads, send a written plan with a price and exit terms, and the client signs in Documenso and pays a deposit;
- the client logs in to the portal, submits and approves requests, which reach their project's board, and accepts what's delivered;
- delivery runs in a client repo from the template, deploying to the client's own dev and prod projects;
- a managed client gets uptime checks, a monthly bill and a monthly report, and can export their code and data, or take their repos and projects at offboarding;
- the agents in the cloud reach the home lab's models through the relay and the tunnel.

Where a step is a person's work in the flows, a person does it by hand: qualifying intake, publishing approved posts, sizing requests, onboarding. Polish and the pieces no flow needs yet wait: the AI request assistant and LLM gateway, preview environments per request, access to client-hosted infrastructure, the system monitor dashboard, IoT and the other agents. See [decisions.md](../../../docs/decisions.md) (2026-12-22).
- Label sub-issues individually. A parent gets `MVP` if any of its sub-issues has it.
- The label sits alongside the epic label; it is not an epic. Add or remove it only when the user asks or agrees.

### Ticket structure
- **Parents** are a feature area. Their body has a `## Summary` (with flow steps, if any) and an `## Acceptance criteria` checklist covering:
  - the end-to-end outcome;
  - "All sub-issues are complete";
  - an end-to-end QA pass.
- **Sub-issues** are one specific piece of work, typically 2–5 per parent. Their body has:
  - a `## Summary` with "Part of #N.";
  - an `## Acceptance criteria` checklist of 2–4 testable statements;
  - a `## QA` checklist.
- Tickets should be less detailed than the flowchart. A small decision step becomes an acceptance criterion or a sub-issue on a related ticket, not its own parent.
- **System node tickets** (`epic: system`) are sub-issues, one per node of [docs/system-architecture.md](../../../docs/system-architecture.md), grouped under a parent per layer. Their summary names the node and lists the tickets that build it ("Built by #N, #M."), and their criteria are the node's spec. When a PR adds, removes or changes a node, it updates the node's diagrams, the node catalog and the node's ticket too, and adds a ticket for a new node.

### Acceptance criteria
- Write each criterion as something a QA pass can check: observable behaviour, an error status, or what is blocked until a condition is met.
- Bake the project rules into the criteria:
  - **Local-first:** works with `make dev`, with a fake or local implementation behind an interface.
  - **Free tier:** anything that could cost money says "$0 or approved" or "confirm cost with the owner".
  - **Security:** least privilege and access logging, where they apply.
  - The rules themselves are in `CLAUDE.md` and the `infra` skill.
- The QA checklist depends on the kind of work (`app`, `infra`, `ci`, `docs` or `research`). Use `research` for investigation tickets: the owner decides each choice, walked through it with the `architecture-decisions` skill, and the write-up records what they chose. Any spend to run it needs approval. It is defined in `scripts/apply_plan.sh`, and #10 and #345 implement the QA flow it relies on.

## Bulk ticket creation (the process)

Take the session board's `github-board` lock (`session-board` skill) before a bulk change or a reorder, and release it after, so two sessions never reorder or bulk-edit the board at once.

1. **Snapshot** the board and all issue titles. Map the request (or the flowchart) to existing tickets, and list the gaps.
2. **Write a JSON plan file** in the scratchpad, not the repo. The scripts are Bash with `jq`; don't add Python to this project.
   ```json
   [
     {"parent": 19, "summary": "...", "e2e": "...", "kind": "app",
      "subs": [
        {"title": "Title", "summary": "One-line summary.", "ac": ["criterion", "criterion"]},
        {"title": "Title", "summary": "Summary.", "ac": ["criterion"], "kind": "research"}
      ]},
     {"parent": "new:proposal", "title": "Build project proposal creation and review flow",
      "epic": "epic: sales", "summary": "...", "e2e": "...", "subs": []}
   ]
   ```
   - A numeric `parent` is an existing issue. It keeps its own title and epic label (don't set `title` or `epic`), and its sub-issues get that epic. Give `summary` and `e2e` to rewrite its body, or leave both out to only add sub-issues.
   - A new parent needs `title`, `epic`, `summary` and `e2e`.
   - Titles that match an **open** issue are reused, and are put on the board in Backlog if they have no status yet. A title that only matches a closed issue gets a new issue.
   - `kind` (`app`, `infra`, `ci`, `docs` or `research`; default `app`) picks the QA checklist. A sub-issue's own `kind` overrides its parent's.
3. **Dry run:**
   ```bash
   .claude/skills/github-project/scripts/apply_plan.sh PLAN.json --dry-run
   ```
   It validates the plan, and reports duplicate titles in the plan and titles that already exist (those are reused, not recreated).
4. **Apply:** run the same command without `--dry-run`, in the background for large plans. It creates each issue with its epic label, links sub-issues, and sets Backlog on the board. It sleeps 1s per issue to stay under GitHub's content rate limits. It is idempotent, so if it fails partway, fix the cause and re-run it.
5. **Reorder** if priorities changed:
   ```bash
   .claude/skills/github-project/scripts/reorder.sh 169 198 8 ...
   ```
   Pass `--after N` to place the block after a given issue instead of at the top, and `--dry-run` to print the order without moving anything.
6. **Verify:**
   - no duplicate titles;
   - every issue has exactly one `epic:` label;
   - no drafts are left;
   - each parent's sub-issue count matches the plan;
   - all new items are in Backlog.

   Then report the new issue numbers to the user, grouped by parent.
7. **Update [lifecycle.md](lifecycle.md)** when a new parent covers flow steps.

## Single operations

```bash
# Move a parent to QA while some sub-issues stay open (see "A parent can go to QA before all its sub-issues")
.claude/skills/github-project/scripts/parent-qa.sh N --dry-run

# Status (look up IDs; don't hard-code them)
gh project view 9 --owner 3thanHead --format json --jq .id
gh project field-list 9 --owner 3thanHead --format json --jq '.fields[] | select(.name=="Status")'
gh project item-edit --project-id <PVT_id> --id <PVTI_item> --field-id <field> --single-select-option-id <option>

# Convert a draft item to an issue
gh api graphql -f query='mutation($i:ID!,$r:ID!){convertProjectV2DraftIssueItemToIssue(input:{itemId:$i,repositoryId:$r}){item{content{... on Issue{number}}}}}' \
  -f i=<PVTI_item> -f r=$(gh repo view 3thanHead/consultancy --json id --jq .id)

# Labels and titles
gh issue edit N --repo 3thanHead/consultancy --add-label "epic: platform" --remove-label "epic: sales"
gh issue edit N --repo 3thanHead/consultancy --title "..."

# Sub-issues (REST takes the issue's numeric database id, not its number)
gh api repos/3thanHead/consultancy/issues/PARENT/sub_issues
gh api -X POST repos/3thanHead/consultancy/issues/PARENT/sub_issues -F sub_issue_id=$(gh api repos/3thanHead/consultancy/issues/CHILD --jq .id)
```

## Cloud sessions

Claude Code cloud sessions refuse GraphQL, the `users/.../projectsV2` REST endpoints and the `gh project`, `gh issue` and `gh pr` commands. Use these instead:

- **Read the board:** `projects_list` from the `github-projects` MCP server (`.mcp.json`), with `method: list_project_items`, `owner: 3thanHead`, `project_number: 9`, `field_names: ["Status"]` and `perPage: 50`. Pass `pageInfo.nextCursor` as `after` until there are no more pages. Narrow it with `query`, for example `status:"In Progress","In Review",QA`. Don't assume the results are in board order; if priority matters, say you couldn't confirm it.
- **Change a status:** `projects_write` with `method: update_project_item`, `owner: 3thanHead`, `project_number: 9`, `item_owner: 3thanHead`, `item_repo: consultancy`, `issue_number: N` and `updated_field: {"name": "Status", "value": "In Progress"}`. Read the item back afterwards.
- **Issues, labels, sub-issues and PRs:** the REST API, `gh api repos/3thanHead/consultancy/...`.
- **Not available:** reordering the board, converting drafts, and every script in `scripts/`. Tell the owner these need their PC or GitHub's website.

The server's token is a network secret for `api.githubcopilot.com` on the cloud environment (a classic token with only the `project` scope), added to requests by the proxy. Never put it in `.mcp.json`. If the tools are missing or return 401, say so and ask the owner to check that secret; don't guess the board's state. On the owner's PC this server has no token, so use `gh project` there.

## Gotchas

- **The board auto-adds new repo issues.** `gh project item-add` then fails with "Content already exists". Look up the existing item instead; `apply_plan.sh` does this.
- **IDs:** project item IDs (`PVTI_…`) are not issue IDs. Read them from a fresh listing, and never type them from memory.
- **Shell errors:** `set -e` doesn't stop a loop where a `gh` failure is piped or redirected. Check results afterwards.
- **CodeQL:** private repos need paid GitHub Advanced Security for CodeQL. Use free scanners in criteria.

## Ask first

- **Closing, deleting or transferring issues**, or removing items from the board. Confirm each batch with the user.
- **Changing the epic set**, or creating board fields or views.
- **Anything that would notify other people**, such as `@mentions` or assigning others.

Creating, labelling, renaming, converting and reordering tickets when the user asks is fine without a separate confirmation.
