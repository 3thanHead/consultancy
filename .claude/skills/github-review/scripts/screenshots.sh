#!/usr/bin/env bash
# Upload screenshots for a pull request and print the Markdown to paste in its
# description.
#
# Usage:
#   screenshots.sh PR FILE... [--dry-run]
#
# Commits the images to the pr-screenshots branch under pr-<PR>/, with git
# plumbing, so no worktree, branch or index changes. A file with the same name
# replaces the earlier one. The links are pinned to the new commit, so an
# updated image never shows a cached old one. --dry-run builds the commit
# locally and prints the links without pushing. The repo is public: upload only
# screenshots of local fake data (github-review skill, step 0b).
set -euo pipefail

REPO=3thanHead/consultancy
BRANCH=pr-screenshots
MAX_BYTES=$((5 * 1024 * 1024))

usage() { sed -n '5,6p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2; }

dry=
files=()
for arg in "$@"; do
  if [[ $arg == --dry-run ]]; then dry=1; else files+=("$arg"); fi
done
pr=${files[0]:-}
[[ $pr =~ ^[0-9]+$ ]] || usage
files=("${files[@]:1}")
[[ ${#files[@]} -gt 0 ]] || usage

declare -A seen
for f in "${files[@]}"; do
  name=$(basename "$f")
  [[ -f $f ]] || { echo "no such file: $f" >&2; exit 1; }
  [[ $name =~ ^[A-Za-z0-9._-]+\.(png|jpg|jpeg|gif|webp)$ ]] \
    || { echo "$name: use an image named with letters, digits, dots, dashes or underscores" >&2; exit 1; }
  [[ -z ${seen[$name]:-} ]] || { echo "two files are named $name" >&2; exit 1; }
  seen[$name]=1
  [[ $(wc -c <"$f") -le $MAX_BYTES ]] || { echo "$name is over 5 MiB: crop it or lower the resolution" >&2; exit 1; }
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_INDEX_FILE=$tmp/index

# Another session may push the branch between our fetch and push, so build on
# the latest tip and retry a rejected push.
for attempt in 1 2 3; do
  parent=
  if git ls-remote --exit-code --heads origin "$BRANCH" >/dev/null; then
    git fetch -q origin "refs/heads/$BRANCH"
    parent=$(git rev-parse FETCH_HEAD)
    git read-tree "$parent"
  else
    rm -f "$GIT_INDEX_FILE"
  fi

  for f in "${files[@]}"; do
    blob=$(git hash-object -w "$f")
    git update-index --add --cacheinfo "100644,$blob,pr-$pr/$(basename "$f")"
  done
  tree=$(git write-tree)

  if [[ -n $parent && $tree == $(git rev-parse "$parent^{tree}") ]]; then
    commit=$parent # the same images are already there
  else
    msg=$(printf 'Screenshots for PR #%s\n\nCo-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>\n' "$pr")
    commit=$(git commit-tree "$tree" ${parent:+-p "$parent"} -m "$msg")
  fi

  if [[ -n $dry || $commit == "$parent" ]]; then break; fi
  if git push -q origin "$commit:refs/heads/$BRANCH"; then break; fi
  [[ $attempt -lt 3 ]] || { echo "push to $BRANCH failed three times" >&2; exit 1; }
  echo "push rejected, retrying on the new tip" >&2
done

[[ -z $dry ]] || echo "dry run: nothing pushed; these links work only after a real run" >&2
for f in "${files[@]}"; do
  name=$(basename "$f")
  alt=${name%.*}
  echo "![${alt//[-_]/ }](https://raw.githubusercontent.com/$REPO/$commit/pr-$pr/$name)"
done
