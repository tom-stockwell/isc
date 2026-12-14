// Hand-written, not synced: like operator/exports.go, it exports the unexported
// functions copied into manifest.go, unchanged.

package manifest

import (
	gcrv1 "github.com/google/go-containerregistry/pkg/v1"
)

// MaxRecurseDepth is how deep oc-mirror looks into nested indexes for an image:
// the constant inside its GetOCIImageFromIndex method (internal/pkg/manifest/
// oci-manifest.go), which can't be extracted, since methods aren't copied.
const MaxRecurseDepth = 5

// ImageFromIndex returns the first image in idx, or in the first index it
// contains, down to maxDepth levels, exactly as oc-mirror selects the catalog
// image it reads.
func ImageFromIndex(idx gcrv1.ImageIndex, maxDepth uint8) (gcrv1.Image, error) { //nolint:ireturn // go-containerregistry's interface
	return getImageFromIndex(idx, maxDepth)
}
