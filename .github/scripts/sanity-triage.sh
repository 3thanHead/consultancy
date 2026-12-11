#!/usr/bin/env bash
# Turns failing Playwright tests into board work, for the nightly sanity run
# and the release gate. Each test names the ticket it verifies (`@ticket-N`,
# see scripts/e2e-tags.sh); per ticket:
# - In QA: the feature didn't pass QA. Move it back to In Progress, with a
#   comment naming the failing tests and linking the run.
# - Done (or closed): a regression in an existing feature. Open a ticket in
#   Todo titled `BUG: <test title>`, with the feature ticket's epic label and
#   a link to it; if that bug is already open, comment on it instead.
# - Any other status (work still under way): left as is, and listed.
# An untagged test is treated as a regression with no feature ticket.
# Prints a Markdown summary of what it did.
#
# Usage: sanity-triage.sh RESULTS [--dry-run]
#   RESULTS: Playwright's JSON report (playwright-report/results.json).
#   --dry-run: print the moves, comments and bugs without making them.
# Env: GH_TOKEN (the `project` and `repo` scopes), REPO (owner/name),
#      SOURCE (where the failure was seen, e.g. "the nightly sanity run"),
#      RUN_URL, PROJECT (the board's number, default 9).
set -euo pipefail
shopt -s inherit_errexit

results=${1:?usage: sanity-triage.sh RESULTS [--dry-run]}
dry_run=false
[[ ${2:-} == --dry-run ]] && dry_run=true
: "${REPO:?}" "${SOURCE:?}" "${RUN_URL:?}"
project=${PROJECT:-9}
owner=${REPO%%/*}
name=${REPO#*/}
fallback_epic="epic: platform"
here=$(cd "$(dirname "$0")/../.." && pwd)

failures=$("$here/scripts/e2e-failures.sh" list "$results")
if [[ -z $failures ]]; then
  echo "No Playwright test failed; nothing to triage."
  exit 0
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
for s in "In Progress" Todo; do
  [[ -n $(option_id "$s") ]] || { echo "The board has no \"$s\" status." >&2; exit 1; }
done

# Sets the board item for issue node $1 to Status $2, adding it to the board
# first if it isn't there (adding is idempotent).
set_status() {
  local item
  item=$(gh api graphql -f project="$project_id" -f content="$1" -f query='
    mutation($project: ID!, $content: ID!) {
      addProjectV2ItemById(input: { projectId: $project, contentId: $content }) { item { id } }
    }' --jq '.data.addProjectV2ItemById.item.id')
  gh api graphql -f project="$project_id" -f item="$item" -f field="$field_id" \
    -f option="$(option_id "$2")" -f query='
    mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
      updateProjectV2ItemFieldValue(input: {
        projectId: $project, itemId: $item, fieldId: $field,
        value: { singleSelectOptionId: $option }
      }) { projectV2Item { id } }
    }' >/dev/null
}

# Ticket $1 as JSON: node id, title, state, epic label and board Status.
ticket() {
  gh api graphql -F owner="$owner" -F name="$name" -F number="$1" -f query='
    query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) {
        issue(number: $number) {
          id title state
          labels(first: 20) { nodes { name } }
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
    }' --jq '.data.repository.issue' |
    jq -c --arg p "$project_id" '{
      id, title, state,
      epic: ([.labels.nodes[].name | select(startswith("epic: "))] | first // null),
      status: (.projectItems.nodes | map(select(.project.id == $p)) | first | .fieldValueByName.name // "No status")
    }'
}

# The failing tests of ticket $1, as a Markdown list.
tests_of() {
  awk -F'\t' -v t="$1" '$1 == t { printf "- `%s` (%s, `%s`): %s\n", $2, $3, $4, $5 }' <<<"$failures"
}

# Opens a bug for failing test line $1 (TSV), against feature ticket $2 (or
# none) with epic $3, or comments on the open bug with the same title.
bug() {
  local ticket=$2 epic=$3 title test project where error existing feature body
  IFS=$'\t' read -r _ test project where error <<<"$1"
  title="BUG: $test"
  existing=$(gh issue list --repo "$REPO" --state open --search "\"$title\" in:title" --json number,title |
    jq -r --arg t "$title" '.[] | select(.title == $t) | .number' | head -n 1)
  if [[ -n $existing ]]; then
    $dry_run || gh issue comment "$existing" --repo "$REPO" \
      --body "Still failing in $SOURCE: \`$test\` ($project, \`$where\`): $error. [Run]($RUN_URL)" >/dev/null
    echo "- #$existing $title: still failing; commented"
    return
  fi
  feature="no ticket (the test has no \`@ticket-N\` tag)"
  [[ $ticket != none ]] && feature="#$ticket, which is Done, so this is a regression in an existing feature"
  body=$(cat <<EOF
## Summary

\`$test\` ($project, \`$where\`) fails in $SOURCE: $error

It verifies $feature. [Run]($RUN_URL), with the report, traces and screenshots as its \`playwright-report\` artifact.

## Acceptance criteria

- [ ] \`$test\` passes again in \`make web-e2e\`
- [ ] The cause is fixed, and a test covers it

## QA

- [ ] The next nightly sanity run passes this test
EOF
)
  if $dry_run; then
    echo "- would open \"$title\" in Todo ($epic)"
    return
  fi
  local url num node
  url=$(gh issue create --repo "$REPO" --title "$title" --label "$epic" --body "$body")
  num=${url##*/}
  node=$(gh api "repos/$REPO/issues/$num" --jq .node_id)
  set_status "$node" Todo
  echo "- #$num $title: opened in Todo"
}

echo "## Sanity triage"
echo
echo "Failures in $SOURCE ([run]($RUN_URL)):"
echo
for t in $(cut -f1 <<<"$failures" | sort -u); do
  if [[ $t == none ]]; then
    while IFS= read -r line; do bug "$line" none "$fallback_epic"; done < <(awk -F'\t' '$1 == "none"' <<<"$failures")
    continue
  fi
  if ! info=$(ticket "$t") || [[ $info == null || -z $info ]]; then
    echo "- #$t: couldn't read the ticket; left as is"
    continue
  fi
  status=$(jq -r .status <<<"$info")
  state=$(jq -r .state <<<"$info")
  label="#$t $(jq -r .title <<<"$info")"
  if [[ $status == QA ]]; then
    if ! $dry_run; then
      set_status "$(jq -r .id <<<"$info")" "In Progress"
      gh issue comment "$t" --repo "$REPO" --body "$(printf 'Failed QA in %s, so this is back In Progress. Failing tests:\n\n%s\n\n[Run](%s), with the report, traces and screenshots as its `playwright-report` artifact.' "$SOURCE" "$(tests_of "$t")" "$RUN_URL")" >/dev/null
    fi
    echo "- $label: QA → In Progress"
  elif [[ $status == Done || $state == CLOSED ]]; then
    epic=$(jq -r ".epic // \"$fallback_epic\"" <<<"$info")
    while IFS= read -r line; do bug "$line" "$t" "$epic"; done < <(awk -F'\t' -v t="$t" '$1 == t' <<<"$failures")
  else
    echo "- $label: $status, so work is under way; left as is"
  fi
done
