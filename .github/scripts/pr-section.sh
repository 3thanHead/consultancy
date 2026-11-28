#!/usr/bin/env bash
# Reads or writes one marked section of a pull request's description. The CI
# reports (the Claude review and the Cost check) each keep their own section
# there, between `<!-- NAME:start -->` and `<!-- NAME:end -->`; the rest of the
# description is left as the author wrote it.
#
# Usage:
#   pr-section.sh get NAME        print the section's content (nothing if none)
#   pr-section.sh put NAME FILE   replace the section with FILE, in place, or
#                                 add it at the end if there's none yet
# Env: GH_TOKEN, REPO (owner/name), PR.
set -euo pipefail
shopt -s inherit_errexit

mode=${1:?usage: pr-section.sh get NAME | put NAME FILE}
name=${2:?usage: pr-section.sh get NAME | put NAME FILE}
: "${REPO:?}" "${PR:?}"
start="<!-- $name:start -->"
end="<!-- $name:end -->"

# The PR's description, with Windows line endings (from the web editor) removed.
body() { gh api "repos/$REPO/pulls/$PR" --jq '.body // ""' | tr -d '\r'; }

# The section's content on stdin, between the markers.
section() { awk -v s="$start" -v e="$end" '$0 == e { f = 0 } f { print } $0 == s { f = 1 }'; }

# The description on stdin with the section's content replaced by file $1.
replace() {
  awk -v s="$start" -v e="$end" -v file="$1" '
    function content(  line) { while ((getline line < file) > 0) print line; close(file) }
    $0 == s { print; content(); skip = 1; found = 1; next }
    $0 == e { skip = 0 }
    !skip { print }
    END { if (!found) { print ""; print s; content(); print e } }'
}

case $mode in
  get)
    body | section
    ;;
  put)
    file=${3:?usage: pr-section.sh put NAME FILE}
    clean=$(mktemp)
    trap 'rm -f "$clean"' EXIT
    tr -d '\r' <"$file" >"$clean"
    want=$(<"$clean")
    # The other report, or the author, can edit the description at the same
    # time; re-read after writing and try again if the section was lost.
    for attempt in 1 2 3 4 5; do
      new=$(body | replace "$clean")
      gh api -X PATCH "repos/$REPO/pulls/$PR" -f body="$new" >/dev/null
      sleep $((attempt * 3))
      if [[ $(body | section) == "$want" ]]; then
        exit 0
      fi
      echo "::notice::The description changed while writing the $name section; retrying."
    done
    echo "::error::Couldn't write the $name section to the PR description."
    exit 1
    ;;
  *)
    echo "usage: pr-section.sh get NAME | put NAME FILE" >&2
    exit 2
    ;;
esac
