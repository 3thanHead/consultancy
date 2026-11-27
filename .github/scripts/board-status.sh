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
# - PR into develop, merged: QA for the tickets it closes (`Closes`, `Fixes`
#   or `Resolves`). Tickets it only `Refs` go back to In Progress, since their
#   work continues. A ticket stays In Review while another open PR into
#   develop closes it (or, for a `Refs` ticket, references it).
# - PR into develop, a draft or closed without merging: In Progress, but only
#   for tickets in In Review (a ticket already further along stays put).
#   The same applies to `Refs` tickets of a merged PR.
# - A PR that only `Refs` a ticket never moves it out of QA: only a PR that
#   closes it (a fix after QA fails, say) moves it back to In Review.
# - Release PR into main, merged: Done for the tickets that the PRs it releases
#   close (`Closes`, `Fixes` or `Resolves`). The board's "Auto-close issue"
#   workflow then closes the issue. Tickets only referenced with `Refs` stay.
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

any_ref='\b(close[sd]?|fix(e[sd])?|resolve[sd]?|refs?) #[0-9]+'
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
  main:MERGED) target=Done ;;
  *)
    echo "PR #$pr ($base, $state): no board change."
    exit 0
    ;;
esac

closes=""
if [[ $target == Done ]]; then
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
  closes=$issues
else
  text=$(pr_text "$pr")
  issues=$(refs "$any_ref" <<<"$text")
  closes=$(refs "$close_ref" <<<"$text")
fi

if [[ -z $issues ]]; then
  echo "PR #$pr references no tickets."
  exit 0
fi

# Tickets referenced (other_refs) and closed (other_closes) by the other open
# PRs into develop. A merged PR's ticket stays In Review while one of those
# is still open.
other_refs=""
other_closes=""
if [[ $target == QA ]]; then
  others=$(gh api --paginate "repos/$REPO/pulls?state=open&base=develop&per_page=100" --jq '.[].number')
  text=""
  for n in $others; do
    [[ $n == "$pr" ]] || text+=$'\n'$(pr_text "$n")
  done
  other_refs=$(refs "$any_ref" <<<"$text")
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

summary=()
for n in $issues; do
  # The ticket's item on this board and its current Status. A number that is
  # a pull request, or not on the board, has no item.
  if ! raw=$(gh api graphql -F owner="$owner" -F name="$name" -F number="$n" -f query='
    query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) {
        issueOrPullRequest(number: $number) {
          ... on Issue {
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
    }' --jq '.data.repository.issueOrPullRequest.projectItems.nodes // []'); then
    echo "::warning::#$n: could not look it up; skipped."
    continue
  fi
  item=$(jq -c --arg p "$project_id" 'map(select(.project.id == $p)) | first // empty' <<<"$raw")
  if [[ -z $item ]]; then
    echo "#$n: not an issue on the board; skipped."
    continue
  fi
  current=$(jq -r '.fieldValueByName.name // "No status"' <<<"$item")

  closed_here=false
  grep -qx "$n" <<<"$closes" && closed_here=true
  want=$target
  if [[ $want == QA ]]; then
    if [[ $closed_here == true ]]; then
      grep -qx "$n" <<<"$other_closes" && want="In Review"
    else
      want="In Progress"
      grep -qx "$n" <<<"$other_refs" && want="In Review"
    fi
  fi
  if [[ $current == Done ]]; then
    echo "#$n: Done; left as is."
    continue
  fi
  if [[ $current == QA && $closed_here == false ]]; then
    echo "#$n: QA, and PR #$pr only refers to it; left as is."
    continue
  fi
  if [[ $want == "In Progress" && $current != "In Review" ]]; then
    echo "#$n: $current; left as is."
    continue
  fi
  if [[ $current == "$want" ]]; then
    echo "#$n: already $want."
    continue
  fi

  if [[ $dry_run == false ]]; then
    gh api graphql -f project="$project_id" -f item="$(jq -r .id <<<"$item")" \
      -f field="$field_id" -f option="$(option_id "$want")" -f query='
        mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
          updateProjectV2ItemFieldValue(input: {
            projectId: $project, itemId: $item, fieldId: $field,
            value: { singleSelectOptionId: $option }
          }) { projectV2Item { id } }
        }' >/dev/null
  fi
  echo "#$n: $current → $want"
  summary+=("- #$n: $current → $want")
done

if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
  {
    echo "### Board status for PR #$pr"
    if ((${#summary[@]})); then printf '%s\n' "${summary[@]}"; else echo "No tickets moved."; fi
  } >>"$GITHUB_STEP_SUMMARY"
fi
