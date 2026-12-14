# isc

`isc` builds, checks and edits [oc-mirror](https://github.com/openshift/oc-mirror) v2 ImageSetConfigurations (ISCs). It loads ISCs with oc-mirror's own code, so it accepts exactly what oc-mirror accepts.

Status: early development. `isc validate` and `isc version` exist so far; the planned commands are described in [docs/plans/](docs/plans/).

## Install

With Go:

```
go install github.com/tom-stockwell/isc/cmd/isc@latest
```

Or download a release tarball for linux/amd64 or linux/arm64 from the [releases page](https://github.com/tom-stockwell/isc/releases), check it against `checksums.txt`, and extract the `isc` binary.

## Usage

```
isc validate [--offline] [--strict] [--cache-dir DIR] [--authfile FILE] [--tls-verify=false] [--fetch-timeout SECONDS] [-v] FILE...
isc version
```

`isc validate` checks that each ImageSetConfiguration is valid and that oc-mirror will run with it, before running oc-mirror. It runs oc-mirror's own loading and validation, then, unless `--offline`, oc-mirror's operator filter on each catalog, fetched the way oc-mirror fetches it and cached by digest (`--cache-dir`, default `${XDG_CACHE_HOME:-~/.cache}/isc`).

- Findings go to stderr, one per line, e.g. `warning: isc.yaml: catalog registry.redhat.io/redhat/redhat-operator-index:v4.21: package foo: not in the catalog`.
- `validation successful` (with the warning count, if any) goes to stdout only when there are no errors; `--strict` makes warnings fail too.
- Exit codes: 0 valid, 1 invalid or couldn't check (e.g. a catalog fetch failed), 2 usage error.
- `-` reads an ISC from stdin; `--offline` is a quick lint with no network, e.g. for a pre-commit hook.

Planned pipeline:

1. `isc create --from-cluster > cluster-a.yaml` for each cluster;
2. `isc merge cluster-*.yaml > merged.yaml`;
3. your own changes, with other tools or by hand;
4. `isc operators optimise merged.yaml > isc.yaml`;
5. `isc validate isc.yaml` (and `isc preview isc.yaml` to see what will be mirrored);
6. `oc-mirror --v2 -c isc.yaml ...`.

## Development

Needs Go (the version in `go.mod`), [just](https://just.systems) and [cocogitto](https://docs.cocogitto.io) (`cog`, a single binary from its [releases](https://github.com/cocogitto/cocogitto/releases)). goreleaser runs through `go run`, so it needs no install.

```
just install-hooks     # once per clone: a commit-msg hook that checks Conventional Commits
just test              # gofmt check, go vet, go test
just build             # dist/isc
just run version       # build and run with arguments
just sync-ocmirror     # refresh the pinned oc-mirror copy (internal/ocmirror/)
just release-snapshot  # build every release target locally, without publishing
```

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/); they drive the version and the release notes. The hook from `just install-hooks` checks each message as you commit (`cog verify`), and the [cocogitto bot](https://github.com/apps/cocogitto-bot) checks pull requests.

## Releases

Releases come only from version tags, `vMAJOR.MINOR.PATCH` (no prereleases):

1. Run the **Cut release** action on `main` (choose the bump, or leave `auto`). cocogitto works out the version from the commits since the last release (the first is `v0.0.1`; before 1.0.0, breaking changes bump the minor version), and the action tags the head of `main` and runs the release for that tag.
2. The **Release** action (also run by pushing a `v*` tag yourself) tests, then goreleaser builds the linux/amd64 and linux/arm64 tarballs and publishes a GitHub release for exactly that tag, with cocogitto's notes as its description.

The release notes on GitHub are the changelog; there's no `CHANGELOG.md`.

To preview locally: `just next-version` and `just changelog`.

## License

ISC; see [LICENSE](LICENSE). `internal/ocmirror/` contains code copied from oc-mirror under the Apache License 2.0; see [internal/ocmirror/README.md](internal/ocmirror/README.md).
