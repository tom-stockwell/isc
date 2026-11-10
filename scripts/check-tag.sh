#!/usr/bin/env bash
# Usage: check-tag.sh TAG
# Fails unless TAG is a release tag, vMAJOR.MINOR.PATCH, pointing at a commit on
# main. isc doesn't publish prereleases.
set -euo pipefail

tag=${1:?usage: check-tag.sh TAG}

re='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
if [[ ! "$tag" =~ $re ]]; then
    echo "error: $tag isn't a release tag (vMAJOR.MINOR.PATCH)" >&2
    exit 1
fi

main=$(git rev-parse -q --verify origin/main || git rev-parse --verify main)
if ! git merge-base --is-ancestor "$tag^{commit}" "$main"; then
    echo "error: $tag doesn't point at a commit on main" >&2
    exit 1
fi
