---
name: github-review
description: Open pull requests linked to their tickets (Refs #N in every commit, Closes or Refs in the description, screenshots when it changes the UI), get the Claude review that CI runs on every PR (or review by hand when it skips), fix the important findings and reply to every thread, then leave the PR for the owner. Use when asked to review a PR, add review comments, address or fix review feedback, open or put up a PR, or as the review step after opening a PR.
---

# Pull request review

Run this after opening a PR, or when asked to review one. Open a PR only when the owner says "push" (see "Pull requests" in `CLAUDE.md`). The owner reviews and merges. You never approve, merge or resolve threads.

**CI reviews every PR.** The `Claude review` check ([claude-review.yml](../../../.github/workflows/claude-review.yml)) runs Claude Code on each non-draft PR into `develop` after CI finishes. It posts inline comments for important findings and posts its summary as a comment-only PR review. The Cost check (`cost-check.yml`) writes a `## Cost check` section in the PR description. The Security scan (in `ci.yml`) passes on a vulnerable dependency but posts a `## Security scan` review requesting changes; treat each scan it names as an important finding, and fix it in the PR or say in your hand-off why not. Your job is to read its findings, fix them and reply. Review by hand (step 2b) only when that check is skipped.

**Release PRs (`develop` → `main`) get no review.** Their code was already reviewed in its own PR into `develop`, so the CI review skips them, and you don't post findings or review comments on them. They get the Release QA check (the Playwright suite) instead: if it fails, the PR is back in draft; read its comment and fix the failing tests on `develop`, never by marking the PR ready. `review.sh post` refuses a PR into `main`. Step 0 (ticket links) still applies.

- **Repo:** `3thanHead/consultancy`. PRs always go into `develop`: open them with `gh pr create --base develop`, because the repo's default branch is `main` and `gh` targets it otherwise. The only exception: when the owner explicitly says "open PR to main", open a release PR from `develop` into `main` (`gh pr create --base main --head develop`), never from a feature branch.
- **Scripts:** [scripts/review.sh](scripts/review.sh) (Bash with `gh` and `jq`) posts a manual review, lists the threads and replies to them; [scripts/screenshots.sh](scripts/screenshots.sh) uploads screenshots for the PR description (step 0b).

## 0. Open the PR linked to its tickets

Every PR is tied to the board tickets it works on, so each issue shows the PR and its commits.

- **Commits:** end every commit message with a `Refs #N` line for each ticket the commit works on, just above the `Co-Authored-By` trailer. Pushing the commit adds a link to it on the issue's timeline.
- **PR description:** end it with a line listing every ticket:
  - `Closes #N` for tickets this PR finishes;
  - `Refs #N` for tickets it only advances, or for parent issues.
  This adds the PR to each issue's timeline.
- **Find the numbers first:** use the `github-project` skill's board snapshot. If a change has no ticket, ask whether to create one (in Backlog) rather than leaving it unlinked.
- **The default branch is `main`, and PRs go into `develop`.** Because of that, `Closes #N` neither closes the issue nor adds the PR to the issue's Development panel when the PR merges into `develop`. Until the ticket is moved to Done, the timeline links are what connect the issue to the PR. The Board status workflow moves the tickets the PR closes: In Review when the PR opens, QA when it merges (tickets it only `Refs` keep their status), and a release only comments on its tickets: Done is set by hand (or a separate QA process) after QA, so use `Closes` only for tickets the PR finishes. If the workflow is skipped (no `PROJECT_TOKEN` secret), move them with the `github-project` skill.
- **Don't rewrite pushed commits** just to add a reference. Put the missing `Refs #N` in the PR description and in later commits.

## 0b. Add screenshots when the PR changes the UI

A PR that changes what a user sees in a web app (a page, component, style, image or `index.html` under `apps/<app>/`) shows it in its description, so the owner can review it without running it. A PR that changes only code behind the screen, tests or docs needs none.

- **What to capture:** each page or state the PR adds or changes, at desktop (1280×800) and mobile (iPhone 13, 390×844), at 2× or 3× pixel density so text stays sharp when GitHub scales the image down; a 1× screenshot looks blurry there. Capture the states the change is about: an empty list, an error, a filled form, a keyboard focus ring. For a change to an existing screen, add a before shot too.
- **Only fake data: the repo is public, and so is every screenshot.** Capture the local stack with its fake or local implementations and data you made up. Never show a real lead, person, email address, client name, token or anything from the owner's own accounts. Look at every image before you upload it.
- **Capture** from your worktree's dev server (`make web-dev APP=<app>` under the `stack` lock, or `npx vite --port <free port> --strictPort` in `apps/<app>` when the stack is someone else's) with [scripts/capture.mjs](scripts/capture.mjs), which writes `<prefix>-desktop.png` (at 2×) and `<prefix>-mobile.png` (at 3×), full page:
  ```sh
  SHOTS=<scratchpad>/shots-<PR>; mkdir -p "$SHOTS"
  node .claude/skills/github-review/scripts/capture.mjs http://localhost:5173/ "$SHOTS/home"
  ```
  It uses the Chromium that `make web-e2e-install` installs; `npx playwright screenshot --device` always uses WebKit, which isn't installed. For before shots, run the same on a dev server started from a worktree on `origin/develop` (another claim's, or a temporary one), or take them before you change anything. For a state that needs clicks or typing, copy the script to an untracked file at the repo root (it must sit inside the repo to find Playwright), add the steps before `page.screenshot`, run it and delete it; keep its `deviceScaleFactor`, and crop a small state with `clip` rather than shrinking the page. Name files `<page>[-<state>][-before]-<desktop|mobile>.png`, and keep them in the scratchpad, never in the repo.
