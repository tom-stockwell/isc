# Code copied from oc-mirror

The subpackages here hold code copied by hand from [oc-mirror](https://github.com/openshift/oc-mirror) v2, at commit `0ff2c6c6311f60bf0269f9208d185b4a1a0e2084` (also `Commit` in [`ocmirror.go`](ocmirror.go), printed by `isc version`). isc uses oc-mirror's own code for the parts where its behaviour must match oc-mirror's exactly: loading and validating ISCs, parsing image references, filtering catalogs, and extracting a catalog's configs.

oc-mirror is licensed under the Apache License, Version 2.0: see [`LICENSE`](LICENSE). Its source files carry no license headers, so every copied file starts with a header giving its source, and this file is the overall attribution.

## Why copied

oc-mirror keeps all of its packages under `internal/`, and Go only lets code whose import path starts with `github.com/openshift/oc-mirror/v2/` import them. That rule follows the import path, not where the files are, so neither a `replace` directive nor a git submodule gets around it. So isc copies the functions it needs, and only those.

## Rules

- **Only copied code in the subpackages.** isc's own code never goes in here, and copied code never goes anywhere else. The subpackages are named after the oc-mirror packages the code comes from (`internal/pkg/config` → `config/`, ...), so copied code keeps its package qualifiers (`v2alpha1.Operator`, `config.ReadConfig`) and needs as few edits as possible.
- **One file per oc-mirror source file**, with the same name, starting with a header:
  - the source repository, licence, commit and file;
  - what was copied (the whole file, or which functions, types and constants);
  - every change made. The import-path rewrite, `github.com/openshift/oc-mirror/v2/internal/pkg/` → `github.com/tom-stockwell/isc/internal/ocmirror/`, is always made.
- **Keep changes to the minimum,** and list each one in the header. The usual one: an unexported name isc must call is renamed with a capital letter, along with the calls to it in the copied code.
- **Tests:** oc-mirror's tests for the copied code are copied too, where they need only the copied code and the testdata below, with the same kind of header.
- **One commit.** Everything comes from the commit above. When copying more code, copy it from that commit. When moving to a newer oc-mirror, update every copied file and `Commit` together, and re-run the tests.
- No script keeps the copies in step: updating is deliberate, and done by hand.

## What's copied

| Here | From oc-mirror | What | Changes |
|---|---|---|---|
| `config/load.go`, `validate.go`, `defaults.go` (+ their tests) | `internal/pkg/config/` | whole files: `ReadConfig`, `LoadConfig`, `Validate` and the delete variants `ReadConfig` calls | import paths only |
| `api/v2alpha1/register.go`, `type_config.go`, `type_config_include.go`, `type_platform.go` (+ tests of `type_config`, `type_platform`) | `internal/pkg/api/v2alpha1/` | whole files: the ISC types | import paths only |
| `image/image.go` (+ test) | `internal/pkg/image/` | whole file: `ParseRef`, `ImageSpec` | import paths only |
| `consts/const.go` | `internal/pkg/consts/` | whole file: transports, `TestFolder` | none |
| `archive/utils/tar.go` (+ test) | `internal/pkg/archive/utils/` | whole file: `UntarWithFilter` and helpers | none |
| `operator/catalog_handler.go` | `internal/pkg/operator/catalog_handler.go` | `filterPackage`, `filterFromImageSetConfig`, `filterCatalog` | renamed with a capital letter |
| `operator/common.go` | `internal/pkg/operator/common.go` | the constant `operatorsConfigsV1Label` | renamed with a capital letter |
| `manifest/oci-manifest.go` | `internal/pkg/manifest/oci-manifest.go` | `GetOCIImageFromIndex`, `getImageFromIndex`, `ExtractOCILayers` | the two `Manifest` methods made plain functions; one debug log line removed |
| `../../tests/unit/testdata/` | `tests/unit/testdata/` | `config/valid.yaml`, `config/valid-delete.yaml`, `isc.yaml`, `delete-isc.yaml`, read by the copied `config` tests through `consts.TestFolder` | none |

**Not copied:**
- oc-mirror's catalog fetch (`EnsureCatalogInOCIFormat`). It runs oc-mirror's whole mirroring machinery (its `mirror` package and options), so `internal/catalog` does the copy with containers/image and cites it.
- The upstream tests `TestFilterCatalog`, which needs a 25 MB catalog fixture, and `TestExtractOCILayers`, which needs oc-mirror's test images. isc's own tests in `internal/validate` and `internal/catalog` cover that code.

## Copying something new

1. Find the code in oc-mirror at the commit above.
2. Copy it into the matching subpackage and file here. Take whole files where they need nothing else; otherwise just the functions, types or constants needed, plus anything they use that isn't already copied.
3. Write the header: the source, what was copied, every change.
4. Copy its upstream tests if they need nothing more than what's here.
5. Add a row to the table above.
