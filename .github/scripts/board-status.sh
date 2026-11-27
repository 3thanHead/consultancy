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
#   work continues. Either way a ticket stays In Review while another open PR
#   into develop references it.
# - PR into develop, a draft or closed without merging: In Progress, but only
#   for tickets in In Review (a ticket already further along stays put).
#   The same applies to `Refs` tickets of a merged PR.
# - Release PR into main, merged: Done for the tickets that the PRs it releases
#   close (`Closes`, `Fixes` or `Resolves`). The board's "Auto-close issue"
#   workflow then closes the issue. Tickets only referenced with `Refs` stay.
# Done tickets never move.
set -euo pipefail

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

# The PR's description and commit messages, as plain text.
pr_text() {
  gh pr view "$1" -R "$REPO" --json body,commits \
    --jq '.body, (.commits[] | .messageHeadline, .messageBody)'
}

pr_json=$(gh pr view "$pr" -R "$REPO" --json state,isDraft,baseRefName,body,commits)
state=$(jq -r .state <<<"$pr_json")
draft=$(jq -r .isDraft <<<"$pr_json")
base=$(jq -r .baseRefName <<<"$pr_json")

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
  released=$(jq -r '.commits[].messageHeadline' <<<"$pr_json" |
    { grep -oE '^Merge pull request #[0-9]+|\(#[0-9]+\)$' || true; } |
    { grep -oE '[0-9]+' || true; } | sort -un)
  issues=$({
    jq -r .body <<<"$pr_json"
    for n in $released; do gh pr view "$n" -R "$REPO" --json body --jq .body; done
  } | refs "$close_ref")
else
  text=$(jq -r '.body, (.commits[] | .messageHeadline, .messageBody)' <<<"$pr_json")
  issues=$(refs "$any_ref" <<<"$text")
  closes=$(refs "$close_ref" <<<"$text")
fi

if [[ -z $issues ]]; then
  echo "PR #$pr references no tickets."
  exit 0
fi

# Tickets referenced by the other open PRs into develop. A merged PR's ticket
# stays In Review while one of those is still open.
in_review=""
if [[ $target == QA ]]; then
  others=$(gh pr list -R "$REPO" --base develop --state open --json number --jq '.[].number')
  in_review=$(for n in $others; do [[ $n == "$pr" ]] || pr_text "$n"; done | refs "$any_ref")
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

  want=$target
  if [[ $want == QA ]]; then
    if grep -qx "$n" <<<"$in_review"; then
      want="In Review"
    elif ! grep -qx "$n" <<<"$closes"; then
      want="In Progress"
    fi
  fi
  if [[ $current == Done ]]; then
    echo "#$n: Done; left as is."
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
    gh project item-edit --project-id "$project_id" --id "$(jq -r .id <<<"$item")" \
      --field-id "$field_id" --single-select-option-id "$(option_id "$want")" >/dev/null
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
