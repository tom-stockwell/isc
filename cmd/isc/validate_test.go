package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	gcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tom-stockwell/isc/internal/ocmirror/operator"
)

const fixtures = "../../testdata/validate/"

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(fixtures + name)
	require.NoError(t, err)
	return string(data)
}

func TestValidateValid(t *testing.T) {
	code, stdout, stderr := run("validate", "--offline", fixtures+"valid.yaml")
	assert.Equal(t, exitOK, code)
	assert.Equal(t, "validation successful\n", stdout)
	assert.Empty(t, stderr)
}

func TestValidateWarnings(t *testing.T) {
	code, stdout, stderr := run("validate", "--offline", fixtures+"whole-catalog.yaml")
	assert.Equal(t, exitOK, code)
	assert.Equal(t, "validation successful (1 warning)\n", stdout)
	assert.Contains(t, stderr, "warning: "+fixtures+"whole-catalog.yaml: catalog example.com/catalogs/simple:v4.21: no packages listed")

	code, stdout, stderr = run("validate", "--offline", "--strict", fixtures+"whole-catalog.yaml")
	assert.Equal(t, exitFailure, code, "--strict fails on warnings")
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "warning: ")
	assert.Contains(t, stderr, "error: validation failed: 0 errors, 1 warning\n")
}

func TestValidateInvalid(t *testing.T) {
	code, stdout, stderr := run("validate", "--offline", fixtures+"valid.yaml", fixtures+"load-errors.yaml")
	assert.Equal(t, exitFailure, code)
	assert.Empty(t, stdout, "nothing on stdout unless valid")
	assert.Contains(t, stderr, "error: "+fixtures+"load-errors.yaml: invalid configuration: release channel")
	assert.Contains(t, stderr, "error: validation failed: 2 errors, 0 warnings\n")
	assert.NotContains(t, stderr, "valid.yaml:", "the valid file has no findings")
}

func TestValidateStdin(t *testing.T) {
	code, stdout, _ := runStdin(readFixture(t, "valid.yaml"), "validate", "--offline", "-")
	assert.Equal(t, exitOK, code)
	assert.Equal(t, "validation successful\n", stdout)

	code, stdout, stderr := runStdin(readFixture(t, "metadata.yaml"), "validate", "--offline", "-")
	assert.Equal(t, exitFailure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "error: <stdin>: decode ImageSetConfiguration: json: unknown field \"metadata\"")
}

func TestValidateUsage(t *testing.T) {
	for _, args := range [][]string{
		{"validate"},
		{"validate", "-", "-"},
		{"validate", "--fetch-timeout", "-1", fixtures + "valid.yaml"},
	} {
		code, stdout, stderr := run(args...)
		assert.Equal(t, exitUsage, code, args)
		assert.Empty(t, stdout, args)
		assert.Contains(t, stderr, "Run 'isc --help' for usage.", args)
	}
}

// writeISC writes an ISC with one operator entry for catalog, listing pkg.
func writeISC(t *testing.T, catalogRef, pkg string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "isc.yaml")
	content := "apiVersion: mirror.openshift.io/v2alpha1\nkind: ImageSetConfiguration\nmirror:\n  operators:\n    - catalog: " +
		catalogRef + "\n      packages:\n        - name: " + pkg + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

// catalogLayout writes an OCI layout holding a catalog image with the simple
// fixture catalog under /configs.
func catalogLayout(t *testing.T) string {
	t.Helper()
	fbc, err := os.ReadFile("../../testdata/catalogs/simple/catalog.json")
	require.NoError(t, err)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "configs/foo/catalog.json", Mode: 0o644, Size: int64(len(fbc)), Typeflag: tar.TypeReg}))
	_, err = tw.Write(fbc)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	data := buf.Bytes()
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil })
	require.NoError(t, err)
	img, err := mutate.AppendLayers(empty.Image, layer)
	require.NoError(t, err)
	img, err = mutate.Config(img, gcrv1.Config{Labels: map[string]string{operator.OperatorsConfigsV1Label: "/configs"}})
	require.NoError(t, err)
	dir := t.TempDir()
	_, err = layout.Write(dir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: img}))
	require.NoError(t, err)
	return dir
}

func TestValidateCatalogChecks(t *testing.T) {
	ref := "oci://" + catalogLayout(t)

	code, stdout, stderr := run("validate", "-v", "--cache-dir", t.TempDir(), writeISC(t, ref, "foo"))
	assert.Equal(t, exitOK, code, stderr)
	assert.Equal(t, "validation successful\n", stdout)
	assert.Contains(t, stderr, "catalog "+ref+": read from the layout\n", "-v reports each catalog")

	isc := writeISC(t, ref, "nope")
	code, stdout, stderr = run("validate", "--cache-dir", t.TempDir(), isc)
	assert.Equal(t, exitOK, code)
	assert.Equal(t, "validation successful (1 warning)\n", stdout)
	assert.Equal(t, "warning: "+isc+": catalog "+ref+": package nope: not in the catalog\n", stderr)
}

func TestValidateFailedFetch(t *testing.T) {
	isc := writeISC(t, "oci://"+filepath.Join(t.TempDir(), "missing"), "foo")

	code, stdout, _ := run("validate", "--offline", isc)
	assert.Equal(t, exitOK, code, "--offline fetches nothing")
	assert.Equal(t, "validation successful\n", stdout)

	code, stdout, stderr := run("validate", "--cache-dir", t.TempDir(), isc)
	assert.Equal(t, exitFailure, code, "couldn't check")
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "error: catalog oci://")
}
