package catalog

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	gcrregistry "github.com/google/go-containerregistry/pkg/registry"
	gcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tom-stockwell/isc/internal/ocmirror/operator"
)

// fbc is a minimal file-based catalog with one package at version.
func fbc(pkg, version string) string {
	return `{"schema":"olm.package","name":"` + pkg + `","defaultChannel":"stable"}
{"schema":"olm.channel","package":"` + pkg + `","name":"stable","entries":[{"name":"` + pkg + `.v` + version + `"}]}
{"schema":"olm.bundle","package":"` + pkg + `","name":"` + pkg + `.v` + version + `","image":"example.com/` + pkg + `-bundle:v` + version + `","properties":[{"type":"olm.package","value":{"packageName":"` + pkg + `","version":"` + version + `"}}]}
`
}

// catalogImage builds a catalog image whose configs are under /configs, with the
// configs label unless label is empty.
func catalogImage(t *testing.T, files map[string]string, label string) gcrv1.Image {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for path, content := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: path, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}))
		_, err := tw.Write([]byte(content))
		require.NoError(t, err)
	}
	// An entry outside the configs directory, which extraction must skip.
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "bin/opm", Mode: 0o755, Size: 2, Typeflag: tar.TypeReg}))
	_, err := tw.Write([]byte("hi"))
	require.NoError(t, err)
	require.NoError(t, tw.Close())

	data := buf.Bytes()
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil })
	require.NoError(t, err)
	img, err := mutate.AppendLayers(empty.Image, layer)
	require.NoError(t, err)
	cfg := gcrv1.Config{}
	if label != "" {
		cfg.Labels = map[string]string{operator.OperatorsConfigsV1Label: label}
	}
	img, err = mutate.Config(img, cfg)
	require.NoError(t, err)
	return img
}

// multiArch builds an index of imgs, in order, as amd64 then arm64.
func multiArch(t *testing.T, imgs ...gcrv1.Image) gcrv1.ImageIndex {
	t.Helper()
	archs := []string{"amd64", "arm64"}
	idx := mutate.IndexMediaType(empty.Index, types.OCIImageIndex)
	for i, img := range imgs {
		idx = mutate.AppendManifests(idx, mutate.IndexAddendum{
			Add:        img,
			Descriptor: gcrv1.Descriptor{Platform: &gcrv1.Platform{OS: "linux", Architecture: archs[i]}},
		})
	}
	return idx
}

type testRegistry struct {
	srv  *httptest.Server
	host string
}

func newTestRegistry(t *testing.T) *testRegistry {
	t.Helper()
	// Keep the host's registries.conf and credentials out of the tests.
	empty := filepath.Join(t.TempDir(), "registries.conf")
	require.NoError(t, os.WriteFile(empty, nil, 0o644))
	t.Setenv("CONTAINERS_REGISTRIES_CONF", empty)
	t.Setenv("REGISTRY_AUTH_FILE", filepath.Join(t.TempDir(), "auth.json"))

	srv := httptest.NewServer(gcrregistry.New(gcrregistry.Logger(nilLogger())))
	t.Cleanup(srv.Close)
	return &testRegistry{srv: srv, host: strings.TrimPrefix(srv.URL, "http://")}
}

func (r *testRegistry) push(t *testing.T, repoTag string, img gcrv1.Image) string {
	t.Helper()
	ref, err := name.ParseReference(r.host+"/"+repoTag, name.Insecure)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, img))
	d, err := img.Digest()
	require.NoError(t, err)
	return d.String()
}

func (r *testRegistry) pushIndex(t *testing.T, repoTag string, idx gcrv1.ImageIndex) string {
	t.Helper()
	ref, err := name.ParseReference(r.host+"/"+repoTag, name.Insecure)
	require.NoError(t, err)
	require.NoError(t, remote.WriteIndex(ref, idx))
	d, err := idx.Digest()
	require.NoError(t, err)
	return d.String()
}

func newSource(t *testing.T, cacheDir string) Source {
	t.Helper()
	// The test registry speaks plain HTTP, which Insecure allows.
	return NewRegistry(Options{CacheDir: cacheDir, Insecure: true})
}

func packages(t *testing.T, s Source, ref string) ([]string, Info) {
	t.Helper()
	dc, info, err := s.Load(context.Background(), ref)
	require.NoError(t, err)
	var names []string
	for _, p := range dc.Packages {
		names = append(names, p.Name)
	}
	return names, info
}

// cacheEntries lists what's in the catalog cache, including leftovers.
func cacheEntries(t *testing.T, cacheDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(cacheDir, "catalogs"))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestLoadMultiArchUsesFirstImageAndCaches(t *testing.T) {
	reg := newTestRegistry(t)
	first := catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, "/configs")
	second := catalogImage(t, map[string]string{"configs/bar/catalog.json": fbc("bar", "1.0.0")}, "/configs")
	idxDigest := reg.pushIndex(t, "redhat/catalog:v4.21", multiArch(t, first, second))

	cache := t.TempDir()
	s := newSource(t, cache)
	ref := reg.host + "/redhat/catalog:v4.21"

	names, info := packages(t, s, ref)
	assert.Equal(t, []string{"foo"}, names, "the first image in the index, as oc-mirror reads")
	assert.Equal(t, idxDigest, info.Digest, "keyed by the index digest")
	assert.False(t, info.CacheHit)
	assert.Equal(t, []string{"sha256-" + strings.TrimPrefix(idxDigest, "sha256:")}, cacheEntries(t, cache), "no layout or temp directories left")
	entry, err := os.ReadDir(filepath.Join(cache, "catalogs", "sha256-"+strings.TrimPrefix(idxDigest, "sha256:")))
	require.NoError(t, err)
	var kept []string
	for _, e := range entry {
		kept = append(kept, e.Name())
	}
	assert.ElementsMatch(t, []string{"configs", "complete"}, kept, "only the configs are kept, not the copied image")

	names, info = packages(t, s, ref)
	assert.Equal(t, []string{"foo"}, names)
	assert.True(t, info.CacheHit)
}