- **Upload** with [scripts/screenshots.sh](scripts/screenshots.sh) once the PR exists, since the PR number names their folder:
  ```sh
  .claude/skills/github-review/scripts/screenshots.sh N "$SHOTS"/*.png --dry-run
  .claude/skills/github-review/scripts/screenshots.sh N "$SHOTS"/*.png
  ```
  It commits them to the `pr-screenshots` branch under `pr-N/`, without touching your worktree or branch, and prints a Markdown image link for each, pinned to that commit. The branch holds only images, runs no CI and is never merged.
- **Description:** put them in a `## Screenshots` section above the ticket lines, a `###` heading per screen. Under each, a table with a Before column (for a changed screen) and an After column, the desktop shots in one row and the mobile shots in the next. Write each as `<img src="URL" alt="what it shows" width="420">` (200 for mobile): two desktop shots fit side by side, and the high-density images stay sharp at those widths, even on a high-density screen. Add it with the REST PATCH in "Gotchas", keeping the Cost check section, before you start step 2.
- **Keep them current:** when a review fix or a later push changes the screen, capture and upload again, and replace the links. Same-named files replace the old ones on the branch.

## 1. Gather context

```bash
gh pr view N --repo 3thanHead/consultancy --json title,body,baseRefName,headRefName,state
gh pr diff N --repo 3thanHead/consultancy
```

- Read the whole diff, plus enough of each changed file around the changes to know how the code is called.
- Check the PR is `OPEN` with `review.sh state N`.
- The rules a change must follow are in `CLAUDE.md` and in the skill for the area: `infra`, `github-project`, `add-go-service` or `add-web-page`.

## 2. Get the review

### 2a. The CI review (normal case)

Wait for the check, then read what it posted:

```bash
gh pr checks N --repo 3thanHead/consultancy --watch      # wait for "Claude review"
.claude/skills/github-review/scripts/review.sh list N     # its inline comments
gh pr view N --repo 3thanHead/consultancy --json reviews --jq '.reviews[] | select(.body | startswith("## Claude review")) | .body'  # its summaries, latest last
gh pr view N --repo 3thanHead/consultancy --json body --jq .body                  # the "## Cost check" section
gh pr view N --repo 3thanHead/consultancy --json reviews --jq '.reviews[] | select(.state == "CHANGES_REQUESTED" and (.body | startswith("## Security scan"))) | .body'  # Security scan findings still standing
```

- It reviews after CI finishes, so it can take as long as CI plus a few minutes. Each push starts a new review and cancels the one in progress.
- **Check each finding before fixing it.** Trace the code or reproduce it, as in 2b. If a finding is wrong, don't change the code; say why in the reply.
- Findings in the summary that have no line (for example something missing from the PR) are fixed the same way. Don't answer them in a separate PR comment, which only repeats the review: list what was fixed (and why anything wasn't) in the fix commit's message, and put questions for the owner in your hand-off. A Cost check verdict of "May cost money" is for the owner: say so in your hand-off, and never add the `cost approved` label.

