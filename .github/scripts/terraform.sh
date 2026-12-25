#!/usr/bin/env bash
# Plans or applies one Terraform root for the Terraform workflow, then reports
# the result in the job summary and, on pull requests, in one PR comment per
# root that is updated in place.
#
# Usage: terraform.sh ROOT   (projects, environments/dev or environments/prod)
# Env: EVENT, REF (github.event_name, github.ref); ALLOW_DESTROY ("true" lets
# an apply delete or replace resources); on pull requests also GH_TOKEN, REPO
# and PR.
#
# Modes:
# - apply: a push or manual run on the root's branch. It saves a plan and
#   applies exactly that plan, so nothing applies that the run didn't print.
#   It refuses a plan that deletes or replaces anything unless ALLOW_DESTROY
#   is "true" (a manual run with allow_destroy ticked).
# - drift: the scheduled run. It plans, and fails if anything differs, so hand
#   changes in GCP are reported before an apply acts on them.
# - plan: everything else, including every pull request.
set -euo pipefail

root=${1:?usage: terraform.sh ROOT}
dir=infra/terraform/$root

# Each root applies from exactly one branch, and every other run plans it.
# main never applies dev: it lags develop and would roll dev back.
case $root in
  projects | environments/prod) apply_ref=refs/heads/main ;;
  environments/dev) apply_ref=refs/heads/develop ;;
  *)
    echo "unknown Terraform root: $root" >&2
    exit 1
    ;;
esac
case $EVENT in
  schedule) mode=drift ;;
  push | workflow_dispatch) [[ $REF == "$apply_ref" ]] && mode=apply || mode=plan ;;
  *) mode=plan ;;
esac

# Run as the root's own account to apply, and as the read-only planner
# otherwise (infra/terraform/projects/service_accounts.tf). GCP lets each
# account be used only from its apply branch, so a mistake here fails to sign
# in rather than applying from the wrong branch.
case $root in
  projects) account=shared ;;
  environments/dev) account=dev ;;
  environments/prod) account=prod ;;
esac
[[ $mode == apply ]] || account=plan
export GOOGLE_IMPERSONATE_SERVICE_ACCOUNT=terraform-$account@consultancy-admin-960073.iam.gserviceaccount.com
echo "Terraform $mode of $root as $GOOGLE_IMPERSONATE_SERVICE_ACCOUNT"

out=$RUNNER_TEMP/terraform-out.txt
plan=$RUNNER_TEMP/tfplan
: >"$out"
note=""
status=0

# The repo is public, so its logs, job summaries and PR comments are too. Hides
# people's email addresses, the billing account and the organization; service
# accounts (\x01 keeps their @) stay readable.
redact() {
  sed -uE \
    -e 's/@([A-Za-z0-9.-]+\.gserviceaccount\.com)/\x01\1/g' \
    -e 's/[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+/<email hidden>/g' \
    -e 's/\x01/@/g' \
    -e 's/[0-9A-Fa-f]{6}-[0-9A-Fa-f]{6}-[0-9A-Fa-f]{6}/<billing account hidden>/g' \
    -e 's#(organizations/|org_id *= *")[0-9]+#\1<org hidden>#g'
}

# Runs terraform, appending its redacted output to $out; sets rc to its exit
# code (pipefail).
tf() {
  rc=0
  terraform -chdir="$dir" "$@" -no-color 2>&1 | redact | tee -a "$out" || rc=$?
}

tf init -lock-timeout=5m
status=$rc
if ((status == 0)); then
  # -detailed-exitcode: 0 no changes, 1 error, 2 changes. Only the apply locks
  # state while planning; other plans must not block an apply.
  lock=(-lock=false)
  [[ $mode == apply ]] && lock=(-lock-timeout=5m)
  tf plan "${lock[@]}" -detailed-exitcode -out="$plan"
  changes=0
  case $rc in
    0) ;;
    2) changes=1 ;;
    *) status=$rc ;;
  esac
fi

destroys=""
if ((status == 0 && changes)); then
  # "forget" (a removed block) is not a delete, so it isn't caught here.
  destroys=$(terraform -chdir="$dir" show -json "$plan" |
    jq -r '.resource_changes[]? | select(.change.actions | index("delete")) | .address' | redact)
  if [[ -n $destroys ]]; then
    note="**This plan deletes or replaces resources:**"$'\n'"$(sed 's/^/- `/; s/$/`/' <<<"$destroys")"$'\n\n'
    if [[ $mode == apply && ${ALLOW_DESTROY:-} != true ]]; then
      note+="Not applied. To apply it, run the Terraform workflow by hand on this branch with **allow_destroy** ticked."
      status=1
    elif [[ $mode == plan ]]; then
      note+="Once merged, the apply will refuse this until it is run by hand with **allow_destroy** ticked."
    fi
  fi
fi

if ((status == 0 && changes)); then
  case $mode in
    apply)
      tf apply -lock-timeout=5m "$plan"
      status=$rc
      ;;
    drift)
      note+="**Drift:** GCP differs from the code on this branch. Find the hand change, then either undo it or bring the code in line."
      status=1
      ;;
  esac
fi

result=succeeded
((status == 0)) || result=failed
marker="<!-- terraform: $root -->"
summary=$(grep -E '^  # |^(Plan:|No changes|Apply complete)|Error:' "$out" || true)
# A PR comment holds at most 65,536 characters; keep the tail, where errors are.
details=$(tail -c 50000 "$out")
report=$(
  cat <<EOF
$marker
### Terraform $mode: \`$root\` ($result)

${note:+$note

}\`\`\`
${summary:-(no summary lines)}
\`\`\`

<details><summary>Full output</summary>

\`\`\`
$details
\`\`\`

</details>
EOF
)
echo "$report" >>"$GITHUB_STEP_SUMMARY"

if [[ $EVENT == pull_request ]]; then
  existing=$(gh api "repos/$REPO/issues/$PR/comments" --paginate \
    --jq ".[] | select(.user.login == \"github-actions[bot]\" and (.body | startswith(\"$marker\"))) | .id" | head -n 1)
  if [[ -n $existing ]]; then
    jq -n --arg body "$report" '{body: $body}' |
      gh api -X PATCH "repos/$REPO/issues/comments/$existing" --input - >/dev/null
  else
    jq -n --arg body "$report" '{body: $body}' |
      gh api -X POST "repos/$REPO/issues/$PR/comments" --input - >/dev/null
  fi
fi

exit "$status"
