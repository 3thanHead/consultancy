#!/usr/bin/env bash
# Posts the Cost check report on a pull request and passes or fails the check
# from its verdict, for the Cost check workflow.
#
# Usage:
#   cost-check.sh post REPORT   post REPORT as the PR's `## Cost check` comment
#                               (replacing an earlier one), then gate on it
#   cost-check.sh gate          gate on the comment already posted, after a
#                               `cost approved` label is added or removed
# Env: GH_TOKEN, REPO (owner/name), PR, SHA (the PR's head commit).
#
# Verdicts: "No cost" and "Free tier" pass. "May cost money" fails until the
# PR has the `cost approved` label, which only the owner adds.
set -euo pipefail
shopt -s inherit_errexit

mode=${1:?usage: cost-check.sh post REPORT | gate}
: "${REPO:?}" "${PR:?}" "${SHA:?}"
label="cost approved"
marker="<!-- cost-check sha=$SHA -->"

# The id of this workflow's comment on the PR, if it has posted one.
comment_id() {
  gh api --paginate "repos/$REPO/issues/$PR/comments" \
    --jq '.[] | select(.user.login == "github-actions[bot]" and (.body | contains("<!-- cost-check sha="))) | .id' |
    tail -n 1
}

# Whether the PR has the approval label.
has_label() {
  local labels
  labels=$(gh api "repos/$REPO/issues/$PR/labels" --jq '.[].name')
  grep -qxF "$label" <<<"$labels"
}

# The amounts in the estimate line of the report or comment on stdin, such as
# "3 10" for "$3–$10 a month". Only the numbers are compared, so rewording
# the same estimate (a dash, "/month") keeps the approval.
estimate() {
  { grep -m1 -E '^\*\*Estimated monthly cost:\*\*' || true; } |
    { grep -oE '[0-9]+(\.[0-9]+)?' || true; } | paste -sd ' '
}

case $mode in
  post)
    report=${2:?usage: cost-check.sh post REPORT}
    if [[ ! -s $report ]]; then
      echo "::error::The cost check wrote no report."
      exit 1
    fi
    body=$(printf '## Cost check\n%s\n\n%s\n\n<sub>Commit %s. The owner approves a cost by adding the `%s` label.</sub>\n' \
      "$marker" "$(cat "$report")" "${SHA:0:7}" "$label")
    id=$(comment_id)
    # An approval covers the cost it was given for: if a later commit changes
    # the estimate, the label comes off and the owner approves again.
    if [[ -n $id ]] && has_label; then
      old=$(gh api "repos/$REPO/issues/comments/$id" --jq .body | estimate)
      new=$(estimate <"$report")
      if grep -q "^\*\*Verdict:\*\* *May cost money" "$report" && [[ $old != "$new" ]]; then
        gh api -X DELETE "repos/$REPO/issues/$PR/labels/cost%20approved" >/dev/null
        echo "::notice::The estimate changed ($old → $new); removed the \`$label\` label."
      fi
    fi
    if [[ -n $id ]]; then
      gh api -X PATCH "repos/$REPO/issues/comments/$id" -f body="$body" >/dev/null
    else
      gh api "repos/$REPO/issues/$PR/comments" -f body="$body" >/dev/null
    fi
    ;;
  gate)
    id=$(comment_id)
    body=""
    [[ -z $id ]] || body=$(gh api "repos/$REPO/issues/comments/$id" --jq .body)
    if [[ $body != *"$marker"* ]]; then
      # The run for this commit is still checking it, and it gates when done.
      echo "::notice::No cost check for ${SHA:0:7} yet; its own run will pass or fail it."
      exit 0
    fi
    ;;
  *)
    echo "usage: cost-check.sh post REPORT | gate" >&2
    exit 2
    ;;
esac

[[ $mode == gate ]] || body=$(gh api "repos/$REPO/issues/comments/$(comment_id)" --jq .body)
verdict=$({ grep -oE '^\*\*Verdict:\*\* *(No cost|Free tier|May cost money)' || true; } <<<"$body" |
  head -n 1 | sed -E 's/^\*\*Verdict:\*\* *//')
case $verdict in
  "No cost" | "Free tier")
    echo "Cost check: $verdict."
    ;;
  "May cost money")
    if has_label; then
      echo "::notice::Cost check: may cost money; approved by the \`$label\` label."
    else
      echo "::error::Cost check: this change may cost money (see the PR comment). The owner approves it by adding the \`$label\` label."
      exit 1
    fi
    ;;
  *)
    echo "::error::The cost check report has no verdict line."
    exit 1
    ;;
esac