**A green check doesn't mean it reviewed.** When it can't review, the check still passes, and it posts nothing. Treat the review as skipped if the check passed but no `## Claude review` PR review names the PR's head commit (its last line, "Commit abc1234"). That happens when:
- the `CLAUDE_CODE_OAUTH_TOKEN` secret isn't set (the log has a notice);
- the PR changes `claude-review.yml` itself;
- the workflow isn't on `main` yet, or differs from the copy there.

The check doesn't run at all on a draft or a release PR into `main`. The Cost check does run on a release PR; its section goes in the release's description, and only the owner adds `cost approved`. If the review was skipped, except for a release PR, review by hand with 2b.

### 2b. Manual review (when the CI review is skipped)

Look for things that are actually wrong, not for style. For each area of the diff, check:

- **Logic:** wrong conditions, off-by-one errors, unhandled empty, null or error cases, wrong order of operations, and races.
- **Errors:** failures that are swallowed. In Bash: `set -e` doesn't fire inside `$(...)` in a `local` declaration, in `<(...)`, in pipelines, or in `&&` lists. In Go: errors ignored or not wrapped, and contexts not passed down.
- **Re-runs and partial failure:** scripts and Terraform should be safe to run again after failing partway.
- **Inputs:** arguments and files are validated; quoting and injection in shell, SQL and GraphQL.
- **Breaks elsewhere:** for every name, path, signature, route, env var, config key or schema the PR changes, Grep for what depends on it: callers, docs and skills; the contracts between each app's `apps/<name>/src/api/client.ts`, the gateway and the services; `.env.example`, docker-compose and Terraform for env vars; the Dockerfile, Makefile, `go.work`, CI and Terraform roots; stored data and migrations; workflow templates; and tests deleted or weakened to pass.
- **Code smells that will cause failures:** duplicated logic or constants that will drift, hard-coded URLs, ports, IDs or paths, network calls without a timeout or limit, unbounded growth, untested error paths, behaviour that only works locally or only in the cloud. A smell is a nit unless you can show the failure.
- **Security:** secrets, keys, tfvars or state committed; IAM broader than needed; public endpoints; personal data such as email addresses in code.
- **Project rules:**
  - Local-first: `make dev` still works with no GCP.
  - Free tier: anything that can cost money needs approval.
  - No placeholders.
  - No Python; use Bash or Go.
  - Pinned versions.
- **Docs and tickets:** the README, skills and the PR description match what the code does.

**Verify each finding before posting it.** Trace the code path, or reproduce it with a small command, a dry run or a fake (for example a stub `gh` on `PATH`). Drop anything you can't make concrete.

Each finding needs:
- **Severity:** `important` (a bug, a broken rule or a security issue) or `nit` (minor and optional).
- **A failure scenario:** concrete input or state, and the wrong result it causes.
- **A suggested fix.**

Quality over quantity: a few real findings beat many speculative ones.

## 3. Post a manual review (2b only)

The CI review posts its own comments, so skip this step when it ran. Write the findings to a JSON file in the scratchpad, most severe first:

```json
[
  {"path": "infra/terraform/projects/main.tf", "line": 12, "severity": "important",
   "title": "Prod project created without a billing link",
   "body": "What is wrong.\n\n**Failure:** input/state → wrong result.\n\n**Fix:** what to change."}
]
```

`line` is the line number in the PR's version of the file, and it must be an added or context line in the diff.

```bash
.claude/skills/github-review/scripts/review.sh post N findings.json --dry-run   # checks every line is in the diff
.claude/skills/github-review/scripts/review.sh post N findings.json
```

- This posts **one** review (event `COMMENT`) with all the inline comments, so there is one notification, not one per comment.
- Don't `@mention` anyone in a comment unless the owner needs to make a decision there.
- If there are no findings, don't post a review. Just tell the user.

## 4. Fix the important findings

1. **Triage:**
   - Fix every `important` finding.
   - Fix a `nit` only if it is small and clearly right.
   - If a finding needs the owner's decision (scope, cost, or a choice they already made), don't change the code. Ask in the reply.
