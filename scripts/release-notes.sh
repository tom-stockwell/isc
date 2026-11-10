#!/usr/bin/env bash
# Usage: release-notes.sh TAG
# Prints TAG's release notes: cocogitto's changelog section for TAG (the commits
# since the previous release), without its heading, since the GitHub release
# already shows the tag as its title.
set -euo pipefail

tag=${1:?usage: release-notes.sh TAG}

# cog reports commits from before Conventional Commits on stderr; they're left out.
notes=$(cog changelog --at "$tag" 2> /dev/null)
if [[ -z "$notes" ]]; then
    echo "error: cocogitto gave no release notes for $tag" >&2
    exit 1
fi

# Drop the "## [TAG](compare link) - date" heading line.
printf '%s\n' "$notes" | sed '1{/^## /d}'
