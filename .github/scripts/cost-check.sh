#!/usr/bin/env bash
# Puts the Cost check report in the pull request's description and passes or
# fails the check from its verdict, for the Cost check workflow.
#
# Usage:
#   cost-check.sh post REPORT [USAGE]
#                               write REPORT, then the USAGE section if there
#                               is one (neon-usage.sh), to the description's
#                               Cost check section (pr-section.sh), then gate
#   cost-check.sh gate          gate on the section already written, after a
#                               `cost approved` label is added or removed
# Env: GH_TOKEN, REPO (owner/name), PR, SHA (the PR's head commit).
#
# Verdicts: "No cost" and "Free tier" pass. "May cost money" fails until the
# PR has the `cost approved` label, which only the owner adds.
set -euo pipefail
shopt -s inherit_errexit

mode=${1:?usage: cost-check.sh post REPORT | gate}
: "${REPO:?}" "${PR:?}" "${SHA:?}"
section="$(dirname "$0")/pr-section.sh"
label="cost approved"
marker="<!-- cost-check sha=$SHA -->"

# Whether the PR has the approval label.
has_label() {
  local labels
  labels=$(gh api "repos/$REPO/issues/$PR/labels" --jq '.[].name')
  grep -qxF "$label" <<<"$labels"
}

# The amounts in the estimate line of the report on stdin, such as "3 10" for
# "$3–$10 a month". Only the numbers are compared, so rewording the same
# estimate (a dash, "/month") keeps the approval.
estimate() {
  { grep -m1 -E '^\*\*Estimated monthly cost:\*\*' || true; } |
    { grep -oE '[0-9]+(\.[0-9]+)?' || true; } | paste -sd ' '
}

old=$("$section" get cost-check)
case $mode in
  post)
    report=${2:?usage: cost-check.sh post REPORT [USAGE]}
    usage=""
    [[ ! -s ${3:-} ]] || usage=$(<"$3")$'\n\n'
    if [[ ! -s $report ]]; then
      echo "::error::The cost check wrote no report."
      exit 1
    fi
    # The per-project totals are informational: a missing table warns, and
    # only the verdict passes or fails the check.
    if ! grep -qE '^\| \*\*Total\*\* \|' "$report"; then
      echo "::warning::The cost check report has no monthly cost table by project."
    fi
    # An approval covers the cost it was given for: if a later commit changes
    # the estimate, the label comes off and the owner approves again.
    if [[ -n $old ]] && has_label &&
      grep -q '^\*\*Verdict:\*\* *May cost money' "$report"; then
      was=$(estimate <<<"$old")
      now=$(estimate <"$report")
      if [[ $was != "$now" ]]; then
        gh api -X DELETE "repos/$REPO/issues/$PR/labels/cost%20approved" >/dev/null
        echo "::notice::The estimate changed ($was → $now); removed the \`$label\` label."
      fi
    fi
    text=$(mktemp)
    trap 'rm -f "$text"' EXIT
    printf '## Cost check\n%s\n\n%s\n\n%s<sub>Commit %s. The owner approves a cost by adding the `%s` label.</sub>\n' \
      "$marker" "$(cat "$report")" "$usage" "${SHA:0:7}" "$label" >"$text"
    "$section" put cost-check "$text"
    body=$(<"$text")
    ;;
  gate)
    if [[ $old != *"$marker"* ]]; then
      # The run for this commit is still checking it, and it gates when done.
      echo "::notice::No cost check for ${SHA:0:7} yet; its own run will pass or fail it."
      exit 0
    fi
    body=$old
    ;;
  *)
    echo "usage: cost-check.sh post REPORT | gate" >&2
    exit 2
    ;;
esac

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
      echo "::error::Cost check: this change may cost money (see the Cost check section of the PR description). The owner approves it by adding the \`$label\` label."
      exit 1
    fi
    ;;
  *)
    echo "::error::The cost check report has no verdict line."
    exit 1
    ;;
esac
