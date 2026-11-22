---
name: github-review
description: Review a pull request for bugs, post the findings as inline review comments, fix the important ones and reply to every thread, then leave the PR for the owner. Use when asked to review a PR, add review comments, address or fix review feedback, or as the review step after opening a PR.
---

# Pull request review

Run this after opening a PR, or when asked to review one. The owner reviews and merges. You never approve, merge or resolve threads.

- **Repo:** `3thanHead/auto-consultant`. PRs go into `develop`.
- **Script:** [scripts/review.sh](scripts/review.sh) (Bash with `gh` and `jq`) posts the review, lists the threads and replies to them.

## 1. Gather context

```bash
gh pr view N --repo 3thanHead/auto-consultant --json title,body,baseRefName,headRefName,state
gh pr diff N --repo 3thanHead/auto-consultant
```

- Read the whole diff, plus enough of each changed file around the changes to know how the code is called.
- Check the PR is `OPEN` with `review.sh state N`.
- The rules a change must follow are in `CLAUDE.md` and in the skill for the area: `infra`, `github-project`, `add-go-service` or `add-web-page`.

## 2. Find bugs

Look for things that are actually wrong, not for style. For each area of the diff, check:

- **Logic:** wrong conditions, off-by-one errors, unhandled empty, null or error cases, wrong order of operations, and races.
- **Errors:** failures that are swallowed. In Bash: `set -e` doesn't fire inside `$(...)` in a `local` declaration, in `<(...)`, in pipelines, or in `&&` lists. In Go: errors ignored or not wrapped, and contexts not passed down.
- **Re-runs and partial failure:** scripts and Terraform should be safe to run again after failing partway.
- **Inputs:** arguments and files are validated; quoting and injection in shell, SQL and GraphQL.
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

## 3. Post the review

Write the findings to a JSON file in the scratchpad, most severe first:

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
4. **Commit and push:** one commit, "Address review feedback on #N", listing the fixes.

## 5. Reply to every thread

```bash
.claude/skills/github-review/scripts/review.sh list N                 # id, path:line, replies
.claude/skills/github-review/scripts/review.sh reply N COMMENT_ID "Fixed in <sha>: what changed and how it was checked."
```

Give every top-level comment a reply:
- what was fixed, with the commit SHA and how it was checked; or
- why it wasn't changed; or
- the question for the owner.

Leave the threads unresolved; the owner resolves them.

## 6. Hand off

- Update the PR description if what the PR does changed, and tick its checks.
- Wait for CI with `gh pr checks N --watch`.
- Tell the user:
  - how many findings there were, and of what severity;
  - which were fixed;
  - which are waiting on them;
  - the PR link.

Then stop. Don't approve, merge or apply infrastructure. The owner reviews and merges, and infrastructure is applied only after the merge (see the `infra` skill).

## Gotchas

- **`gh pr edit` can fail** on a deprecated Projects (classic) GraphQL field. Use the REST API instead: `gh api -X PATCH repos/3thanHead/auto-consultant/pulls/N -f title=... -F body=@file.md`.
- **You can't approve or request changes on your own PR.** Reviews are always event `COMMENT`.
- **A comment on a line outside the diff fails** with a 422 error for the whole review. The `--dry-run` check catches this.
