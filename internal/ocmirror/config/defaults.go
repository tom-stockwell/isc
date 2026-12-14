// Copied from oc-mirror (github.com/openshift/oc-mirror, Apache-2.0; see
// internal/ocmirror/LICENSE) at commit 0ff2c6c6311f60bf0269f9208d185b4a1a0e2084,
// file internal/pkg/config/defaults.go, unchanged apart from import paths.

package config

import (
	"github.com/tom-stockwell/isc/internal/ocmirror/api/v2alpha1"
)

// Complete set default values in the DeleteImageSetConfiguration
// when applicable
func CompleteDelete(cfg *v2alpha1.DeleteImageSetConfiguration) {
	completeReleaseArchitecturesDelete(cfg)
}

func completeReleaseArchitecturesDelete(cfg *v2alpha1.DeleteImageSetConfiguration) {
	if len(cfg.Delete.Platform.Channels) != 0 && len(cfg.Delete.Platform.Architectures) == 0 {
		cfg.Delete.Platform.Architectures = []string{v2alpha1.DefaultPlatformArchitecture}
	}
}
