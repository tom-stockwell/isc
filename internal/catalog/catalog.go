// Package catalog fetches operator catalogs the way oc-mirror does, and caches
// their file-based configs by digest.
//
// oc-mirror's own fetch (EnsureCatalogInOCIFormat in its
// internal/pkg/operator/catalog_handler.go) runs its whole image-mirroring
// machinery, so isc does the copy itself with containers/image, the library that
// machinery is built on. The extraction afterwards is oc-mirror's own code,
// copied into internal/ocmirror (the image selection, the layer extraction and
// the configs label). Two deliberate differences:
//   - only the image oc-mirror reads the configs from (the first in a multi-arch
//     index) is downloaded, not every architecture;
//   - a catalog image without the configs label is an error, where oc-mirror
//     extracts nothing and fails later.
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
	ocmanifest "github.com/tom-stockwell/isc/internal/ocmirror/manifest"
	"github.com/tom-stockwell/isc/internal/ocmirror/operator"
)

// ErrNoConfigsLabel is returned for a catalog image without the configs label.
// oc-mirror extracts nothing from such an image and fails later with "no related
// images found"; isc says why.
var ErrNoConfigsLabel = errors.New("the catalog image has no " + operator.OperatorsConfigsV1Label + " label, so oc-mirror finds no configs in it")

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
	CacheDir string        // the cache root; catalogs go in CacheDir/catalogs
	AuthFile string        // registry credentials; empty uses the containers/image defaults
	Insecure bool          // skip TLS verification (and allow plain HTTP); the zero value verifies
	Timeout  time.Duration // per catalog: resolve, copy and extract; 0 means none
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
	dc, info, err := r.load(ctx, ref, info)
	if err != nil {
		return nil, info, fmt.Errorf("catalog %s: %w", ref, err)
	}
	return dc, info, nil
}

func (r *registry) load(ctx context.Context, ref string, info Info) (*declcfg.DeclarativeConfig, Info, error) {
	spec, err := image.ParseRef(ref)
	if err != nil {
		return nil, info, err
	}
	switch spec.Transport {
	case consts.OciProtocol:
		// A local layout is the image the ISC names, so it's read directly,
		// without the cache.
		dc, err := extractAndLoad(ctx, spec.PathComponent, os.TempDir(), "")
		return dc, info, err
	case consts.DockerProtocol:
	default:
		return nil, info, fmt.Errorf("unsupported transport %q", spec.Transport)
	}

	// containers/image refuses a reference with both a tag and a digest. oc-mirror
	// pulls those by digest (OCPBUGS-33196, in its internal/pkg/operator/common.go),
	// so isc does too.
	pull := spec.Reference
	if spec.IsImageByTagAndDigest() {
		pull = strings.Join([]string{spec.Domain, spec.PathComponent}, "/") + "@" + spec.Algorithm + ":" + spec.Digest
	}
	srcRef, err := docker.ParseReference("//" + pull)
	if err != nil {
		return nil, info, err
	}
	sys := r.systemContext()

	// The digest oc-mirror pins a catalog to: the top-level manifest's, which for
	// a multi-arch catalog is the index's. A reference pinned by digest needs no
	// lookup, so a cached catalog loads without the registry.
	var dgst digest.Digest
	var blob []byte
	var mimeType string
	if spec.IsImageByDigest() {
		dgst = digest.NewDigestFromEncoded(digest.Algorithm(spec.Algorithm), spec.Digest)
	} else {
		if blob, mimeType, err = getManifest(ctx, srcRef, sys); err != nil {
			return nil, info, err
		}
		if dgst, err = manifest.Digest(blob); err != nil {
			return nil, info, fmt.Errorf("digest: %w", err)
		}
	}
	info.Digest = dgst.String()

	// Entries are named "<algorithm>-<hex>", oc-mirror's tag-safe form of a digest.
	key := image.ImageSpec{Algorithm: dgst.Algorithm().String(), Digest: dgst.Encoded()}.AlgorithmAndDigest()
	catalogs := filepath.Join(r.opts.CacheDir, "catalogs")
	entry := filepath.Join(catalogs, key)
	if isComplete(entry) {
		dc, err := loadConfigs(ctx, filepath.Join(entry, configsDir))
		if err != nil {
			return nil, info, err
		}
		info.CacheHit = true
		return dc, info, nil
	}

	if blob == nil {
		if blob, mimeType, err = getManifest(ctx, srcRef, sys); err != nil {
			return nil, info, err
		}
	}
	if err := os.MkdirAll(catalogs, 0o755); err != nil {
		return nil, info, err
	}
	layoutDir, err := os.MkdirTemp(catalogs, ".layout-")
	if err != nil {
		return nil, info, err
	}
	defer os.RemoveAll(layoutDir)
	if err := copyCatalog(ctx, srcRef, layoutDir, blob, mimeType, sys); err != nil {
		return nil, info, err
	}
	dc, err := extractAndLoad(ctx, layoutDir, catalogs, entry)
	return dc, info, err
}

