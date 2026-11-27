#!/usr/bin/env bash
# Post and answer review comments on a pull request.
#
# Usage:
#   review.sh post PR FINDINGS.json [--dry-run]   post the findings as one review
#   review.sh list PR                             list top-level review comments and their replies
#   review.sh reply PR COMMENT_ID BODY            reply in a comment's thread
#   review.sh state PR                            print the PR state (OPEN, MERGED, CLOSED)
#
# FINDINGS.json format is in SKILL.md. Needs gh and jq.
set -euo pipefail

REPO=3thanHead/consultancy

usage() { sed -n '4,8p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2; }
num() { [[ ${1:-} =~ ^[0-9]+$ ]] || usage; }

cmd=${1:-}
shift || true

case $cmd in
  post)
    pr=${1:-} file=${2:-} dry=${3:-}
    num "$pr"
    [[ -f $file ]] || usage
    # Anything other than exactly --dry-run (a typo, an extra argument) must not post.
    [[ $# -le 3 && ( -z $dry || $dry == --dry-run ) ]] || usage
    jq -e 'type == "array" and length > 0 and all(.[];
      (.path | type == "string") and (.line | type == "number")
      and (.severity == "important" or .severity == "nit")
      and (.title | type == "string") and (.body | type == "string"))' "$file" >/dev/null \
      || { echo "invalid findings: see the format in SKILL.md" >&2; exit 1; }

    info=$(gh api "repos/$REPO/pulls/$pr" --jq '"\(.base.ref) \(.head.sha)"')
    base=${info%% *} head=${info#* }
    # Release PRs (develop into main) carry code already reviewed in its PR into
    # develop, so they get no review.
    if [[ $base == main ]]; then
      echo "PR #$pr is a release PR into main: its code was reviewed on the way into develop, so it gets no review" >&2
      exit 1
    fi
    # Lines a review comment can anchor to: added or context lines on the new side.
    lines=$(gh api "repos/$REPO/pulls/$pr/files" --paginate --jq '.[] | select(.patch) | {path: .filename, patch}' |
      jq -rs '.[] | .path as $p | (.patch | split("\n")) as $rows
        | reduce $rows[] as $r ({n: 0, out: []};
            if ($r | startswith("@@")) then .n = ($r | capture("\\+(?<s>[0-9]+)").s | tonumber)
            elif ($r | startswith("-") or startswith("\\")) then .
            else .out += ["\($p):\(.n)"] | .n += 1 end)
        | .out[]')
    bad=$(jq -r '.[] | "\(.path):\(.line)"' "$file" | grep -Fxv -f <(echo "$lines") || true)
    if [[ -n $bad ]]; then
      printf 'not on a changed line of the diff (move the finding to a line in the diff):\n%s\n' "$bad" >&2
      exit 1
    fi

    payload=$(jq --arg sha "$head" '{
      commit_id: $sha,
      event: "COMMENT",
      body: "Automated review: \(length) finding(s), \(map(select(.severity == "important")) | length) important. The important ones will be fixed in this PR, and each thread gets a reply.",
      comments: map({path, line, side: "RIGHT",
        body: "**\(if .severity == "important" then "Important" else "Nit" end): \(.title)**\n\n\(.body)"})
    }' "$file")
    if [[ $dry == --dry-run ]]; then
      echo "$payload"
      exit 0
    fi
    gh api -X POST "repos/$REPO/pulls/$pr/reviews" --input - --jq '"posted review \(.id): \(.html_url)"' <<<"$payload"
    ;;

  list)
    pr=${1:-}
    num "$pr"
    gh api "repos/$REPO/pulls/$pr/comments" --paginate --jq '.[]' | jq -rs '
      (map(select(.in_reply_to_id)) | group_by(.in_reply_to_id) | map({(.[0].in_reply_to_id | tostring): length}) | add // {}) as $replies
      | .[] | select(.in_reply_to_id | not)
      | "\(.id)\t\(.path):\(.line // .original_line)\treplies=\($replies[.id | tostring] // 0)\t\(.body | split("\n")[0] | .[0:100])"'
    ;;

  reply)
    pr=${1:-} id=${2:-} body=${3:-}
    num "$pr"
    num "$id"
    [[ -n $body ]] || usage
    gh api -X POST "repos/$REPO/pulls/$pr/comments/$id/replies" -f body="$body" --jq '"replied \(.id)"'
    ;;

  state)
    pr=${1:-}
    num "$pr"
    gh pr view "$pr" --repo "$REPO" --json state --jq .state
    ;;

  *) usage ;;
esac
