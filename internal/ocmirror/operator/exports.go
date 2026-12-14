// Hand-written, not synced: the one file under internal/ocmirror/ that `just
// sync-ocmirror` doesn't own. It exports the unexported functions copied into
// filter.go, unchanged, so the rest of isc can call oc-mirror's own code.

package operator

import (
	"context"

	"github.com/operator-framework/operator-registry/alpha/declcfg"
	filter "github.com/sherine-k/catalog-filter/pkg/filter/mirror-config/v1alpha1"

	"github.com/tom-stockwell/isc/internal/ocmirror/api/v2alpha1"
)

// ConfigsV1Label is the catalog image label naming the directory that holds its
// file-based configs.
const ConfigsV1Label = operatorsConfigsV1Label

// FilterConfig converts an ISC operator entry into the catalog-filter
// configuration oc-mirror would use, and validates it, as oc-mirror does before
// filtering a catalog.
func FilterConfig(op v2alpha1.Operator) (filter.FilterConfiguration, error) {
	return filterFromImageSetConfig(op)
}

// FilterCatalog filters dc for the ISC operator entry op exactly as oc-mirror
// does. catalog-filter can modify its input and share slices with its output, so
// pass a copy of any catalog that is used again.
func FilterCatalog(ctx context.Context, dc declcfg.DeclarativeConfig, op v2alpha1.Operator) (*declcfg.DeclarativeConfig, error) {
	return filterCatalog(ctx, dc, op)
}