func (r *registry) systemContext() *types.SystemContext {
	sys := &types.SystemContext{AuthFilePath: r.opts.AuthFile}
	if r.opts.Insecure {
		sys.DockerInsecureSkipTLSVerify = types.OptionalBoolTrue
	}
	return sys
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

// copyCatalog copies the catalog into an OCI layout at dir as oc-mirror's
// EnsureCatalogInOCIFormat does (signatures removed, an accept-anything policy),
// but only the instance oc-mirror reads: the first image in a multi-arch index.
func copyCatalog(ctx context.Context, src types.ImageReference, dir string, blob []byte, mimeType string, sys *types.SystemContext) error {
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
	if manifest.MIMETypeIsMultiImage(mimeType) {
		instance, err := firstImageInstance(blob, mimeType)
		if err != nil {
			return err
		}
		if instance != "" {
			opts.ImageListSelection = copy.CopySpecificImages
			opts.Instances = []digest.Digest{instance}
		} else {
			// No image at the top level, only nested indexes: copy everything and
			// let oc-mirror's selection recurse into them.
			opts.ImageListSelection = copy.CopyAllImages
		}
	}
	if _, err := copy.Image(ctx, policy, dst, src, opts); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	return nil
}

// firstImageInstance returns the first instance in a manifest list that is an
// image rather than another list, the one oc-mirror's selection
// (getImageFromIndex) reads; empty if there is none.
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

// A cache entry keeps the extracted configs in configsDir; completeFile marks it
// finished.
const (
	configsDir   = "configs"
	completeFile = "complete"
)

func isComplete(entry string) bool {
	_, err := os.Stat(filepath.Join(entry, completeFile))
	return err == nil
}

// extractAndLoad extracts the configs of the catalog image in the OCI layout
// layoutDir with oc-mirror's code (ExtractOCIConfigLayers' steps: the image from
// GetOCIImageFromIndex, its configs label, ExtractOCILayers), in a working
// directory under parent, and loads them. With entry set, the configs are kept
// there as a cache entry, renamed into place so a failure never leaves a
// half-written one.
func extractAndLoad(ctx context.Context, layoutDir, parent, entry string) (*declcfg.DeclarativeConfig, error) {
	img, err := ocmanifest.GetOCIImageFromIndex(layoutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to get catalog oci image: %w", err)
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("failed to get catalog oci image config: %w", err)
	}
	label := cfg.Config.Labels[operator.OperatorsConfigsV1Label]
	if label == "" {
		return nil, ErrNoConfigsLabel
	}

	work, err := os.MkdirTemp(parent, ".extract-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	extracted := filepath.Join(work, "untar")
	if err := ocmanifest.ExtractOCILayers(img, extracted, label); err != nil {
		return nil, err
	}
	configs := filepath.Join(extracted, label)
	if entry == "" {
		return loadConfigs(ctx, configs)
	}

	tmp := filepath.Join(work, "entry")
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return nil, err
	}
	if err := os.Rename(configs, filepath.Join(tmp, configsDir)); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(tmp, completeFile), nil, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, entry); err != nil && !isComplete(entry) {
		// Unless another isc process filled the same entry first.
		return nil, fmt.Errorf("cache: %w", err)
	}
	return loadConfigs(ctx, filepath.Join(entry, configsDir))
}

// loadConfigs loads a configs directory, as oc-mirror's GetDeclarativeConfig
// does.
func loadConfigs(ctx context.Context, dir string) (*declcfg.DeclarativeConfig, error) {
	dc, err := declcfg.LoadFS(ctx, os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("failed to load catalog config: %w", err)
	}
	return dc, nil
}
