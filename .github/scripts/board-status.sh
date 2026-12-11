#!/usr/bin/env bash
# Moves the board tickets a pull request references to the Status that matches
# the PR, for the Board status workflow. Tickets come from the PR description
# and commit messages: `Closes #N`, `Fixes #N`, `Resolves #N` or `Refs #N`.
#
# Usage: board-status.sh PR [--dry-run]
# Env: GH_TOKEN (a token with the `project` and `repo` scopes), REPO
# (owner/name), PROJECT (the board's number, default 9, owned by REPO's owner).
#
# The target comes from the PR's current state, not the event that ran it, so
# running it again gives the same result:
# - PR into develop, open and ready: In Review.
# - PR into develop, merged: QA for the tickets it closes. A ticket stays In
#   Review while another open PR into develop closes it.
# - PR into develop, a draft or closed without merging: In Progress, but only
#   for tickets in In Review (a ticket already further along stays put).
# - Only the tickets a PR closes (`Closes`, `Fixes` or `Resolves`) move. A
#   ticket it only `Refs` keeps its status: its work goes on in other PRs, and
#   whether anyone is working on it is set by hand. A PR that closes a ticket
#   in QA (a fix after QA fails, say) moves it back to In Review.
# - After a merge into develop, a parent whose sub-issues are all in QA or Done
#   (or closed) moves to QA too, then its parent is checked the same way.
#   A parent moves to Done after a release (below), or by hand.
# - Release PR into main, merged: each open ticket the released PRs close
#   (`Closes`, `Fixes` or `Resolves`) gets a comment saying which release
#   shipped it. If the Release QA check (release-qa.yml: the Playwright suite)
#   passed on the merged commit, the tickets in QA move to Done, and so does
#   a parent in QA whose open sub-issues are then all Done (the board's
#   "Auto-close issue" workflow then closes them). Otherwise nothing moves,
#   and the comment says the ticket still needs QA; move it to Done by hand
#   once it's verified.
# Done tickets never move.
set -euo pipefail
# A failed gh call inside $(...) stops the script too.
shopt -s inherit_errexit

pr=${1:?usage: board-status.sh PR [--dry-run]}
dry_run=false
[[ ${2:-} == --dry-run ]] && dry_run=true
: "${REPO:?set REPO to owner/name}"
owner=${REPO%%/*}
name=${REPO#*/}
project=${PROJECT:-9}

close_ref='\b(close[sd]?|fix(e[sd])?|resolve[sd]?) #[0-9]+'

# Issue numbers referenced in the text on stdin, one per line, matching $1.
refs() { { grep -oiE "$1" || true; } | { grep -oE "[0-9]+$" || true; } | sort -un; }

# Only `gh api` is used: `gh pr` and `gh project` also check for the read:org
# scope, which PROJECT_TOKEN (`project` and `repo`) doesn't have.

# A PR's description (empty if it has none).
pr_body() { gh api "repos/$REPO/pulls/$1" --jq '.body // ""'; }

# A PR's commit messages, all of them (`gh pr view` stops at 100; the API
# lists up to 250).
commit_messages() {
  gh api --paginate "repos/$REPO/pulls/$1/commits" --jq '.[].commit.message'
}

# A PR's description and commit messages, as plain text.
pr_text() {
  pr_body "$1"
  commit_messages "$1"
}

pr_json=$(gh api "repos/$REPO/pulls/$pr")
state=$(jq -r 'if .state == "open" then "OPEN" elif .merged then "MERGED" else "CLOSED" end' <<<"$pr_json")
draft=$(jq -r .draft <<<"$pr_json")
base=$(jq -r .base.ref <<<"$pr_json")

case $base:$state in
  develop:OPEN) [[ $draft == true ]] && target="In Progress" || target="In Review" ;;
  develop:MERGED) target=QA ;;
  develop:CLOSED) target="In Progress" ;;
  main:MERGED) target=Released ;;
  *)
    echo "PR #$pr ($base, $state): no board change."
    exit 0
    ;;
