#!/usr/bin/env bash
# Move a parent issue to QA by hand when its main part is done, while some of its sub-issues
# stay open (people work, or pieces that can follow later). Each open sub-issue keeps its status.
#
# Usage: parent-qa.sh ISSUE_NUMBER [--dry-run]
#
# The Board status workflow only moves a parent to QA once every open sub-issue is in QA or
# Done; this is the owner's override. It comments on the parent listing the open sub-issues,
# so QA knows they aren't part of this pass. The parent then reaches Done by hand after its QA
# (a release only moves a parent whose open sub-issues are all Done). --dry-run only prints.
# Needs gh (with the project scope) and jq.
set -euo pipefail
shopt -s inherit_errexit

REPO=3thanHead/consultancy
OWNER=3thanHead
PROJECT=9

usage() { sed -n '5p' "$0" | sed 's/^# //' >&2; exit 2; }

n="" dry=0
while (($#)); do
  case $1 in
    --dry-run) dry=1 ;;
    *) [[ $1 =~ ^[0-9]+$ && -z $n ]] || usage; n=$1 ;;
  esac
  shift
done
[[ -n $n ]] || usage

issue=$(gh api "repos/$REPO/issues/$n")
[[ $(jq -r '.pull_request == null' <<<"$issue") == true ]] || { echo "#$n is a pull request" >&2; exit 1; }
[[ $(jq -r .state <<<"$issue") == open ]] || { echo "#$n is closed" >&2; exit 1; }
title=$(jq -r .title <<<"$issue")

subs=$(gh api --paginate "repos/$REPO/issues/$n/sub_issues" --jq '.[] | [.number, .state, .title] | @tsv')
[[ -n $subs ]] || { echo "#$n has no sub-issues; move it like any other ticket" >&2; exit 1; }

# Every board item's status, keyed by issue number: {"321": {"id": 123, "status": "In Progress"}}.
field=$(gh api "users/$OWNER/projectsV2/$PROJECT/fields" --jq '.[] | select(.name == "Status")')
field_id=$(jq -r .id <<<"$field")
qa_option=$(jq -r '.options[] | select((.name.raw? // .name) == "QA") | .id' <<<"$field")
[[ -n $qa_option ]] || { echo "the board has no QA status" >&2; exit 1; }
items=$(gh api --paginate "users/$OWNER/projectsV2/$PROJECT/items?per_page=100&fields=$field_id" \
  --jq '.[] | select(.content.number) | {key: (.content.number | tostring), value: {id, status: ([.fields[]? | select(.name == "Status") | (.value.name.raw? // .value.name? // "")] | first // "")}}' |
  jq -s 'from_entries')
status_of() { jq -r --arg n "$1" '.[$n].status // "" | if . == "" then "No status" else . end' <<<"$items"; }

item=$(jq -r --arg n "$n" '.[$n].id // empty' <<<"$items")
[[ -n $item ]] || { echo "#$n isn't on the board" >&2; exit 1; }
current=$(status_of "$n")
case $current in
  QA | Done) echo "#$n is already $current; nothing to do" >&2; exit 1 ;;
esac

open=() done_count=0
while IFS=$'\t' read -r sub state stitle; do
  if [[ $state == open ]]; then open+=("- #$sub $stitle ($(status_of "$sub"))"); else ((++done_count)); fi
done <<<"$subs"

echo "#$n $title: $current → QA"
echo "Closed sub-issues: $done_count. Open ones keep their status:"
if ((${#open[@]})); then printf '  %s\n' "${open[@]}"; else echo "  none (the workflow would have moved it on the next merge)"; fi

if ((dry)); then echo "Dry run: nothing changed."; exit 0; fi

# Comment first, then move: a re-run after a failed move finds the comment and only moves.
marker="<!-- parent-qa $(date -u +%F) -->"
body="$marker
Moved from $current to QA by hand: the main part of this ticket is done and ready for QA."
if ((${#open[@]})); then
  body+="

These sub-issues are still open. They aren't part of this QA pass, and they keep their status:
$(printf '%s\n' "${open[@]}")

After QA passes, move this ticket to Done by hand; a release won't, while these are open."
fi
if gh api --paginate "repos/$REPO/issues/$n/comments" --jq '.[].body' | grep -F "$marker" >/dev/null; then
  echo "#$n already has today's parent-qa comment; not posting it again."
else
  gh api "repos/$REPO/issues/$n/comments" -f body="$body" >/dev/null
fi

jq -n --argjson f "$field_id" --arg o "$qa_option" '{fields: [{id: $f, value: $o}]}' |
  gh api -X PATCH "users/$OWNER/projectsV2/$PROJECT/items/$item" --input - >/dev/null
echo "Moved #$n to QA, and commented the open sub-issues on it."
