# Recipes for building, testing and releasing isc. Run `just` to list them.
# Workflows call these recipes rather than running tools themselves, so CI and
# local runs behave the same; anything longer than a line or two is a script in
# scripts/.

set shell := ["bash", "-euo", "pipefail", "-c"]
set positional-arguments

# oc-mirror commit the copy in internal/ocmirror/ is synced from.
ocmirror_pin := `cat internal/ocmirror/PIN`

# List the recipes
default:
    @just --list

# Build the binary into dist/, with the version from git
build:
    go build -trimpath -ldflags "-X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o dist/isc ./cmd/isc

# gofmt check, go vet and go test
test:
    test -z "$(gofmt -l . | tee /dev/stderr)"
    go vet ./...
    go test ./...

# Build, then run isc with the arguments, from the caller's directory
[no-cd]
run *args:
    just --justfile "{{justfile()}}" build
    "{{justfile_directory()}}/dist/isc" "$@"

# Refresh the pinned copy of oc-mirror code in internal/ocmirror/ from REF (default: PIN)
sync-ocmirror ref=ocmirror_pin:
    scripts/sync-ocmirror.sh "$1"

# Fail if internal/ocmirror/ differs from a fresh sync at PIN
check-sync: sync-ocmirror
    git diff --exit-code -- internal/ocmirror tests/unit/testdata
    test -z "$(git status --porcelain -- internal/ocmirror tests/unit/testdata)"

# goreleaser for local snapshots, run with `go run` at a pinned version so nothing
# needs installing (the newest release that builds with the Go version in go.mod).
# CI uses the goreleaser GitHub Action at the same version. cocogitto (`cog`:
# commit checks, versions and release notes) is a Rust binary: install it locally;
# CI installs it with the setup-tools action.
goreleaser := "go run github.com/goreleaser/goreleaser/v2@v2.15.0"

# Install the git hooks from cog.toml (commit-msg: check the message is a Conventional Commit)
install-hooks:
    cog install-hook --all --overwrite

# Print the version the next release gets: BUMP is auto|patch|minor|major
next-version bump="auto":
    @scripts/next-version.sh "$1"

# Print the notes for the commits since the last release
changelog:
    @scripts/changelog.sh

# Create the annotated release tag VERSION at HEAD (no push)
tag-release version:
    git tag -a "$1" -m "$1"

# Print the release notes for TAG
release-notes tag:
    @scripts/release-notes.sh "$1"

# Check TAG is a release tag (vMAJOR.MINOR.PATCH) on main
check-tag tag:
    scripts/check-tag.sh "$1"

# Check the goreleaser config and build every target locally, without publishing
release-snapshot:
    {{goreleaser}} check
    {{goreleaser}} release --snapshot --clean
