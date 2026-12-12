#!/usr/bin/env bash
# Writes what the Neon databases have used and cost so far this billing
# period, from Neon's API, as a Markdown section for the Cost check. Dev and
# prod are branches of one Neon project, so they share its plan and limits.
#
# Usage: neon-usage.sh OUTPUT
# Env:
#   NEON_API_KEY         one key that can read the project
#   NEON_DEV_BRANCH_ID   each environment's branch, such as br-small-term-683261
#   NEON_PROD_BRANCH_ID
#   NEON_PROJECT_ID      optional: without it, the script looks for the branches
#                        in every project the key can list
#
# It never fails the check: when a number can't be read, the section says so.
# Reading usage doesn't wake a database. Needs curl and jq.
set -euo pipefail
shopt -s inherit_errexit

out=${1:?usage: neon-usage.sh OUTPUT}
api=https://console.neon.tech/api/v2

# The key goes to curl on stdin, so it isn't in its arguments.
get() {
  curl -fsS --max-time 20 --retry 2 -H @- "$api$1" <<<"Authorization: Bearer $NEON_API_KEY"
}

# The IDs of the projects to look in, one per line.
projects() {
  if [[ -n ${NEON_PROJECT_ID:-} ]]; then
    echo "$NEON_PROJECT_ID"
    return
  fi
  # An organization's key knows its organization; a personal key has to name it.
  local list orgs org
  if list=$(get "/projects?limit=400" 2>/dev/null) && jq -e '.projects | length > 0' <<<"$list" >/dev/null; then
    jq -r '.projects[].id' <<<"$list"
    return
  fi
  orgs=$(get /users/me/organizations | jq -r '.organizations[].id') || return
  for org in $orgs; do
    get "/projects?limit=400&org_id=$org" | jq -r '.projects[].id' || return
  done
}

# Plans and rates from https://neon.com/docs/introduction/plans (2026-12).
# On the Free plan the bill is always $0: a project that reaches a limit is
# suspended, not charged. On a paid plan the cost is worked out from usage, so
# it's close to the invoice but not the invoice. A child branch's storage is
# left out of the cost, because Neon bills only what it changed.
# shellcheck disable=SC2016 # jq variables, not shell
rows='
  def n: . * 100 | round / 100;
  def use(limit): "\(n) of \(limit)" + (if . >= 0.8 * limit then " ⚠️" else "" end);
  .project as $p
  | $branches[0].branches as $b
  | ($p.owner.subscription_type // "UNKNOWN") as $type
  | ($type | startswith("free")) as $free
  | (if $free then "Free" else $type end) as $plan
  | ({launch: 0.106, scale: 0.222}[$type | sub("_v3$"; "")]) as $rate
  | ($p.consumption_period_start | sub("\\.[0-9]+"; "") | fromdate) as $start
  | ([(now - $start) / 2592000, 1] | min) as $month
  | def cost($cu; $gb; $egress):
      if $free then "$0"
      elif $rate then "about $\($cu * $rate + $gb * 0.35 * $month + ([$egress - 500, 0] | max) * 0.09 | n)"
      else "unknown, see the Billing page in Neon" end;
  ($envs[] as $e
    | $b[] | select(.id == $e.branch)
    | (.compute_time_seconds / 3600) as $cu
    | ((.logical_size // 0) / 1e9) as $gb
    | (.data_transfer_bytes / 1e9) as $tx
    | "| Neon DB (\($e.env)) | \(cost($cu; if .parent_id then 0 else $gb end; 0)) | \($cu | n) CU-hours | \($gb | n) GB | \($tx | n) GB |"),
  (($p.compute_time_seconds / 3600) as $cu
    | ([$b[] | select(.parent_id == null) | .logical_size // 0] | add // 0 | . / 1e9) as $gb
    | ($p.data_transfer_bytes / 1e9) as $tx
    | if $free then
        "| **Whole project** (\($plan) plan) | $0 | \($cu | use(100)) CU-hours | \($gb | use(1)) GB | \($tx | use(5)) GB |"
      else
        "| **Whole project** (\($plan) plan) | \(cost($cu; $gb; $tx)) | \($cu | n) CU-hours | \($gb | n) GB | \($tx | n) GB |"
      end),
  "since \($p.consumption_period_start[0:10])"'

table=() notes=() since=""
envs='[]'
for env in dev prod; do
  var=NEON_${env^^}_BRANCH_ID
  if [[ -z ${!var:-} ]]; then
    notes+=("Neon DB ($env) isn't tracked: set the \`$var\` variable (README, \"Cost check\").")
  elif [[ ! ${!var} =~ ^br-[a-z0-9-]+$ ]]; then
    notes+=("Neon DB ($env) isn't tracked: \`$var\` must be a branch ID, which starts with \`br-\`.")
  else
    envs=$(jq -c --arg env "$env" --arg branch "${!var}" '. + [{env: $env, branch: $branch}]' <<<"$envs")
  fi
done

if [[ -z ${NEON_API_KEY:-} ]]; then
  notes=("Neon isn't tracked: set the \`NEON_API_KEY\` secret (README, \"Cost check\").")
elif [[ $envs != '[]' ]]; then
  found='[]'
  if ids=$(projects); then
    for id in $ids; do
      [[ $id =~ ^[a-z0-9-]+$ ]] || continue
      branches=$(get "/projects/$id/branches?limit=1000") || continue
      here=$(jq -c --argjson envs "$envs" '[.branches[].id] as $ids | [$envs[] | select(.branch | IN($ids[]))]' <<<"$branches") || continue
      [[ $here != '[]' ]] || continue
      project=$(get "/projects/$id") || continue
      lines=$(jq -er --argjson envs "$here" --slurpfile branches <(printf '%s' "$branches") "$rows" <<<"$project") || continue
      since=${lines##*$'\n'}
      table+=("${lines%$'\n'*}")
      found=$(jq -c --argjson here "$here" '. + $here' <<<"$found")
    done
  fi
  while read -r env; do
    [[ -n $env ]] || continue
    echo "::warning::Couldn't read usage for Neon DB ($env)."
    notes+=("Neon DB ($env): couldn't read its usage. Check the branch ID and that the key can read its project (a project-scoped key may also need the \`NEON_PROJECT_ID\` variable).")
  done < <(jq -r --argjson found "$found" '(. - $found)[].env' <<<"$envs")
fi

{
  echo "### Neon DB: actual cost and usage"
  echo
  if ((${#table[@]})); then
    echo "| Database | Cost so far | Compute | Storage | Transfer |"
    echo "|---|---|---|---|---|"
    printf '%s\n' "${table[@]}"
    echo
    echo "Read from Neon, $since; it can lag by about an hour. Dev and prod are branches of one project and share its limits. ⚠️ means 80% or more of a Free plan limit, where Neon suspends the project, dev and prod together, instead of charging."
    echo
  fi
  if ((${#notes[@]})); then printf -- '- %s\n' "${notes[@]}"; fi
} >"$out"