esac

if [[ $target == Released ]]; then
  # A release PR's tickets are the ones closed by the PRs it releases: its
  # merge commits ("Merge pull request #N") or squashed commits ("... (#N)").
  headlines=$(gh api --paginate "repos/$REPO/pulls/$pr/commits" \
    --jq '.[].commit.message | split("\n")[0]')
  released=$(
    { grep -oE '^Merge pull request #[0-9]+|\(#[0-9]+\)$' || true; } <<<"$headlines" |
    { grep -oE '[0-9]+' || true; } | sort -un)
  text=$(pr_body "$pr")
  for n in $released; do
    text+=$'\n'$(pr_body "$n")
  done
  issues=$(refs "$close_ref" <<<"$text")

  # The Release QA check (release-qa.yml) on the merged commit: only a pass
  # moves the released tickets from QA to Done. Its latest run counts.
  head_sha=$(jq -r .head.sha <<<"$pr_json")
  release_qa=$(gh api "repos/$REPO/commits/$head_sha/check-runs?check_name=Release%20QA&per_page=100" \
    --jq '[.check_runs[] | select(.status == "completed")] | sort_by(.completed_at) | last | .conclusion // "missing"')
  if [[ $release_qa == success ]]; then
    note="Released to production in #$pr, and Release QA passed on ${head_sha:0:7}. A ticket in QA moves to Done; one in any other status stays where it is."
  else
    note="Released to production in #$pr, but Release QA didn't pass on ${head_sha:0:7} ($release_qa), so this ticket still needs QA. Move it to Done once it's verified."
  fi
  echo "Release QA on ${head_sha:0:7}: $release_qa."

  # Comment once per ticket and release (re-runs find the marker and skip).
  marker="<!-- released-in-$pr -->"
  release_notes=()
  for n in $issues; do
    issue=$(gh api "repos/$REPO/issues/$n")
    if [[ $(jq -r '.pull_request != null or .state != "open"' <<<"$issue") == true ]]; then
      echo "#$n: not an open issue; skipped."
      continue
    fi
    comments=$(gh api --paginate "repos/$REPO/issues/$n/comments" --jq '.[].body')
    if grep -qF "$marker" <<<"$comments"; then
      echo "#$n: already noted as released in #$pr."
      continue
    fi
    if [[ $dry_run == false ]]; then
      gh api "repos/$REPO/issues/$n/comments" -f body="$marker
