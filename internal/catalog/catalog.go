// Package catalog fetches operator catalogs the way oc-mirror does, and caches
// their file-based configs by digest.
//
// oc-mirror's own catalog extraction (EnsureCatalogInOCIFormat and
// ExtractOCIConfigLayers in internal/pkg/operator/catalog_handler.go, at the
// commit in internal/ocmirror/PIN) depends on its mirror and archive packages, so
// it isn't copied whole: this package repeats its steps with the libraries they're
// built on, calling the parts of oc-mirror that the pinned copy has (image
// references, the image selection, the untar filter, the configs label).
package catalog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"
	"github.com/operator-framework/operator-registry/alpha/declcfg"
	"go.podman.io/image/v5/copy"
	"go.podman.io/image/v5/docker"
	"go.podman.io/image/v5/manifest"
	ocilayout "go.podman.io/image/v5/oci/layout"
	"go.podman.io/image/v5/signature"
	"go.podman.io/image/v5/types"

	"github.com/tom-stockwell/isc/internal/ocmirror/consts"
	"github.com/tom-stockwell/isc/internal/ocmirror/image"
	"github.com/tom-stockwell/isc/internal/ocmirror/operator"
)

// Source loads the file-based configs of the catalog image ref.
type Source interface {
	Load(ctx context.Context, ref string) (*declcfg.DeclarativeConfig, Info, error)
}

// Info describes where a loaded catalog came from.
type Info struct {
	Ref      string
	Digest   string // the source manifest (or index) digest; empty for oci:// layouts
	CacheHit bool
}

// Options configure registry access, as the catalog flags do.
type Options struct {
	CacheDir  string        // the cache root; catalogs go in CacheDir/catalogs
	AuthFile  string        // registry credentials; empty uses the containers/image defaults
	TLSVerify bool          // false skips TLS verification (and allows plain HTTP)
	Timeout   time.Duration // per catalog: resolve, copy and extract; 0 means none
}

// NewRegistry returns a Source that fetches catalogs from their registries (or
// oci:// layouts), with a cache keyed by the source digest.
func NewRegistry(opts Options) Source {
	return &registry{opts: opts}
}

type registry struct {
	opts Options
}

func (r *registry) Load(ctx context.Context, ref string) (*declcfg.DeclarativeConfig, Info, error) {
	info := Info{Ref: ref}
	if r.opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.opts.Timeout)
		defer cancel()
	}

	spec, err := image.ParseRef(ref)
	if err != nil {
		return nil, info, fmt.Errorf("catalog %s: %w", ref, err)
	}
	if spec.Transport == consts.OciProtocol {
		dc, err := r.loadLayout(ctx, spec.PathComponent)
		if err != nil {
			return nil, info, fmt.Errorf("catalog %s: %w", ref, err)
		}
		return dc, info, nil
	}
	if spec.Transport != consts.DockerProtocol {
		return nil, info, fmt.Errorf("catalog %s: unsupported transport %q", ref, spec.Transport)
	}

	dc, info, err := r.loadRegistry(ctx, spec, info)
	if err != nil {
		return nil, info, fmt.Errorf("catalog %s: %w", ref, err)
	}
	return dc, info, nil
}

func (r *registry) systemContext() *types.SystemContext {
	sys := &types.SystemContext{AuthFilePath: r.opts.AuthFile}
	if !r.opts.TLSVerify {
		sys.DockerInsecureSkipTLSVerify = types.OptionalBoolTrue
	}
	return sys
}

