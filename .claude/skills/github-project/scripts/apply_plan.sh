#!/usr/bin/env bash
# Create parent issues and sub-issues from a JSON plan and put them on the project board.
#
# Usage: apply_plan.sh PLAN.json [--dry-run]
#
# PLAN.json format is in SKILL.md. Idempotent: issues whose title already exists are
# reused and sub-issues already linked are skipped, so a failed run can be re-run.
# Needs gh (with the project scope) and jq.
set -euo pipefail

REPO=3thanHead/auto-consultant
OWNER=3thanHead
PROJECT=9
NEW_STATUS=Backlog

# QA checklist per kind of work.
QA=$(cat <<'EOF'
{
  "app": [
    "Unit and integration tests cover each acceptance criterion, including failure and edge cases",
    "Works locally with `make dev` with no GCP account or paid service (local or fake implementation behind an interface)",
    "PR lists manual QA steps; a reviewer verifies them before merge",
    "`make ci` passes"
  ],
  "infra": [
    "`make tf-fmt-check tf-validate` pass in CI",
    "`make tf-plan` output is summarized in the PR with the estimated monthly cost ($0 on the free tier, or explicitly approved)",
    "Post-apply verification steps are listed in the PR and checked off after the approved apply"
  ],
  "ci": [
    "Verified on a test PR: the check fails when it should and passes when it should",
    "Workflow runs on GitHub-hosted runners within the free minutes for private repos",
    "Documented in the README or CLAUDE.md"
  ],
  "docs": [
    "Reviewed and approved by the consultancy owner",
    "Linked from the README or `docs/` index"
  ],
  "research": [
    "Findings are written up in `docs/research/` with sources and the date prices were checked",
    "Any number that drives a decision (cost, latency, quality score) shows how it was measured",
    "Any spend needed to run the investigation (API credits, GPU time) is approved by the owner first",
    "The recommendation is reviewed and accepted or rejected by the owner"
  ]
}
EOF
)

usage() { sed -n '4p' "$0" | sed 's/^# //' >&2; exit 2; }

plan="" dry=0
for a in "$@"; do
  case $a in
    --dry-run) dry=1 ;;
    -*) usage ;;
    *) plan=$a ;;
  esac
done
[[ -f $plan ]] || usage

