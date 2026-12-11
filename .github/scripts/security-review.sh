#!/usr/bin/env bash
# Reports the Security scan's results, for the CI workflow. The scans run with
# continue-on-error, so a finding doesn't fail the check; this script raises
# it instead:
# - Always: a job summary with each scan's result and the end of its log, and
#   a warning annotation per scan that found something.
# - On a PR: earlier Security scan reviews that requested changes are
#   dismissed, then, if a scan found something, one review is posted with
#   event REQUEST_CHANGES naming the scans and the commit. A clean scan leaves
#   no review standing.
# - Exits non-zero only for a scan listed in BLOCKING (default: secrets), so a
#   committed secret still fails the check.
#
# Usage: security-review.sh [--dry-run]   (--dry-run prints the review and the
#                                          dismissals instead of sending them)
# Env: SECRETS, GO, WEB: each scan step's outcome (success, failure, skipped).
#      LOG_DIR: holds secrets.log, go.log and web.log from the scan steps.
#      SHA, RUN_URL. On a PR also GH_TOKEN, REPO (owner/name) and PR.
#      BLOCKING: space-separated scans that still fail the check.
set -euo pipefail
shopt -s inherit_errexit

dry_run=false
[[ ${1:-} == --dry-run ]] && dry_run=true
: "${LOG_DIR:?}" "${SHA:?}" "${RUN_URL:?}"
BLOCKING=${BLOCKING-secrets}
marker="## Security scan"

declare -A outcome=([secrets]=${SECRETS:-skipped} [go]=${GO:-skipped} [web]=${WEB:-skipped})
declare -A label=([secrets]="Secrets (gitleaks)" [go]="Go dependencies (govulncheck)" [web]="Web dependencies (npm audit)")
declare -A fix=(
  [secrets]="Treat it as compromised: follow [Leaked secrets](${GITHUB_SERVER_URL:-https://github.com}/${REPO:-${GITHUB_REPOSITORY:-3thanHead/consultancy}}/blob/develop/README.md#leaked-secrets)."
  [go]="Update the module (\`go get MODULE@FIXED && make go-tidy\`) or the Go version in \`go.work\`."
  [web]="Run \`npm audit fix\` in the app; never \`--force\` without checking the major upgrade."
)
scans=(secrets go web)

# The last lines of a scan's log, without ANSI colours or runner timestamps,
# or the Author and Email lines gitleaks prints: no personal data in the PR.
log_tail() {
  local f="$LOG_DIR/$1.log"
  [[ -f $f ]] || { echo "(no log)"; return; }
  sed -E 's/\x1b\[[0-9;]*m//g; s/^[0-9T:.-]+Z //; /^[[:space:]]*(Author|Email):/d' "$f" | tail -n 40
}

failed=()
for s in "${scans[@]}"; do
  [[ ${outcome[$s]} == failure ]] && failed+=("$s")
done

report=$(mktemp)
{
  echo "$marker"
  echo
  if ((${#failed[@]})); then
    echo "The scan of commit ${SHA:0:7} found issues. They don't fail CI, but they need fixing before merge, or a reply saying why not."
  else
    echo "The scan of commit ${SHA:0:7} found nothing."
  fi
  echo
  for s in "${scans[@]}"; do
    case ${outcome[$s]} in
      success) echo "- ✅ ${label[$s]}" ;;
      failure) echo "- ❌ ${label[$s]}: ${fix[$s]}" ;;
      *) echo "- ⚪ ${label[$s]}: didn't run (${outcome[$s]})" ;;
    esac
  done
  for s in "${failed[@]}"; do
    echo
    echo "<details><summary>${label[$s]} output</summary>"
    echo
    echo '```'
    log_tail "$s"
    echo '```'
    echo
    echo "</details>"
  done
  echo
  echo "[Full log]($RUN_URL)"
} >"$report"

[[ -n ${GITHUB_STEP_SUMMARY:-} ]] && cat "$report" >>"$GITHUB_STEP_SUMMARY"
for s in "${failed[@]}"; do
  echo "::warning title=Security scan::${label[$s]} found issues; see the job summary."
done

# Dismisses earlier change requests and posts the new one. It runs in an ||
# list, where set -e is off, so each call checks its own status.
review_pr() {
  local stale id
  # Earlier Security scan reviews still requesting changes, from this workflow.
  stale=$(gh api --paginate "repos/$REPO/pulls/$PR/reviews" --jq \
    ".[] | select(.user.login == \"github-actions[bot]\" and .state == \"CHANGES_REQUESTED\" and (.body | startswith(\"$marker\"))) | .id") || return 1
  for id in $stale; do
    if $dry_run; then
      echo "would dismiss review $id"
    else
      gh api -X PUT "repos/$REPO/pulls/$PR/reviews/$id/dismissals" \
        -f message="Superseded by the scan of ${SHA:0:7}." -f event=DISMISS >/dev/null || return 1
    fi
  done
  ((${#failed[@]})) || return 0
  if $dry_run; then
    echo "would request changes on PR #$PR:"
    cat "$report"
  else
    jq -n --rawfile body "$report" --arg sha "$SHA" \
      '{commit_id: $sha, event: "REQUEST_CHANGES", body: $body}' |
      gh api -X POST "repos/$REPO/pulls/$PR/reviews" --input - >/dev/null || return 1
  fi
}

if [[ -n ${PR:-} ]]; then
  : "${REPO:?}"
  # A fork or Dependabot PR gets a read-only token: the summary and warnings
  # above still stand, and the scan result decides the check, not the API.
  review_pr || echo "::warning title=Security scan::Couldn't update the PR review (read-only token?); see the job summary."
elif $dry_run; then
  cat "$report"
fi

blocked=()
for s in "${failed[@]}"; do
  [[ " $BLOCKING " == *" $s "* ]] && blocked+=("$s")
done
if ((${#blocked[@]})); then
  for s in "${blocked[@]}"; do echo "::error title=Security scan::${label[$s]} found issues, which fail the check."; done
  exit 1
fi
