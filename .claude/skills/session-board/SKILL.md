---
name: session-board
description: Coordinate the Claude Code sessions (windows) working on this repo at the same time. Claim a ticket on the shared session board before changing code, work in that claim's own worktree and branch off develop, declare the paths you'll touch, lock the shared local stack, check for clashes before pushing, and release when the PR merges. Use at the start of any coding work, when picking up a ticket, before running make dev, make up or make web-e2e, before pushing, and whenever asked what other sessions or agents are doing.
---

# Session board

Several Claude Code windows often work on this repo at once. The session board shows which session is doing what right now, so sessions don't take the same work, edit the same files or build PRs on top of each other.

**Every session that changes code claims first, even when it's the only session running.**

## Where things live

| Layer | Answers | Source | Who changes it |
|---|---|---|---|
| GitHub project board | What to build, in what order, and how far each ticket has got | Project 9 (`github-project` skill) | The owner, the Board status workflow, and `board.sh claim` (Backlog or Todo → In Progress) |
| Session board | Who is on it right now: session, worktree, branch, paths, PR, locks | `.claude/board/board.md` in the main checkout, rendered from `state.json` | Only [scripts/board.sh](scripts/board.sh) |
| Git | The work itself | One worktree, branch and PR per claim | The session holding the claim |

- **The session board is local.** It lives in the main checkout's `.claude/board/`, which is gitignored, and every worktree shares it. It is never committed, so it never causes merge conflicts.
- **Never edit `board.md` or `state.json` by hand.** Every change goes through `board.sh` under a file lock, so two sessions can't claim the same thing at the same moment.
- **Run the script by its path:** `.claude/skills/session-board/scripts/board.sh`, from the main checkout or any worktree. Below it's written `board.sh`.
- **A session is identified by `CLAUDE_CODE_SESSION_ID`.** Each claim gets a name, `<ticket>-<slug>` (for example `536-use-ollama-models-in-the-agents`), which is also its worktree's folder name and the end of its branch name.

## 1. Start of a session

1. **Read the board.** A SessionStart hook prints it in brief when a session starts. It marks your own claims `(YOU)`. For the full view, run `board.sh show`.
2. **Sync it with GitHub:** run `board.sh sync`. It records PRs that other sessions have opened. It also releases your claims whose PRs have merged, and removes their worktrees if nothing would be lost.
3. **Resuming earlier work?** After `/clear` or a restart, your session ID changes. Take the claim back with `board.sh adopt N`. Only adopt a claim that you know is yours.

## 2. Pick and claim

1. **Pick from the top of Todo** on the GitHub board (`github-project` skill), skipping:
   - tickets already claimed, and the parents or sub-issues of claimed tickets;
   - tickets that need code that's still in another claim's unmerged branch (see "No stacked PRs");
   - tickets whose paths clearly overlap a claim on the board.
2. **Prefer sub-issues.** Parallel sessions split a parent by each taking one of its sub-issues. Claim a whole parent only when its parts can't sensibly ship separately.
3. **Claim it,** with your best guess of the paths you'll change:
   ```bash
   board.sh claim 536 --area apps/agents/internal/llm --area apps/agents/README.md
   ```
   The claim is refused if:
   - another session holds the ticket, or its parent or a sub-issue;
   - a declared path overlaps another claim's. Pass `--force` only when your edits there are small and you've told that session, with `board.sh log`.

   If the claim goes through, the script:
   - creates the worktree `.claude/worktrees/<name>`, on the branch `feature/<name>` from `origin/develop`. It reuses the ticket's branch only if that branch hasn't merged yet;
   - links `.env` from the main checkout into the worktree;
   - moves the ticket to In Progress on GitHub if it was in Backlog or Todo.
4. **Enter the worktree:** call EnterWorktree with `path` set to the worktree the claim printed. From then on, every read, edit and command happens inside it. If the tool `mcp__claude-vscode__renameSession` is available, rename the session to the claim's name, so other sessions can find it in ListAgents.

**Hold one claim you're actively working on at a time.** A claim whose PR is in review doesn't count, so you can take the next ticket while one waits for the owner.

## 3. While you work

- **Stay in your worktree.** Never edit the main checkout or another session's worktree, even to fix something small; tell that session instead. The main checkout stays clean on `develop`. When several sessions are open, sessions only run `board.sh` from it.
- **Keep the board current:**
  - `board.sh area PATH...` before you start on paths you didn't declare. It's refused if another claim holds them.
  - `board.sh note "writing tests"` at each step. It is also your heartbeat: a claim with no heartbeat for 4 hours shows as **STALE**.