# A numeric parent is an existing issue: it keeps its own title and epic, and a new
# body needs both summary and e2e. A new parent needs title, epic, summary and e2e.
jq -e --argjson qa "$QA" '
  type == "array" and all(.[];
    (.subs | type == "array")
    and (if (.parent | type) == "number"
         then (has("title") | not) and (has("epic") | not) and ((has("summary") | not) or (.summary and .e2e))
         else .title and .epic and .summary and .e2e end)
    and ((.kind // "app") as $k | $qa | has($k))
    and all(.subs[]; .title and .summary and (.ac | type == "array") and ((.kind // "app") as $k | $qa | has($k))))
' "$plan" >/dev/null || { echo "invalid plan: see the format in SKILL.md" >&2; exit 1; }

# Only open issues are reused; a title matching a closed issue gets a new issue.
existing=$(gh issue list --repo "$REPO" --state open --limit 1000 --json number,title \
  --jq 'map({(.title): .number}) | add // {}')
existing_number() { jq -r --arg t "$1" '.[$t] // empty' <<<"$existing"; }

# epic_of NUMBER -> the issue's epic label; fails if it has none.
epic_of() {
  local epic
  epic=$(gh issue view "$1" --repo "$REPO" --json labels \
    --jq '[.labels[].name | select(startswith("epic:"))][0] // empty')
  [[ -n $epic ]] || { echo "#$1 has no epic: label; add one first" >&2; return 1; }
  echo "$epic"
}
for n in $(jq -r '.[] | select((.parent | type) == "number") | .parent' "$plan"); do
  epic_of "$n" >/dev/null
done

dupes=$(jq -r '[.[] | (.title // empty), .subs[].title] | group_by(.) | map(select(length > 1)[0]) | .[]' "$plan")
if [[ -n $dupes ]]; then
  printf 'duplicate titles in plan:\n%s\n' "$dupes" >&2
  exit 1
fi

jq -r --argjson ex "$existing" '
  [.[] | (.title // empty), .subs[].title] as $titles
  | ($titles | map(select($ex[.]))) as $reused
  | "plan: \(length) parents (\(map(select(.title)) | length) new), \(map(.subs | length) | add // 0) sub-issues; \($reused | length) titles already exist and will be reused",
    ($reused[] | "  reuse: #\($ex[.]) \(.)")
' "$plan"
[[ $dry == 1 ]] && exit 0

project_id=$(gh project view "$PROJECT" --owner "$OWNER" --format json --jq .id)
status=$(gh project field-list "$PROJECT" --owner "$OWNER" --format json --jq '.fields[] | select(.name == "Status")')
status_field=$(jq -r .id <<<"$status")
status_option=$(jq -r --arg s "$NEW_STATUS" '.options[] | select(.name == $s) | .id' <<<"$status")

# to_board NUMBER [if-unset]: put the issue on the board and set its status to
# $NEW_STATUS. With if-unset, an issue that already has a status keeps it, so
# reused issues (including ones left behind by a failed run) are fixed up
# without resetting work in progress.
to_board() {
  local number=$1 err found item current
  err=$(mktemp)
  # The board auto-adds new repo issues, so "already exists" is expected.
  if ! gh project item-add "$PROJECT" --owner "$OWNER" --url "https://github.com/$REPO/issues/$number" \
    >/dev/null 2>"$err" && ! grep -q "already exists" "$err"; then
    cat "$err" >&2
    rm -f "$err"
    return 1
  fi
  rm -f "$err"
  found=$(gh api graphql -F n="$number" -f owner="${REPO%/*}" -f name="${REPO#*/}" \
    -f query='query($owner:String!,$name:String!,$n:Int!){repository(owner:$owner,name:$name){issue(number:$n){projectItems(first:20){nodes{id project{id} status:fieldValueByName(name:"Status"){... on ProjectV2ItemFieldSingleSelectValue{optionId}}}}}}}' \
    --jq ".data.repository.issue.projectItems.nodes[] | select(.project.id == \"$project_id\") | \"\(.id) \(.status.optionId // \"-\")\"")
  read -r item current <<<"$found"
  [[ -n $item ]] || { echo "#$number: not found on the board after adding it" >&2; return 1; }
  [[ ${2:-} == if-unset && $current != - ]] && return 0
  gh project item-edit --project-id "$project_id" --id "$item" \
    --field-id "$status_field" --single-select-option-id "$status_option" >/dev/null
}

# create TITLE BODY EPIC -> prints "NUMBER ID"
create() {
  local out
  out=$(gh api "repos/$REPO/issues" -f title="$1" -f body="$2" -f "labels[]=$3" --jq '"\(.number) \(.id)"')
  echo "   created #${out% *}" >&2 # recorded even if the board step below fails
  sleep 1                           # stay under GitHub's content-creation rate limit
  to_board "${out% *}"
  echo "$out"
}

checklist='map("- [ ] " + .) | join("\n")'

for i in $(seq 0 $(($(jq length "$plan") - 1))); do
  p=$(jq ".[$i]" "$plan")
  kind=$(jq -r '.kind // "app"' <<<"$p")
  parent_body=$(jq -r "\"## Summary\n\n\(.summary)\n\n## Acceptance criteria\n\n\" +
    ([.e2e, \"All sub-issues are complete\",
      \"An end-to-end QA pass of this flow is recorded (automated e2e test where there is UI)\"] | $checklist)" <<<"$p")

  if title=$(jq -er '.title' <<<"$p"); then # new parent
    epic=$(jq -r .epic <<<"$p")
    parent_no=$(existing_number "$title")
    if [[ -n $parent_no ]]; then
      to_board "$parent_no" if-unset
    else
      out=$(create "$title" "$parent_body" "$epic")
      parent_no=${out% *}
      echo "NEW parent #$parent_no $title"
    fi
  else # existing parent: fill in its body; keep its epic
    parent_no=$(jq -r .parent <<<"$p")
    epic=$(epic_of "$parent_no")
    if jq -e '.summary' <<<"$p" >/dev/null; then
      gh api -X PATCH "repos/$REPO/issues/$parent_no" -f body="$parent_body" --silent
    fi
  fi
  echo "#$parent_no [$epic]"

  linked=$(gh api "repos/$REPO/issues/$parent_no/sub_issues" --paginate --jq '.[].title')
  for j in $(seq 0 $(($(jq '.subs | length' <<<"$p") - 1))); do
    sub=$(jq ".subs[$j]" <<<"$p")
    title=$(jq -r .title <<<"$sub")
    grep -Fxq -- "$title" <<<"$linked" && continue
    number=$(existing_number "$title")
    if [[ -n $number ]]; then
      sub_id=$(gh api "repos/$REPO/issues/$number" --jq .id)
      to_board "$number" if-unset
    else
      body=$(jq -r --argjson qa "$QA" --arg parent "$parent_no" --arg kind "$kind" "
        \"## Summary\n\n\(.summary)\n\nPart of #\(\$parent).\n\n## Acceptance criteria\n\n\(.ac | $checklist)\" +
        \"\n\n## QA\n\n\(\$qa[.kind // \$kind] | $checklist)\"" <<<"$sub")
      out=$(create "$title" "$body" "$epic")
      read -r number sub_id <<<"$out"
    fi
    gh api -X POST "repos/$REPO/issues/$parent_no/sub_issues" -F sub_issue_id="$sub_id" --silent
    echo "   └ #$number $title"
  done
done
