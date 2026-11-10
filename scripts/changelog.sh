#!/usr/bin/env bash
# Usage: changelog.sh
# Prints the notes for the commits since the last release (all history before the
# first one), as the next release's notes would list them.
set -euo pipefail

latest=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' HEAD 2> /dev/null || true)
if [[ -z "$latest" ]]; then
    range=$(git rev-list --max-parents=0 HEAD | tail -n 1)..HEAD
elif [[ "$(git rev-list --count "$latest..HEAD")" == 0 ]]; then
    echo "nothing since $latest"
    exit 0
else
    range=$latest..HEAD
fi

# cog reports commits from before Conventional Commits on stderr; they're left out.
cog changelog "$range" 2> /dev/null