- **Take a lock for anything shared on this machine.** Run `board.sh lock RESOURCE "why"`, and `board.sh unlock RESOURCE` as soon as you're done:

  | Resource | Take it for | Why |
  |---|---|---|
  | `stack` | `make dev`, `make up`/`down`, `make web-e2e`, `make migrate`, `make db-up` | The services, Vite (5173, 5174, 5175) and Postgres (5432) use fixed ports. Playwright reuses whatever stack is already running, so it would quietly test another session's code. |
  | `github-board` | `reorder.sh`, `apply_plan.sh`, and other bulk ticket or board edits | Two bulk edits at once corrupt the board order. |
  | `release` | Opening or updating the release PR when the owner says "open PR to main" | There is one release at a time. |

  Run `make ci` and `make test-*` freely, without a lock: their Postgres tests each create their own database.
- **Talk to other sessions:**
  - `board.sh log "message"` puts a line on the board that every session sees, for example "renamed the `web-test` target; rebase after PR #560 merges".
  - If ListAgents and SendMessage are available, you can message a session directly by its claim name.
  - Never release, unlock or adopt another session's claim or lock without the owner's OK. A stale claim or lock (no heartbeat, or held, for 4 hours) is the owner's to reassign or unlock.

## 4. Keep conflicts small

- **One claim, one branch, one PR, into `develop`.** Keep the PR to its ticket. Small PRs merge sooner and clash less.
- **Shared files.** The script warns about these rather than refusing them: `Makefile`, `go.work`, the npm lockfile and `package.json`, `docker-compose.yml`, `.env.example`, `README.md`, `CLAUDE.md`, `docs/decisions.md`, `docs/system-architecture.md`, `.github/workflows/` and `.claude/settings.json`.
  - Change only the lines you need there. Add new entries next to related ones, not as a reformat, a re-sort or a rewrap of the file.
  - `docs/decisions.md` takes new entries at the top, so every concurrent PR edits the same spot. When resolving a conflict there, keep both entries, newest date first.
  - **Never hand-merge a lockfile** (`package-lock.json`, `go.sum`, `go.work.sum`). Take develop's version, then regenerate it with `npm install` or `go mod tidy`.
- **Before every push,** run `board.sh check`. It lists the files your branch changes that other active claims also change or have declared: `CLASH` for ordinary files, `shared` for the shared files above. It also lists the files develop changed since your branch started that you change too.
  - **Clash:** agree with that session who goes first, using `board.sh log`. The one that merges second brings develop in and resolves the conflict.
  - **Drift:** bring develop in now, while the conflict is small.
- **Bringing develop in:**
  - **Before the first push:** `git fetch origin develop && git rebase origin/develop`.
  - **After the PR exists:** `git merge origin/develop`, so you never force-push a branch that's under review.

## 5. No stacked PRs

- Every branch starts from `origin/develop`. `claim` creates new branches there. It reuses the ticket's existing branch only if that branch hasn't merged yet, and then says how far behind develop it is, so bring develop in first. Never branch from another feature branch, and never set a PR's base to anything but `develop`. `board.sh pr` refuses any other base.
- If your ticket needs code that's still in another claim's open PR:
  - pick other work until it merges;
  - or, if the dependency is small, move that piece into the earlier ticket and say so to its session.

  Never copy its commits into your branch.
- If two tickets can't be split, they belong in one claim. Release the second ticket, or claim their parent.

## 6. PR, merge and release

1. **Push and PR** follow `CLAUDE.md`: the owner says "push", and then you run the `github-review` skill. After opening the PR, run `board.sh pr PR_NUMBER`; `sync` also finds it.
2. **Review fixes** go on the same branch, in the same worktree, under the same claim.
3. **After the merge,** run `board.sh sync`. It releases the claim, then removes the worktree and the merged branch if they're clean. Leave the worktree (ExitWorktree with `keep`) before that, or run `sync` from the main checkout. The Board status workflow moves the ticket to QA on GitHub.
4. **Stopping without a PR:** run `board.sh release --status todo`, or `--status backlog`, which also moves the ticket back on GitHub. Commit or push nothing the owner hasn't asked for. Add `--keep-worktree` to keep the branch for later; claiming the ticket again goes back to that worktree; the script never deletes uncommitted work or commits that aren't pushed.

## Commands

```text
board.sh show [--brief]                 the board (also printed when a session starts)
board.sh sync                           record PRs, release your merged claims
board.sh claim N [--area PATH]... [--force]
board.sh adopt N                        take your own claim back after /clear or a restart
board.sh area [N] PATH...               add paths you'll change
board.sh note [N] TEXT                  say what you're doing (heartbeat)
board.sh pr [N] PR                      record the claim's PR (must target develop)
board.sh check [N]                      clashes with other claims, and develop drift; exits 1 on a clash
board.sh release [N] [--status todo|backlog] [--keep-worktree]
board.sh lock stack|github-board|release [REASON]
board.sh unlock RESOURCE
board.sh log TEXT                       a message every session sees
```

`N` defaults to the claim whose worktree you're in. Paths are prefixes: `apps/lead` covers everything under it. Set `BOARD_STALE_HOURS` to change the stale threshold from 4 hours.
