#!/usr/bin/env bash
# Move parent issues and their sub-issues (nested ones included) to the top of the board, depth first:
# every MVP issue first, then the rest, each group in the order given.
#
# Usage: reorder.sh ISSUE_NUMBER [ISSUE_NUMBER ...] [--after ISSUE_NUMBER] [--dry-run]
#
# With --after, the block is placed after that issue instead of at the top.
# --dry-run prints the order without moving anything. Needs gh (with the project scope) and jq.
set -euo pipefail
shopt -s inherit_errexit # so a failed gh call inside $(walk) stops the script

REPO=3thanHead/consultancy
OWNER=3thanHead
PROJECT=9

usage() { sed -n '5p' "$0" | sed 's/^# //' >&2; exit 2; }

order=() after="" dry=0
while (($#)); do
  case $1 in
    --after) after=${2:-}; [[ $after =~ ^[0-9]+$ ]] || usage; shift ;;
    --dry-run) dry=1 ;;
    *) [[ $1 =~ ^[0-9]+$ ]] || usage; order+=("$1") ;;
  esac
  shift
done
((${#order[@]})) || usage

# Prints "NUMBER IS_MVP" for an issue, then for its sub-issues and theirs, depth first.
walk() {
  local flag subs s
  flag=$(gh issue view "$1" --repo "$REPO" --json labels --jq '[.labels[].name] | index("MVP") != null') # exits on a bad number
  echo "$1 $flag"
  subs=$(gh api "repos/$REPO/issues/$1/sub_issues" --paginate --jq '.[].number')
  for s in $subs; do walk "$s"; done
}

# Every MVP issue first, then the rest, each keeping the order given. The board's
# columns mix parents and sub-issues, so a non-MVP sub-issue of an MVP parent must
# not sit above MVP work in its column.
first=() last=()
for n in "${order[@]}"; do
  tree=$(walk "$n") # not < <(walk): that would hide a failure and drop the issues
  while read -r s flag; do
    if [[ $flag == true ]]; then first+=("$s"); else last+=("$s"); fi
  done <<<"$tree"
done
seq=(${first[@]+"${first[@]}"} ${last[@]+"${last[@]}"})

if [[ $dry == 1 ]]; then
  echo "order${after:+ (after #$after)}: ${seq[*]/#/#}"
  exit 0
fi

project_id=$(gh project view "$PROJECT" --owner "$OWNER" --format json --jq .id)
items=$(gh project item-list "$PROJECT" --owner "$OWNER" --limit 1000 --format json \
  --jq "[.items[] | select(.content.repository == \"$REPO\" and .content.number) | {(.content.number | tostring): .id}] | add // {}")
item_id() { jq -r --arg n "$1" '.[$n] // empty' <<<"$items"; }

prev=""
if [[ -n $after ]]; then
  prev=$(item_id "$after")
  [[ -n $prev ]] || { echo "#$after is not on the board" >&2; exit 1; }
fi

placed=0
for n in "${seq[@]}"; do
  id=$(item_id "$n")
  if [[ -z $id ]]; then
    echo "skip #$n: not on the board"
    continue
  fi
  if [[ -n $prev ]]; then
    gh api graphql -f p="$project_id" -f i="$id" -f a="$prev" --silent \
      -f query='mutation($p:ID!,$i:ID!,$a:ID!){updateProjectV2ItemPosition(input:{projectId:$p,itemId:$i,afterId:$a}){clientMutationId}}'
  else
    gh api graphql -f p="$project_id" -f i="$id" --silent \
      -f query='mutation($p:ID!,$i:ID!){updateProjectV2ItemPosition(input:{projectId:$p,itemId:$i}){clientMutationId}}'
  fi
  prev=$id
  placed=$((placed + 1))
done
echo "placed $placed items"
