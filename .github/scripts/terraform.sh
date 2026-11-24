#!/usr/bin/env bash
# Plans or applies one Terraform root for the Terraform workflow, then reports
# the result in the job summary and, on pull requests, in one PR comment per
# root that is updated in place.
#
# Usage: terraform.sh ROOT   (projects, environments/dev or environments/prod)
# Env: EVENT, REF (github.event_name, github.ref); on pull requests also
# GH_TOKEN, REPO and PR.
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
mode=plan
if [[ $EVENT != pull_request && $REF == "$apply_ref" ]]; then mode=apply; fi

out=$RUNNER_TEMP/terraform-out.txt
status=0
terraform -chdir="$dir" init -lock-timeout=5m -no-color 2>&1 | tee "$out" || status=$?
if ((status == 0)); then
  if [[ $mode == apply ]]; then
    terraform -chdir="$dir" apply -auto-approve -lock-timeout=5m -no-color 2>&1 | tee "$out" || status=$?
  else
    terraform -chdir="$dir" plan -lock=false -no-color 2>&1 | tee "$out" || status=$?
  fi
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

\`\`\`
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
