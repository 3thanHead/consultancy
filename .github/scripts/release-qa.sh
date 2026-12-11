#!/usr/bin/env bash
# The Release QA gate's outcome on a PR into main, for release-qa.yml.
#
# Usage: release-qa.sh fail|pass [--dry-run]
#   fail: turn the PR into a draft (a draft can't be merged), comment with the
#         failing tests by ticket, and exit 1 so the check fails.
#   pass: if an earlier run held the release, comment that it passed and can
#         be marked ready. Never marks it ready or merges.
# Env: GH_TOKEN (pull-requests: write), REPO (owner/name), PR, SHA, RUN_URL;
# for fail, TRIAGE: "updated" if the triage step moved the board, else why not.
# Reads playwright-report/results.json for the failing tests.
set -euo pipefail
shopt -s inherit_errexit

mode=${1:?usage: release-qa.sh fail|pass [--dry-run]}
dry_run=false
[[ ${2:-} == --dry-run ]] && dry_run=true
: "${REPO:?}" "${PR:?}" "${SHA:?}" "${RUN_URL:?}"
marker="<!-- release-qa -->"
here=$(cd "$(dirname "$0")/../.." && pwd)
results=playwright-report/results.json

comment() {
  if $dry_run; then
    printf 'would comment on #%s:\n%s\n' "$PR" "$1"
  else
    gh pr comment "$PR" --repo "$REPO" --body "$1" >/dev/null
  fi
}

case $mode in
  fail)
    if [[ -f $results ]]; then
      failures=$("$here/scripts/e2e-failures.sh" report "$results")
    else
      failures="The suite didn't produce a report (the local stack may not have started); see the run log."
    fi
    if $dry_run; then
      echo "would turn #$PR into a draft"
    elif [[ $(gh api "repos/$REPO/pulls/$PR" --jq .draft) == true ]]; then
      echo "#$PR is already a draft."
    else
      # The comment and the failed check still hold the release if this fails.
      node=$(gh api "repos/$REPO/pulls/$PR" --jq .node_id)
      gh api graphql -f id="$node" -f query='
        mutation($id: ID!) { convertPullRequestToDraft(input: { pullRequestId: $id }) { pullRequest { isDraft } } }' >/dev/null ||
        echo "::warning::Couldn't turn #$PR into a draft; the failed check and the comment still hold it."
    fi
    # TRIAGE says whether the triage step updated the board ("updated").
    if [[ ${TRIAGE:-} == updated ]]; then
      board_note="Failing tests in QA tickets moved back to In Progress, and regressions got a \`BUG:\` ticket (see the run's summary)."
    else
      board_note="The board wasn't updated (${TRIAGE:-triage skipped}); move the failing tickets by hand."
    fi
    comment "$(printf '%s\n## Release QA failed\n\nThe sanity suite failed on %s, so this release is back in draft and can'"'"'t be merged. %s\n\n%s\n\n[Run](%s), with the report, traces and screenshots as its `playwright-report` artifact. Push a fix to `develop`; the next run checks it again.' "$marker" "${SHA:0:7}" "$board_note" "$failures" "$RUN_URL")"
    echo "::error::Release QA failed on ${SHA:0:7}; the release PR is back in draft."
    exit 1
    ;;
  pass)
    # Only worth saying if the latest Release QA comment held this release.
    last=$(gh api --paginate "repos/$REPO/issues/$PR/comments" --jq ".[] | select(.body | startswith(\"$marker\")) | .body" |
      grep -E "^## Release QA (failed|passed)$" | tail -n 1 || true)
    if [[ $last == "## Release QA failed" ]]; then
      comment "$(printf '%s\n## Release QA passed\n\nThe sanity suite passed on %s. Mark this release ready for review when you want to merge it. [Run](%s)' "$marker" "${SHA:0:7}" "$RUN_URL")"
    fi
    echo "Release QA passed on ${SHA:0:7}."
    ;;
  *) echo "usage: release-qa.sh fail|pass [--dry-run]" >&2; exit 2 ;;
esac