func TestLoadPinnedDigestFromCacheWithoutRegistry(t *testing.T) {
	reg := newTestRegistry(t)
	d := reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, "/configs"))
	cache := t.TempDir()
	s := newSource(t, cache)

	_, info := packages(t, s, reg.host+"/redhat/catalog@"+d)
	assert.False(t, info.CacheHit)

	reg.srv.Close() // a pinned reference in the cache needs no registry
	names, info := packages(t, s, reg.host+"/redhat/catalog@"+d)
	assert.Equal(t, []string{"foo"}, names)
	assert.True(t, info.CacheHit)
}

func TestLoadTagAndDigest(t *testing.T) {
	reg := newTestRegistry(t)
	d := reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, "/configs"))
	// The tag moves on; the digest still names the first image.
	reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/bar/catalog.json": fbc("bar", "1.0.0")}, "/configs"))

	names, info := packages(t, newSource(t, t.TempDir()), reg.host+"/redhat/catalog:v4.21@"+d)
	assert.Equal(t, []string{"foo"}, names, "pulled by digest, as oc-mirror does")
	assert.Equal(t, d, info.Digest)
}

func TestLoadMovedTagFetchesAgain(t *testing.T) {
	reg := newTestRegistry(t)
	cache := t.TempDir()
	s := newSource(t, cache)
	ref := reg.host + "/redhat/catalog:v4.21"

	reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, "/configs"))
	names, _ := packages(t, s, ref)
	assert.Equal(t, []string{"foo"}, names)

	reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.1.0"), "configs/bar/catalog.json": fbc("bar", "1.0.0")}, "/configs"))
	names, info := packages(t, s, ref)
	assert.ElementsMatch(t, []string{"foo", "bar"}, names)
	assert.False(t, info.CacheHit, "a moved tag has a new digest")
	assert.Len(t, cacheEntries(t, cache), 2)
}

func TestLoadMissingLabel(t *testing.T) {
	reg := newTestRegistry(t)
	reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, ""))
	cache := t.TempDir()

	_, _, err := newSource(t, cache).Load(context.Background(), reg.host+"/redhat/catalog:v4.21")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrNoConfigsLabel)
	assert.Contains(t, err.Error(), "catalog "+reg.host+"/redhat/catalog:v4.21: ")
	assert.Empty(t, cacheEntries(t, cache), "a failure leaves no cache entry")
}

func TestLoadFailedFetch(t *testing.T) {
	reg := newTestRegistry(t)
	cache := t.TempDir()
	_, _, err := newSource(t, cache).Load(context.Background(), reg.host+"/redhat/missing:v4.21")
	require.Error(t, err)
	assert.Empty(t, cacheEntries(t, cache))
}

func TestLoadOCILayout(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dir := t.TempDir()
	img := catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, "/configs")
	_, err := layout.Write(dir, mutate.AppendManifests(empty.Index, mutate.IndexAddendum{Add: img}))
	require.NoError(t, err)
	cache := t.TempDir()

	names, info := packages(t, newSource(t, cache), "oci://"+dir)
	assert.Equal(t, []string{"foo"}, names)
	assert.Empty(t, info.Digest)
	assert.Empty(t, cacheEntries(t, cache), "oci:// layouts aren't cached")
	left, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, left, "the working directory is removed")
}

func TestClone(t *testing.T) {
	reg := newTestRegistry(t)
	reg.push(t, "redhat/catalog:v4.21", catalogImage(t, map[string]string{"configs/foo/catalog.json": fbc("foo", "1.0.0")}, "/configs"))
	dc, _, err := newSource(t, t.TempDir()).Load(context.Background(), reg.host+"/redhat/catalog:v4.21")
	require.NoError(t, err)
	dc.Bundles[0].CsvJSON = "{}"
	dc.Bundles[0].Objects = []string{"{}"}

	cp, err := Clone(dc)
	require.NoError(t, err)
	assert.Equal(t, dc, cp)

	cp.Packages[0].Name = "changed"
	cp.Bundles[0].Properties[0].Value = []byte(`{}`)
	cp.Bundles[0].Objects[0] = "changed"
	assert.Equal(t, "foo", dc.Packages[0].Name)
	assert.NotEqual(t, `{}`, string(dc.Bundles[0].Properties[0].Value))
	assert.Equal(t, "{}", dc.Bundles[0].Objects[0])
}

func nilLogger() *log.Logger { return log.New(io.Discard, "", 0) }