// loadRegistry loads a catalog from a registry, using the cache when its digest
// has been extracted before.
func (r *registry) loadRegistry(ctx context.Context, spec image.ImageSpec, info Info) (*declcfg.DeclarativeConfig, Info, error) {
	srcRef, err := docker.ParseReference("//" + spec.Reference)
	if err != nil {
		return nil, info, err
	}
	sys := r.systemContext()

	// The digest oc-mirror pins a catalog to: the top-level manifest's, which for
	// a multi-arch catalog is the index's. A reference pinned by digest needs no
	// lookup.
	var dgst digest.Digest
	var manifestBlob []byte
	var manifestType string
	if spec.IsImageByDigest() {
		dgst = digest.NewDigestFromEncoded(digest.Algorithm(spec.Algorithm), spec.Digest)
	} else {
		manifestBlob, manifestType, err = getManifest(ctx, srcRef, sys)
		if err != nil {
			return nil, info, err
		}
		if dgst, err = manifest.Digest(manifestBlob); err != nil {
			return nil, info, fmt.Errorf("digest: %w", err)
		}
	}
	info.Digest = dgst.String()

	// The entry is named "<algorithm>-<hex>", oc-mirror's tag-safe form of a digest.
	key := image.ImageSpec{Algorithm: dgst.Algorithm().String(), Digest: dgst.Encoded()}.AlgorithmAndDigest()
	entry := filepath.Join(r.opts.CacheDir, "catalogs", key)
	if label, ok := readComplete(entry); ok {
		dc, err := loadConfigs(ctx, entry, label)
		if err != nil {
			return nil, info, err
		}
		info.CacheHit = true
		return dc, info, nil
	}

	if manifestBlob == nil {
		if manifestBlob, manifestType, err = getManifest(ctx, srcRef, sys); err != nil {
			return nil, info, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return nil, info, err
	}
	layoutDir, err := os.MkdirTemp(filepath.Dir(entry), ".layout-")
	if err != nil {
		return nil, info, err
	}
	defer os.RemoveAll(layoutDir)
	if err := copyCatalog(ctx, srcRef, layoutDir, manifestBlob, manifestType, sys); err != nil {
		return nil, info, err
	}

	tmp, err := os.MkdirTemp(filepath.Dir(entry), ".extract-")
	if err != nil {
		return nil, info, err
	}
	defer os.RemoveAll(tmp)
	label, err := extractLayout(layoutDir, tmp)
	if err != nil {
		return nil, info, err
	}
	if err := os.WriteFile(filepath.Join(tmp, completeFile), []byte(label), 0o644); err != nil {
		return nil, info, err
	}
	if err := os.Rename(tmp, entry); err != nil {
		// Another isc process may have filled the same entry first; use it.
		if _, ok := readComplete(entry); !ok {
			return nil, info, fmt.Errorf("cache: %w", err)
		}
	}
	dc, err := loadConfigs(ctx, entry, label)
	if err != nil {
		return nil, info, err
	}
	return dc, info, nil
}

// loadLayout loads a catalog from a local OCI layout. The layout is the image the
// ISC names, so it's read directly, without the cache.
func (r *registry) loadLayout(ctx context.Context, dir string) (*declcfg.DeclarativeConfig, error) {
	tmp, err := os.MkdirTemp("", "isc-catalog-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	label, err := extractLayout(dir, tmp)
	if err != nil {
		return nil, err
	}
	return loadConfigs(ctx, tmp, label)
}

func getManifest(ctx context.Context, ref types.ImageReference, sys *types.SystemContext) ([]byte, string, error) {
	src, err := ref.NewImageSource(ctx, sys)
	if err != nil {
		return nil, "", err
	}
	defer src.Close()
	blob, mimeType, err := src.GetManifest(ctx, nil)
	if err != nil {
		return nil, "", fmt.Errorf("manifest: %w", err)
	}
	return blob, mimeType, nil
}

// copyCatalog copies the catalog into an OCI layout at dir, as oc-mirror does
// (EnsureCatalogInOCIFormat: signatures removed, an accept-anything policy), but
// only the instance oc-mirror reads: the first image in a multi-arch index.
func copyCatalog(ctx context.Context, src types.ImageReference, dir string, manifestBlob []byte, manifestType string, sys *types.SystemContext) error {
	dst, err := ocilayout.NewReference(dir, "")
	if err != nil {
		return err
	}
	policy, err := signature.NewPolicyContext(&signature.Policy{
		Default: []signature.PolicyRequirement{signature.NewPRInsecureAcceptAnything()},
	})
	if err != nil {
		return err
	}
	defer func() { _ = policy.Destroy() }()

	opts := &copy.Options{SourceCtx: sys, DestinationCtx: sys, RemoveSignatures: true}
	if manifest.MIMETypeIsMultiImage(manifestType) {
		instance, err := firstImageInstance(manifestBlob, manifestType)
		if err != nil {
			return err
		}
		if instance != "" {
			opts.ImageListSelection = copy.CopySpecificImages
			opts.Instances = []digest.Digest{instance}
		} else {
			// No image at the top level, only nested indexes: copy everything and
			// let the selection recurse, as oc-mirror's does.
			opts.ImageListSelection = copy.CopyAllImages
		}
	}
	if _, err := copy.Image(ctx, policy, dst, src, opts); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	return nil
}

// firstImageInstance returns the first instance in a manifest list that is an
// image rather than another list, the order oc-mirror's selection uses; empty if
// there is none.
func firstImageInstance(blob []byte, mimeType string) (digest.Digest, error) {
	list, err := manifest.ListFromBlob(blob, mimeType)
	if err != nil {
		return "", fmt.Errorf("manifest list: %w", err)
	}
	for _, d := range list.Instances() {
		inst, err := list.Instance(d)
		if err != nil {
			return "", err
		}
		if !manifest.MIMETypeIsMultiImage(inst.MediaType) {
			return d, nil
		}
	}
	return "", nil
}

const completeFile = "complete"

// readComplete reports whether entry is a finished cache entry, and the configs
// label recorded in its marker.
func readComplete(entry string) (string, bool) {
	label, err := os.ReadFile(filepath.Join(entry, completeFile))
	if err != nil {
		return "", false
	}
	return string(label), true
}

func loadConfigs(ctx context.Context, dir, label string) (*declcfg.DeclarativeConfig, error) {
	configs := filepath.Join(dir, strings.Trim(label, "/"))
	if _, err := os.Stat(configs); err != nil {
		return nil, fmt.Errorf("configs: %w", err)
	}
	dc, err := declcfg.LoadFS(ctx, os.DirFS(configs))
	if err != nil {
		return nil, fmt.Errorf("failed to load catalog config: %w", err)
	}
	return dc, nil
}

// ErrNoConfigsLabel is returned for a catalog image without the configs label
// (operator.ConfigsV1Label). oc-mirror extracts nothing from such an image and fails later with "no
// related images found"; isc says why.
var ErrNoConfigsLabel = errors.New("the catalog image has no " + operator.ConfigsV1Label + " label, so oc-mirror finds no configs in it")
