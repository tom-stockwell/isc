#!/usr/bin/env bash
# Usage: next-version.sh [BUMP]
# Prints the version the next release gets. BUMP is auto (default: cocogitto works
# it out from the Conventional Commits since the last release), patch, minor or
# major. Fails when there's nothing to release.
set -euo pipefail

bump=${1:-auto}
case "$bump" in
    auto | patch | minor | major) ;;
    *)
        echo "error: bump must be auto, patch, minor or major: $bump" >&2
        exit 2
        ;;
esac

latest=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' HEAD 2> /dev/null || true)
if [[ -z "$latest" ]]; then
    echo v0.0.1 # first release
    exit 0
fi

# cog bump --dry-run still suggests a version when nothing is new since the tag.
if [[ "$(git rev-list --count "$latest..HEAD")" == 0 ]]; then
    echo "error: no commits since $latest: nothing to release" >&2
    exit 1
fi

# On 0.y.z, cocogitto's auto bump never goes to 1.0.0: breaking changes bump the
# minor version.
out=$(cog bump --dry-run "--$bump" 2>&1)
version=$(printf '%s\n' "$out" | tail -n 1)
if [[ ! "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    # Only docs, chore and the like since the last release: cog prints a message
    # instead of a version (and exits 0).
    echo "error: nothing to release since $latest: $out" >&2
    exit 1
fi

if git rev-parse -q --verify "refs/tags/$version" > /dev/null; then
    echo "error: $version already exists" >&2
    exit 1
fi

echo "$version"
