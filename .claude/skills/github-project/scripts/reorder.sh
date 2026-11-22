#!/usr/bin/env bash
# Move parent issues (each followed by its sub-issues) to the top of the board, in the order given.
#
# Usage: reorder.sh ISSUE_NUMBER [ISSUE_NUMBER ...] [--after ISSUE_NUMBER] [--dry-run]
#
# With --after, the block is placed after that issue instead of at the top.
# --dry-run prints the order without moving anything. Needs gh (with the project scope) and jq.
set -euo pipefail

REPO=3thanHead/auto-consultant
OWNER=3thanHead
PROJECT=9

usage() { sed -n '4p' "$0" | sed 's/^# //' >&2; exit 2; }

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

seq=()
for n in "${order[@]}"; do
  seq+=("$n")
  subs=$(gh api "repos/$REPO/issues/$n/sub_issues" --paginate --jq '.[].number') # exits on a bad number
  [[ -n $subs ]] && mapfile -t sub_list <<<"$subs" && seq+=("${sub_list[@]}")
done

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