2. **Before pushing, check the PR is still `OPEN`** with `review.sh state N`. If it was merged meanwhile, put the fixes on a new branch off `develop` and open a follow-up PR. Never push to a merged branch and assume it landed.
3. **Fix and check:** make the fixes, test them the way you verified the findings, and run `make ci` (or the narrower checks for the area).
4. **Commit and push:** one commit, "Address review feedback on #N" (N is the PR), listing the fixes and ending with the same `Refs #N` ticket lines as the PR. The PR is already open, so push without asking, unless a fix needs the owner (see "Pull requests" in `CLAUDE.md`): then leave it unstaged and ask.

## 5. Reply to every thread

```bash
.claude/skills/github-review/scripts/review.sh list N                 # id, path:line, replies
.claude/skills/github-review/scripts/review.sh reply N COMMENT_ID "Fixed in <sha>: what changed and how it was checked."
```

Give every inline comment thread a reply, from the CI review or a manual one:
- what was fixed, with the commit SHA and how it was checked; or
- why it wasn't changed; or
- the question for the owner.

Leave the threads unresolved; the owner resolves them.

Reply only in inline threads. Don't post a PR comment that answers the review summary or restates its findings: the summary already says them, and the fix commit and your hand-off say what happened to them.

## 6. Hand off

- Update the PR description if what the PR does changed, and tick its checks. If the PR changes the UI, check its `## Screenshots` show the screens as they are now (step 0b).
- Wait for CI with `gh pr checks N --watch`. Your fix push starts a new CI review: read what it posts, and handle any new important findings the same way. Stop after a round with no new important findings.
- Tell the user:
  - whether the CI review ran or you reviewed by hand;
  - how many findings there were, and of what severity;
  - which were fixed;
  - which are waiting on them;
  - the PR link, and, for a UI change, that its screenshots are in the description.
- If the PR adds a migration, ask about running it (step 7).

Then stop. Don't approve, merge or apply infrastructure. The owner reviews and merges, and infrastructure is applied only after the merge (see the `infra` skill).

## 7. Ask about new migrations

Migrations are applied by hand (README, "Migrations"), so a new `apps/<name>/migrations/*.sql` file does nothing until someone runs it. When your work adds one, or a PR that adds one has just merged, end your message with a question naming the file, what it changes and the choices still open:

| Choice | Runs | Offer it |
|---|---|---|
| **Local** | `make migrate` | Once the migration is tested, before or after the merge |
| **Dev** (Neon) | `make migrate-dev` | Only once the PR has merged |

For example: "`0002_track_stages.sql` adds the lead stage history. Do you want me to migrate **local**, **dev** or both?"

- **Check first.** `make db-check` and `make db-check-dev` only read, and show what's pending. Don't ask about an environment that's up to date. If a check can't connect, say so and give the command to run instead.
- **Run only what the owner picks**, then run that environment's check again and report the result. A yes covers the migrations you named, so ask again for later ones.
- **Why dev waits for the merge:** an applied file never runs again, so a fix made in review wouldn't reach a database that already has it. Before the merge, offer local only, and say you'll ask about dev afterwards. If a file changes after it ran locally, tell the owner the local database needs it redone.
- **Never offer prod here.** The owner asks for it, after dev has been checked.
- **Connection strings hold passwords.** Make reads them from `.env`; never `source`, print or paste them. A claim's worktree links `.env` from the main checkout (`session-board` skill); another worktree may have no `.env`, so run the target where the owner's `.env` is, or give them the command.

## Gotchas

- **`gh pr edit` can fail** on a deprecated Projects (classic) GraphQL field. Use the REST API instead: `gh api -X PATCH repos/3thanHead/consultancy/pulls/N -f title=... -F body=@file.md`.
- **Keep the CI section when you edit a description.** `gh api -X PATCH ... -F body=@file` replaces the whole description, so read the current one first and keep everything from `<!-- cost-check:start -->` to `<!-- cost-check:end -->`. Otherwise the report disappears until the next push.
- **You can't approve or request changes on your own PR.** Reviews are always event `COMMENT`.
- **A comment on a line outside the diff fails** with a 422 error for the whole review. The `--dry-run` check catches this.
