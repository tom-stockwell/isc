// Copied from oc-mirror (github.com/openshift/oc-mirror, Apache-2.0; see
// internal/ocmirror/LICENSE) at commit 0ff2c6c6311f60bf0269f9208d185b4a1a0e2084,
// file internal/pkg/operator/catalog_handler.go: the functions filterPackage,
// filterFromImageSetConfig and filterCatalog only. Changes: renamed with a
// capital letter (FilterPackage, FilterFromImageSetConfig, FilterCatalog) so isc
// can call them, and the calls between them renamed to match; otherwise
// unchanged.

package operator

import (
	"context"
	"fmt"

	"github.com/operator-framework/operator-registry/alpha/declcfg"
	filter "github.com/sherine-k/catalog-filter/pkg/filter/mirror-config/v1alpha1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/tom-stockwell/isc/internal/ocmirror/api/v2alpha1"
)

func FilterPackage(op v2alpha1.IncludePackage) filter.Package {
	p := filter.Package{
		Name:           op.Name,
		DefaultChannel: op.DefaultChannel,
	}
	if op.MinVersion != "" {
		p.VersionRange = ">=" + op.MinVersion
	}
	if op.MaxVersion != "" {
		p.VersionRange += " <=" + op.MaxVersion
	}

	if len(op.Channels) == 0 {
		return p
	}

	p.Channels = make([]filter.Channel, 0, len(op.Channels))
	for _, ch := range op.Channels {
		filterChan := filter.Channel{
			Name: ch.Name,
		}
		if ch.MinVersion != "" {
			filterChan.VersionRange = ">=" + ch.MinVersion
		}
		if ch.MaxVersion != "" {
			filterChan.VersionRange += " <=" + ch.MaxVersion
		}
		p.Channels = append(p.Channels, filterChan)
	}

	return p
}

func FilterFromImageSetConfig(iscCatalogFilter v2alpha1.Operator) (filter.FilterConfiguration, error) {
	catFilter := filter.FilterConfiguration{
		TypeMeta: v1.TypeMeta{
			Kind:       "FilterConfiguration",
			APIVersion: "olm.operatorframework.io/filter/mirror/v1alpha1",
		},
	}

	catFilter.Packages = make([]filter.Package, 0, len(iscCatalogFilter.Packages))
	for _, op := range iscCatalogFilter.Packages {
		catFilter.Packages = append(catFilter.Packages, FilterPackage(op))
	}

	if err := catFilter.Validate(); err != nil {
		return catFilter, fmt.Errorf("failed to validate catalog filter: %w", err)
	}
	return catFilter, nil
}

func FilterCatalog(ctx context.Context, operatorCatalog declcfg.DeclarativeConfig, iscCatalogFilter v2alpha1.Operator) (*declcfg.DeclarativeConfig, error) {
	config, err := FilterFromImageSetConfig(iscCatalogFilter)
	if err != nil {
		return nil, err
	}
	ctlgFilter := filter.NewMirrorFilter(config, []filter.FilterOption{filter.InFull(iscCatalogFilter.Full)}...)
	dc, err := ctlgFilter.FilterCatalog(ctx, &operatorCatalog)
	if err != nil {
		return nil, fmt.Errorf("failed to filter catalog: %w", err)
	}
	return dc, nil
}
