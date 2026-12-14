// Copied from oc-mirror (github.com/openshift/oc-mirror, Apache-2.0; see
// internal/ocmirror/LICENSE) at commit 0ff2c6c6311f60bf0269f9208d185b4a1a0e2084,
// file internal/pkg/config/defaults_test.go, unchanged apart from import paths.

package config

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tom-stockwell/isc/internal/ocmirror/api/v2alpha1"
)

func TestDeleteComplete(t *testing.T) {

	type spec struct {
		name      string
		config    v2alpha1.DeleteImageSetConfiguration
		expConfig v2alpha1.DeleteImageSetConfiguration
	}

	cases := []spec{
		{
			name: "Invalid/UnsupportedReleaseArchitecture",
			config: v2alpha1.DeleteImageSetConfiguration{
				DeleteImageSetConfigurationSpec: v2alpha1.DeleteImageSetConfigurationSpec{
					Delete: v2alpha1.Delete{
						Platform: v2alpha1.Platform{
							Architectures: []string{},
							Channels: []v2alpha1.ReleaseChannel{
								{
									Name: "channel1",
								},
								{
									Name: "channel2",
								},
							},
						},
					},
				},
			},
			expConfig: v2alpha1.DeleteImageSetConfiguration{
				DeleteImageSetConfigurationSpec: v2alpha1.DeleteImageSetConfigurationSpec{
					Delete: v2alpha1.Delete{
						Platform: v2alpha1.Platform{
							Architectures: []string{v2alpha1.DefaultPlatformArchitecture},
							Channels: []v2alpha1.ReleaseChannel{
								{
									Name: "channel1",
								},
								{
									Name: "channel2",
								},
							},
						},
					},
				},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			CompleteDelete(&c.config)
			require.Equal(t, c.config, c.expConfig)
		})
	}
}
