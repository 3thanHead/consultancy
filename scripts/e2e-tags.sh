#!/usr/bin/env bash
# Fails if any Playwright test lacks a ticket tag. Every test names the ticket
# whose feature it checks, `{ tag: "@ticket-N" }`, so a failure can be traced
# to a ticket: the nightly run and the release gate reopen that ticket or file
# a bug against it. Lists the tests without starting the stack.
set -euo pipefail
shopt -s inherit_errexit
cd "$(dirname "$0")/.."

tests=$(npx playwright test --list --reporter=json)
missing=$(jq -r '.. | objects | select(has("specs")) | .specs[]
  | select([.tags[] | select(test("^ticket-[0-9]+$"))] | length == 0)
  | "\(.file):\(.line)\t\(.title)"' <<<"$tests")
total=$(jq '[.. | objects | select(has("specs")) | .specs[]] | length' <<<"$tests")

if [[ -n $missing ]]; then
  echo "These Playwright tests have no ticket tag; add { tag: \"@ticket-N\" } naming the ticket each one verifies:" >&2
  echo "$missing" >&2
  exit 1
fi
echo "e2e-tags: all $total tests name a ticket"
