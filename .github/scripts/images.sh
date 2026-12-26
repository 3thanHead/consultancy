#!/usr/bin/env bash
# Builds every container image for the Images workflow, and pushes them.
#
# Usage: images.sh build | push
# Env (push): REGISTRY (the environment's Artifact Registry repo) and TAG (the
# commit SHA). Docker must already be signed in to the registry.
#
# The images are docker-compose.yml's services that have a `build:`, so the
# cloud runs what `make up` runs, and a new service needs no change here.
# homelab-workers isn't one: it runs on a home lab worker, not in the cloud.
#
# Builds are reproducible: file times are fixed, and there is no provenance
# record (it holds the build's time). An app that didn't change gets the same
# digest, so pushing it only adds a tag and uses no more of the registry's
# 0.5 GB free storage.
set -euo pipefail

mode=${1:?usage: images.sh build | push}

bake() {
  docker buildx bake -f docker-compose.yml --provenance=false \
    --set '*.args.SOURCE_DATE_EPOCH=0' "$@"
}

case $mode in
  build)
    bake --set '*.output=type=cacheonly'
    ;;
  push)
    : "${REGISTRY:?set REGISTRY to the Artifact Registry repo}" "${TAG:?set TAG to the commit SHA}"
    names=$(bake --print | jq -r '.target | keys[]')
    tags=()
    for name in $names; do
      tags+=(--set "$name.tags=$REGISTRY/$name:$TAG")
    done
    bake "${tags[@]}" --set '*.output=type=registry,rewrite-timestamp=true'

    # What was pushed. Layers the images share are stored once.
    layers=""
    rows=""
    for name in $names; do
      manifest=$(docker buildx imagetools inspect --raw "$REGISTRY/$name:$TAG")
      layers+=$(jq -r '.layers[] | "\(.digest) \(.size)"' <<<"$manifest")$'\n'
      rows+=$(jq -r --arg n "$name" '"| \($n) | \([.layers[].size] | add / 1048576 * 10 | round / 10) MB |"' <<<"$manifest")$'\n'
    done
    total=$(sort -u <<<"$layers" | awk '{ s += $2 } END { printf "%.1f", s / 1048576 }')
    {
      echo "### Images pushed as \`$TAG\`"
      echo
      echo "| Image | Compressed size |"
      echo "|---|---|"
      printf '%s' "$rows"
      echo "| **All, shared layers counted once** | **$total MB** |"
    } | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
    ;;
  *)
    echo "unknown mode: $mode" >&2
    exit 1
    ;;
esac
