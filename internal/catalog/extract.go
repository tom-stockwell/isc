package catalog

import (
	"archive/tar"
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"

	"github.com/tom-stockwell/isc/internal/ocmirror/archive/utils"
	"github.com/tom-stockwell/isc/internal/ocmirror/manifest"
	"github.com/tom-stockwell/isc/internal/ocmirror/operator"
)

// extractLayout extracts the file-based configs of the catalog image in the OCI
// layout dir into to, and returns the configs label. It follows oc-mirror's
// ExtractOCIConfigLayers (internal/pkg/operator/catalog_handler.go) and
// ExtractOCILayers (internal/pkg/manifest/oci-manifest.go), with oc-mirror's own
// image selection and untar filter from the pinned copy. Unlike oc-mirror, which
// extracts nothing when the label is missing and fails later with "no related
// images found", a missing label is an error here.
func extractLayout(dir, to string) (string, error) {
	idx, err := layout.ImageIndexFromPath(dir)
	if err != nil {
		return "", fmt.Errorf("failed to read oci index image: %w", err)
	}
	img, err := manifest.ImageFromIndex(idx, manifest.MaxRecurseDepth)
	if err != nil {
		return "", err
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return "", fmt.Errorf("failed to get catalog oci image config: %w", err)
	}
	label := cfg.Config.Labels[operator.ConfigsV1Label]
	if label == "" {
		return "", ErrNoConfigsLabel
	}

	trimmed := strings.Trim(label, "/")
	stream := mutate.Extract(img)
	defer stream.Close()
	if err := utils.UntarWithFilter(stream, to, func(h *tar.Header) bool {
		return strings.Contains(h.Name, trimmed)
	}); err != nil {
		return "", fmt.Errorf("untar OCI image: %w", err)
	}
	return label, nil
}
