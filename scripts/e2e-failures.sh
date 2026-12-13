#!/usr/bin/env bash
# Lists the Playwright tests that failed in a run, with the tickets they
# verify (their `@ticket-N` tags) and each ticket's board status.
#
# Usage: e2e-failures.sh list RESULTS     one TSV line per failing test and
#                                         ticket: ticket, test title, project,
#                                         file:line, first error line
#        e2e-failures.sh report RESULTS   a Markdown report of the same, with
#                                         each ticket's title and board status
# RESULTS is Playwright's JSON report (playwright-report/results.json).
# A test that passed on retry is flaky, not failed, and isn't listed.
# Env for `report`: GH_TOKEN with read access to the board (the `project`
# scope) and REPO (owner/name); without them, the status shows as unknown.
set -euo pipefail
shopt -s inherit_errexit

mode=${1:?usage: e2e-failures.sh list|report RESULTS}
results=${2:?usage: e2e-failures.sh list|report RESULTS}
[[ -f $results ]] || { echo "e2e-failures: no report at $results" >&2; exit 1; }

list() {
  jq -r '.. | objects | select(has("specs")) | .specs[] as $s
    | $s.tests[] | select(.status == "unexpected") as $t
    | ([$s.tags[] | select(test("^ticket-[0-9]+$")) | ltrimstr("ticket-")] | if length == 0 then ["none"] else . end)[]
    | [., $s.title, $t.projectName, "\($s.file):\($s.line)",
       ([$t.results[].error.message // empty] | first // "" | gsub("\u001b\\[[0-9;]*m"; "") | split("\n")[0])]
    | @tsv' "$results"
}

# "Status<TAB>Title" for a ticket, from the board.
ticket_info() {
  local n=$1
  [[ $n == none ]] && { printf 'no ticket\t(untagged test)\n'; return; }
  gh issue view "$n" --repo "${REPO:?}" --json title,state,projectItems --jq \
    '[(.projectItems[] | select(.title == "Consultancy") | .status.name) // (if .state == "CLOSED" then "Done" else "unknown" end), .title] | @tsv' \
    2>/dev/null || printf 'unknown\t(could not read the ticket)\n'
}

case $mode in
  list) list ;;
  report)
    failures=$(list)
    if [[ -z $failures ]]; then
      echo "No Playwright test failed."
      exit 0
    fi
    echo "| Ticket | Board status | Test | Where | Error |"
    echo "|---|---|---|---|---|"
    while IFS=$'\t' read -r ticket title project where error; do
      IFS=$'\t' read -r status ticket_title < <(ticket_info "$ticket")
      label="#$ticket $ticket_title"
      [[ $ticket == none ]] && label="none"
      printf '| %s | %s | %s (%s) | `%s` | %s |\n' "$label" "$status" "$title" "$project" "$where" "${error//|/\\|}"
    done <<<"$failures"
    ;;
  *) echo "usage: e2e-failures.sh list|report RESULTS" >&2; exit 2 ;;
esac