$note" >/dev/null
    fi
    echo "#$n: noted as released in #$pr."
    release_notes+=("- #$n: released")
  done
  if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
    {
      echo "### Board status for release PR #$pr"
      echo "Release QA on ${head_sha:0:7}: $release_qa."
      if ((${#release_notes[@]})); then printf '%s\n' "${release_notes[@]}"; else echo "No tickets to note."; fi
    } >>"$GITHUB_STEP_SUMMARY"
  fi
  # A passed Release QA is the QA process for these tickets: they move from QA
  # to Done below, and so do parents whose sub-issues are then all Done.
  [[ $release_qa == success ]] || exit 0
  target=Done
else
  text=$(pr_text "$pr")
  # Only the tickets the PR closes move; ones it only refs keep their status.
  issues=$(refs "$close_ref" <<<"$text")
fi

if [[ -z $issues ]]; then
  echo "PR #$pr closes no tickets."
  exit 0
fi

# Tickets closed by the other open PRs into develop. A merged PR's ticket
# stays In Review while one of those is still open.
other_closes=""
if [[ $target == QA ]]; then
  others=$(gh api --paginate "repos/$REPO/pulls?state=open&base=develop&per_page=100" --jq '.[].number')
  text=""
  for n in $others; do
    [[ $n == "$pr" ]] || text+=$'\n'$(pr_text "$n")
  done
  other_closes=$(refs "$close_ref" <<<"$text")
fi

board=$(gh api graphql -F owner="$owner" -F number="$project" -f query='
  query($owner: String!, $number: Int!) {
    repositoryOwner(login: $owner) {
      ... on ProjectV2Owner {
        projectV2(number: $number) {
          id
          field(name: "Status") {
            ... on ProjectV2SingleSelectField { id options { id name } }
          }
        }
      }
    }
  }' --jq '.data.repositoryOwner.projectV2')
project_id=$(jq -r .id <<<"$board")
field_id=$(jq -r .field.id <<<"$board")
option_id() { jq -r --arg s "$1" '.field.options[] | select(.name == $s) | .id' <<<"$board"; }
for s in "In Progress" "In Review" QA Done; do
  if [[ -z $(option_id "$s") ]]; then
    echo "The board has no \"$s\" status." >&2
    exit 1
  fi
done

# Each ticket's Status after this run's moves, so the parent check below sees
# them (a dry run doesn't write them to the board).
declare -A status_now=()
summary=()

# Sets board item $1 (ticket #$2) from Status $3 to $4.
move() {
  if [[ $dry_run == false ]]; then
    gh api graphql -f project="$project_id" -f item="$1" \
      -f field="$field_id" -f option="$(option_id "$4")" -f query='
        mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
          updateProjectV2ItemFieldValue(input: {
            projectId: $project, itemId: $item, fieldId: $field,
            value: { singleSelectOptionId: $option }
          }) { projectV2Item { id } }
        }' >/dev/null
  fi
  status_now[$2]=$4
  echo "#$2: $3 → $4"
  summary+=("- #$2: $3 → $4")
}

# The parents of the tickets, checked after a merge.
parents=""
for n in $issues; do
  # The ticket's item on this board, its current Status and its parent. A
  # number that is a pull request, or not on the board, has no item.
  if ! raw=$(gh api graphql -F owner="$owner" -F name="$name" -F number="$n" -f query='
    query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) {
        issueOrPullRequest(number: $number) {
          ... on Issue {
            parent { number }
            projectItems(first: 20) {
              nodes {
                id
                project { id }
                fieldValueByName(name: "Status") {
                  ... on ProjectV2ItemFieldSingleSelectValue { name }
                }
              }
            }
          }
        }
      }
    }' --jq '.data.repository.issueOrPullRequest // {}'); then
    echo "::warning::#$n: could not look it up; skipped."
    continue
  fi
  parents+=" $(jq -r '.parent.number // empty' <<<"$raw")"
  item=$(jq -c --arg p "$project_id" '.projectItems.nodes // [] | map(select(.project.id == $p)) | first // empty' <<<"$raw")
  if [[ -z $item ]]; then
    echo "#$n: not an issue on the board; skipped."
    continue
  fi
  current=$(jq -r '.fieldValueByName.name // "No status"' <<<"$item")

  want=$target
  [[ $want == QA ]] && grep -qx "$n" <<<"$other_closes" && want="In Review"
  if [[ $current == Done ]]; then
    echo "#$n: Done; left as is."
    continue
  fi
  if [[ $want == "In Progress" && $current != "In Review" ]]; then
    echo "#$n: $current; left as is."
    continue
  fi
  # A release moves only tickets in QA: one sent back to In Progress (by a
  # failing test, say) isn't done.
  if [[ $want == Done && $current != QA ]]; then
    echo "#$n: $current, not QA; left as is."
    continue
  fi
  if [[ $current == "$want" ]]; then
    echo "#$n: already $want."
    continue
  fi
  move "$(jq -r .id <<<"$item")" "$n" "$current" "$want"
done

# After a merge, a parent whose open sub-issues are all in QA or Done (closed
# ones count as done, so a parent whose sub-issues are all closed moves too)
# moves to QA, and then its own parent is checked the same way. A parent still
# In Review for another open PR stays. After a release whose Release QA passed,
# a parent in QA whose open sub-issues are all Done moves to Done the same way.
#
# A parent is only marked settled once it's in QA or Done (or can't move): one
# with work left can be checked again later in the run, when a sub-issue at
# another depth moves.
declare -A settled=()
[[ $target == QA || $target == Done ]] || parents=""
while [[ -n ${parents// /} ]]; do
  next=""
  for p in $(tr ' ' '\n' <<<"$parents" | sort -un); do
    [[ -z ${settled[$p]:-} ]] || continue
    if ! raw=$(gh api graphql -F owner="$owner" -F name="$name" -F number="$p" -f query='
      query($owner: String!, $name: String!, $number: Int!) {
        repository(owner: $owner, name: $name) {
          issue(number: $number) {
            parent { number }
            projectItems(first: 20) {
              nodes {
                id
                project { id }
                fieldValueByName(name: "Status") {
                  ... on ProjectV2ItemFieldSingleSelectValue { name }
                }
              }
            }
            subIssues(first: 100) {
              totalCount
              nodes {
                number
                state
                projectItems(first: 20) {
                  nodes {
                    project { id }
                    fieldValueByName(name: "Status") {
                      ... on ProjectV2ItemFieldSingleSelectValue { name }
                    }
                  }
                }
              }
            }
          }
        }
      }' --jq '.data.repository.issue // empty') || [[ -z $raw ]]; then
      echo "::warning::#$p (parent): could not look it up; skipped."
      settled[$p]=1
      continue
    fi
    item=$(jq -c --arg p "$project_id" '.projectItems.nodes | map(select(.project.id == $p)) | first // empty' <<<"$raw")
    if [[ -z $item ]]; then
      echo "#$p (parent): not on the board; skipped."
      settled[$p]=1
      continue
    fi
    if (($(jq -r .subIssues.totalCount <<<"$raw") > 100)); then
      echo "::warning::#$p (parent): over 100 sub-issues; check it by hand."
      settled[$p]=1
      continue
    fi
    current=${status_now[$p]:-$(jq -r '.fieldValueByName.name // "No status"' <<<"$item")}

    # Open sub-issues and their Status ("No status" if not on the board).
    pending=""
    while IFS=$'\t' read -r sub status; do
      [[ -n $sub ]] || continue
      status=${status_now[$sub]:-$status}
      if [[ $target == Done ]]; then
        [[ $status == Done ]] || pending+=" #$sub ($status)"
      else
        [[ $status == QA || $status == Done ]] || pending+=" #$sub ($status)"
      fi
    done < <(jq -r --arg p "$project_id" '.subIssues.nodes[] | select(.state == "OPEN") |
      "\(.number)\t\(.projectItems.nodes | map(select(.project.id == $p)) | first | .fieldValueByName.name // "No status")"' <<<"$raw")

    if [[ -n $pending ]]; then
      echo "#$p (parent): sub-issues not in $target yet:$pending; left as is."
      continue
    fi
    if [[ $current == "In Review" ]] && grep -qx "$p" <<<"$other_closes"; then
      echo "#$p (parent): In Review for another open PR; left as is."
      settled[$p]=1
      continue
    fi
    if [[ $target == Done ]]; then
      # A parent reaches Done from QA, where its sub-issues' merges put it.
      if [[ $current == Done ]]; then
        echo "#$p (parent): already Done."
      elif [[ $current == QA ]]; then
        move "$(jq -r .id <<<"$item")" "$p" "$current" Done
      else
        echo "#$p (parent): $current, not QA; left as is."
      fi
    elif [[ $current == QA || $current == Done ]]; then
      echo "#$p (parent): already $current."
    else
      move "$(jq -r .id <<<"$item")" "$p" "$current" QA
    fi
    settled[$p]=1
    next+=" $(jq -r '.parent.number // empty' <<<"$raw")"
  done
  parents=$next
done

if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
  {
    echo "### Board status for PR #$pr"
    if ((${#summary[@]})); then printf '%s\n' "${summary[@]}"; else echo "No tickets moved."; fi
  } >>"$GITHUB_STEP_SUMMARY"
fi
