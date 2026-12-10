---
name: github-project
description: Manage the "Consultancy" GitHub project board and its issues. Covers writing tickets (titles, acceptance criteria and QA), breaking work into sub-issues, epic labels, converting drafts, board status and priority order. Use for any request about tickets, issues, epics, sub-issues, drafts, the backlog or the project board.
---

# GitHub project and tickets

- **Board:** project 9 "Consultancy", owned by `3thanHead`, at https://github.com/users/3thanHead/projects/9
- **Repo:** `3thanHead/consultancy`. Every ticket is an issue here.
- **Reference flow:** [lifecycle.md](lifecycle.md) has the B2B flow and the client lifecycle flowchart, and maps each step to its ticket.

## Before you start

1. **Check access.** Run `gh auth status`. Board work needs the `project` scope. If it's missing, ask the user to run `gh auth refresh -s project`. It opens a browser, so you can't run it for them.
2. **Snapshot the board first. Always.** The user edits it while you work: new drafts appear, issues get converted and titles change. Re-read it right before any bulk change, and never act on an old listing:
   ```bash
   gh project item-list 9 --owner 3thanHead --limit 1000 --format json \
     --jq '.items[] | "\(.content.type)\t#\(.content.number)\t\(.status)\t\(.labels // [] | join(","))\t\(.title)"'
   ```

## Conventions

### Ticket types
- **Board items are issues, not drafts.** When asked to clean up, convert drafts to issues. GitHub can turn a draft into an issue but not an issue back into a draft.
- **New items go to Backlog.** The Status options are Backlog, Todo, In Progress, In Review, QA and Done.
- **PRs move their tickets.** The Board status workflow (`.github/workflows/board-status.yml`) sets the status of the tickets a PR closes (`Closes #N`, `Fixes #N` or `Resolves #N` in its description or commits). Tickets it only `Refs` keep their status:
  - a PR into `develop` opened or marked ready: In Review;
  - merged: QA. A ticket stays In Review while another open PR closes it;
  - a draft, or closed without merging: back to In Progress, if it was In Review;
  - a release PR into `main` merged: no status change. A release isn't QA: each open ticket the released PRs close gets a comment naming the release.

  A PR that closes a ticket in QA (a fix after QA fails, say) moves it back to In Review. When a merge leaves every sub-issue of a parent in QA or Done (or closed), the parent moves to QA too, and so on up; it moves to Done after its end-to-end QA, by hand or through a separate QA process. Done tickets never move. Move the rest by hand: Backlog → Todo → In Progress as work starts (In Progress only while someone is working on it; take the next ticket from the top of Todo), back to Todo or Backlog when work stops, and QA → Done once the ticket has passed QA, by hand or through a separate QA process (the board then closes the issue). Never on a release alone. To catch a PR up by hand, run `REPO=3thanHead/consultancy .github/scripts/board-status.sh PR` (add `--dry-run` to only print the moves).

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
| `epic: delivery` | Solution delivery for client projects: client repos and GCP projects, access, the agentic delivery workflow, QA, UAT, deployment, offboarding and IP transfer, managed support. |
| `epic: home lab` | The home network and its link to GCP: reverse SSH tunnel, workers, open-source models, agents, IoT. |
| `epic: system` | The system architecture: one ticket per node of the [system diagram](../../../docs/system-architecture.md), with the node's spec and the tickets that build it under "Built by". |

- Keep epics very high level. Only add a new epic, or split one (for example "delivery" out of operations), when the user agrees.
- When moving an issue to another epic, remove its old epic label.

### Priority
- Priority is the order on the board; there is no Priority field. Order from the core of the platform outwards: what everything else depends on comes first, then each ring that builds on it, and the periphery (AI agents and plugins, the home lab, growth tooling) last. The `epic: system` node tickets go last: they're done when the tickets that build them are done. See [decisions.md](../../../docs/decisions.md) (2026-12-10).
- Within a ring, order by dependency. Each parent is followed by its sub-issues, and sub-issues of sub-issues follow theirs.
- Re-run the order with `scripts/reorder.sh` (below) after adding parents, passing every open top-level parent in this order. It moves only direct sub-issues, so re-place a nested block afterwards with `reorder.sh N --after M` (for example `reorder.sh 269 --after 60`), and move new sub-issues, which land at the bottom of the board, under their parent.

The current order (2026-12-10), from the core outwards:

1. **Foundations:** #169 GCP bootstrap, #22 environments, #173 database, #181 secrets, #289 monorepo layout, #177 migrations, #185 tenancy, #198 ADRs, #189 API contracts, #10 sanity, end-to-end and Playwright tests, #194 images in CI.
2. **Runtime and access:** #29 Cloud Run, #294 edge routing decision (load balancer cost, gateway), #27 IAP and IAM, #28 login, #206 gateway hardening, #21 production deployment.
3. **Core platform services:** #4 workflows service, #266, #213 object storage, #201 observability, #220 backups, #210 audit logging, #340 admin service, #18 client operations team, #11 lifecycle.
4. **Core business domain:** #435 business model, #20 pricing, #321 lead service, #31 customer portal, #438 client request pipeline, #104 proposals and the written plan, #30 agreements, #230 Documenso, #7 e-signature, #13 payments, #9 email, #19 intake and scheduling.
5. **Delivery:** #12 onboarding, #136 kickoff, #26 access, #8 infra split and client projects, #2 multi-cloud access, #38 agentic delivery, #33 backlog, #25 QA, #35 demos, #154 acceptance, #36 release, #162 handoff and export, #32 documents and IP, #39 managed support, #34 change requests, #37 renewals.
6. **Client-facing surface:** #3 website, #23 progress timeline, #24 demo showcase, #14 video calls.
7. **Growth and tooling:** #325 outreach, #330 social content, #217 dependency updates and releases, #17 feature flags.
8. **Home lab:** #301 tunnel, #305 home lab service, #310 models, #313 agents, #317 IoT.
9. **AI agents and plugins:** #15 lead research agent, #100 AI assessment, #223 LLM options.
10. **System nodes:** #350, #354, #365, #369, #376, #382, #389, #402, #407, #410, #418, #425, #430.

### MVP label
`MVP` marks the work needed for the minimum viable product. In the MVP, a prospect can find the live site, submit intake, book a discovery call, get a proposal, sign the MSA and SOW (Documenso), pay a deposit and log in to the portal, on secure production infrastructure. Delivery after signing (onboarding, backlog, QA, UAT, handoff, support) is done manually for MVP.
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
- The QA checklist depends on the kind of work (`app`, `infra`, `ci`, `docs` or `research`). Use `research` for investigation tickets: the deliverable is a written recommendation, and any spend to run it needs approval. It is defined in `scripts/apply_plan.sh`, and #10 and #25 implement the QA flow it relies on.

## Bulk ticket creation (the process)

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
