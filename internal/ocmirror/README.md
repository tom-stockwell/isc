# Pinned copy of oc-mirror code

The Go code under this directory is copied from [oc-mirror](https://github.com/openshift/oc-mirror) v2, at the commit in [`PIN`](PIN). oc-mirror keeps all of its packages under `internal/`, which other Go modules can't import, so isc keeps a copy instead of reimplementing oc-mirror's behaviour.

oc-mirror is licensed under the Apache License, Version 2.0: see [`LICENSE`](LICENSE). Its source files carry no license headers, so this file is the attribution.

## What's copied

| Here | From oc-mirror |
|---|---|
| `config/` | `internal/pkg/config/`: `load.go`, `validate.go`, `defaults.go`, `metadata.go` and the tests `load_test.go`, `validate_test.go`, `defaults_test.go` (not `pin_catalogs.go`, which needs oc-mirror's mirror, manifest and log packages) |
| `api/v2alpha1/` | `internal/pkg/api/v2alpha1/`, every file |
| `image/` | `internal/pkg/image/`, every file |
| `consts/` | `internal/pkg/consts/`, every file |
| `archive/utils/` | `internal/pkg/archive/utils/`, every file (the untar filter used to extract catalog configs) |
| `operator/filter.go` | the functions `filterPackage`, `filterFromImageSetConfig`, `filterCatalog` and `handleRelatedImages` from `internal/pkg/operator/catalog_handler.go`, extracted by name with `tools/extractfuncs` (the rest of that file needs oc-mirror's mirror, manifest and log packages) |
| `operator/common.go` | the constant `operatorsConfigsV1Label` from `internal/pkg/operator/common.go`, extracted by name |
| `manifest/manifest.go` | the function `getImageFromIndex` from `internal/pkg/manifest/oci-manifest.go`, extracted by name (the rest of the package needs oc-mirror's mirror and log packages) |
| `../../tests/unit/testdata/` | the four files `config/load_test.go` reads through `consts.TestFolder` |
| `LICENSE` | `LICENSE` |

## Changes

The only change is the import paths: `github.com/openshift/oc-mirror/v2/internal/pkg/` becomes `github.com/tom-stockwell/isc/internal/ocmirror/`. `pin.go` is generated and records the commit.

Two files here are hand-written and not touched by the sync: `operator/exports.go` and `manifest/exports.go`, which export the unexported functions and constants copied next to them.

## Updating

Don't edit the copied files by hand. Change the commit and re-sync:

```
just sync-ocmirror <commit>     # writes PIN and pin.go too
just test
```

Then align `go.mod` with the versions oc-mirror's `go.mod` pins at that commit. CI runs `just check-sync`, which fails if the copy differs from a fresh sync at `PIN`.
