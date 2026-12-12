#!/usr/bin/env bash
# Writes what the Neon databases have used and cost so far this billing
# period, from Neon's API, as a Markdown section for the Cost check.
#
# Usage: neon-usage.sh OUTPUT
# Env, per project (a project that isn't set up is reported as not tracked):
#   NEON_DEV_PROJECT_ID, NEON_DEV_API_KEY
#   NEON_PROD_PROJECT_ID, NEON_PROD_API_KEY   project-scoped API keys
#
# It never fails the check: when a number can't be read, the section says so.
# Reading usage doesn't wake a database. Needs curl and jq.
set -euo pipefail
shopt -s inherit_errexit

out=${1:?usage: neon-usage.sh OUTPUT}
api=https://console.neon.tech/api/v2

# get KEY PATH: the key goes to curl on stdin, so it isn't in its arguments.
get() {
  curl -fsS --max-time 20 --retry 2 -H @- "$api$2" <<<"Authorization: Bearer $1"
}

# Plans and rates from https://neon.com/docs/introduction/plans (2026-12).
# On the Free plan the bill is always $0: a project that reaches a limit is
# suspended, not charged. On a paid plan the cost is worked out from usage, so
# it's close to the invoice but not the invoice.
# shellcheck disable=SC2016 # jq variables, not shell
row='
  def n: . * 100 | round / 100;
  def use(limit): (n | tostring) + " of \(limit)" + (if . >= 0.8 * limit then " ⚠️" else "" end);
  .project as $p
  | ($p.owner.subscription_type // "UNKNOWN") as $type
  | ($p.compute_time_seconds / 3600) as $cu
  | ($p.data_transfer_bytes / 1e9) as $transfer
  | ([$branches[0].branches[] | select(.parent_id == null) | .logical_size // 0] | add // 0 | . / 1e9) as $storage
  | ($p.consumption_period_start[0:10]) as $since
  | ({launch: 0.106, scale: 0.222}[$type | sub("_v3$"; "")]) as $rate
  | if $type | startswith("free") then
      "| \($name) | Free | $0 | \($cu | use(100)) CU-hours | \($storage | use(1)) GB | \($transfer | use(5)) GB | \($since) |"
    else
      (if $rate then
        (((now - ($p.consumption_period_start | sub("\\.[0-9]+"; "") | fromdate)) / 2592000) | if . > 1 then 1 else . end) as $month
        | "about $\($cu * $rate + $storage * 0.35 * $month + ([$transfer - 500, 0] | max) * 0.09 | n)"
      else "unknown, see Neon’s Billing page" end) as $cost
      | "| \($name) | \($type) | \($cost) | \($cu | n) CU-hours | \($storage | n) GB | \($transfer | n) GB | \($since) |"
    end'

rows=() notes=()
for env in dev prod; do
  id=NEON_${env^^}_PROJECT_ID key=NEON_${env^^}_API_KEY name="Neon DB ($env)"
  if [[ -z ${!id:-} || -z ${!key:-} ]]; then
    rows+=("| $name | – | not tracked | – | – | – | – |")
    notes+=("$name isn't tracked: set the \`$id\` variable and the \`$key\` secret (README, \"Cost check\").")
    continue
  fi
  if [[ ${!id} =~ ^[a-z0-9-]+$ ]] &&
    project=$(get "${!key}" "/projects/${!id}") &&
    branches=$(get "${!key}" "/projects/${!id}/branches") &&
    line=$(jq -er --arg name "$name" --slurpfile branches <(printf '%s' "$branches") "$row" <<<"$project"); then
    rows+=("$line")
  else
    echo "::warning::Couldn't read usage for $name from Neon."
    rows+=("| $name | – | couldn't read it | – | – | – | – |")
    notes+=("$name: Neon's API didn't answer as expected (see the Cost check's log).")
  fi
done

{
  echo "### Neon DB: actual cost and usage"
  echo
  echo "| Database | Plan | Cost so far | Compute | Storage | Transfer | Since |"
  echo "|---|---|---|---|---|---|---|"
  printf '%s\n' "${rows[@]}"
  echo
  echo "Read from Neon for the current billing period; it can lag by about an hour. ⚠️ means 80% or more of a Free plan limit, where Neon suspends the project instead of charging."
  ((${#notes[@]} == 0)) || printf '\n- %s' "${notes[@]}" && echo
} >"$out"
