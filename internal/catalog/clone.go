package catalog

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/operator-framework/operator-registry/alpha/declcfg"
)

// Clone returns a deep copy of dc. catalog-filter edits its input in place when
// no packages are configured, and its output shares slices with the input, so
// every filter run gets its own copy (see the validate plan's implementation
// design).
func Clone(dc *declcfg.DeclarativeConfig) (*declcfg.DeclarativeConfig, error) {
	data, err := json.Marshal(dc)
	if err != nil {
		return nil, fmt.Errorf("clone catalog: %w", err)
	}
	var out declcfg.DeclarativeConfig
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("clone catalog: %w", err)
	}
	// Bundle fields tagged json:"-" don't survive the round trip.
	for i := range out.Bundles {
		out.Bundles[i].CsvJSON = dc.Bundles[i].CsvJSON
		out.Bundles[i].Objects = slices.Clone(dc.Bundles[i].Objects)
	}
	return &out, nil
}
