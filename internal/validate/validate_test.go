package validate

import (
	"context"
	"errors"
	"flag"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/operator-framework/operator-registry/alpha/declcfg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tom-stockwell/isc/internal/catalog"
)

var update = flag.Bool("update", false, "rewrite the golden files")

const testdata = "../../testdata"

// fixtureSource serves testdata/catalogs/NAME for any reference whose last path
// component is NAME (example.com/catalogs/NAME:TAG), and records what it loads.
type fixtureSource struct {
	loads []string
}

func (s *fixtureSource) Load(ctx context.Context, ref string) (*declcfg.DeclarativeConfig, catalog.Info, error) {
	s.loads = append(s.loads, ref)
	name := path.Base(ref)
	name, _, _ = strings.Cut(name, ":")
	switch name {
	case "no-label":
		return nil, catalog.Info{Ref: ref}, catalog.ErrNoConfigsLabel
	case "unreachable":
		return nil, catalog.Info{Ref: ref}, errors.New("catalog " + ref + ": connection refused")
	}
	dc, err := declcfg.LoadFS(ctx, os.DirFS(filepath.Join(testdata, "catalogs", name)))
	return dc, catalog.Info{Ref: ref}, err
}

func TestGolden(t *testing.T) {
	cases, err := filepath.Glob(filepath.Join(testdata, "validate", "*.yaml"))
	require.NoError(t, err)
	require.NotEmpty(t, cases)
	for _, file := range cases {
		name := strings.TrimSuffix(filepath.Base(file), ".yaml")
		t.Run(name, func(t *testing.T) {
			src := &fixtureSource{}
			f, err := os.Open(file)
			require.NoError(t, err)
			defer f.Close()
			// Reader names the file by its base name, so the goldens don't depend
			// on where the tests run.
			findings, err := Reader(context.Background(), filepath.Base(file), f, Options{Catalogs: src})
			require.NoError(t, err)

			var lines []string
			for _, f := range findings {
				lines = append(lines, f.String())
			}
			got := strings.Join(lines, "\n")
			if got != "" {
				got += "\n"
			}
			golden := strings.TrimSuffix(file, ".yaml") + ".golden"
			if *update {
				require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
			}
			want, err := os.ReadFile(golden)
			require.NoError(t, err)
			assert.Equal(t, string(want), got)
		})
	}
}

func TestOfflineFetchesNothing(t *testing.T) {
	src := &fixtureSource{}
	findings, err := File(context.Background(), filepath.Join(testdata, "validate", "whole-catalog.yaml"), Options{Offline: true, Catalogs: src})
	require.NoError(t, err)
	assert.Empty(t, src.loads)
	require.Len(t, findings, 1, "static checks still run")
	assert.Equal(t, Warning, findings[0].Level)
	assert.Equal(t, filepath.Join(testdata, "validate", "whole-catalog.yaml"), findings[0].File, "File names findings by the path")
}

func TestEachCatalogLoadedOnce(t *testing.T) {
	src := &fixtureSource{}
	isc := `apiVersion: mirror.openshift.io/v2alpha1
kind: ImageSetConfiguration
mirror:
  operators:
    - catalog: example.com/catalogs/simple:v4.21
      packages:
        - name: foo
    - catalog: example.com/catalogs/simple:v4.21
      targetTag: other
      packages:
        - name: foo
`
	_, err := Reader(context.Background(), "isc.yaml", strings.NewReader(isc), Options{Catalogs: src})
	require.NoError(t, err)
	assert.Equal(t, []string{"example.com/catalogs/simple:v4.21"}, src.loads)
}

func TestFailedFetchIsAnError(t *testing.T) {
	isc := `apiVersion: mirror.openshift.io/v2alpha1
kind: ImageSetConfiguration
mirror:
  operators:
    - catalog: example.com/catalogs/unreachable:v4.21
      packages:
        - name: foo
`
	_, err := Reader(context.Background(), "isc.yaml", strings.NewReader(isc), Options{Catalogs: &fixtureSource{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection refused")
}

func TestUnreadableFileIsAnError(t *testing.T) {
	// A missing file is reported by oc-mirror's ReadConfig, so it's a finding.
	findings, err := File(context.Background(), filepath.Join(t.TempDir(), "missing.yaml"), Options{Offline: true})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "no such file")
}

func TestFindingString(t *testing.T) {
	assert.Equal(t, "warning: isc.yaml: catalog C: package P: channel CH: m",
		Finding{Level: Warning, File: "isc.yaml", Catalog: "C", Package: "P", Channel: "CH", Message: "m"}.String())
	assert.Equal(t, "error: isc.yaml: m", Finding{Level: Error, File: "isc.yaml", Message: "m"}.String())
}
