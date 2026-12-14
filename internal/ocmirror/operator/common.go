// Copied from oc-mirror (github.com/openshift/oc-mirror, Apache-2.0; see
// internal/ocmirror/LICENSE) at commit 0ff2c6c6311f60bf0269f9208d185b4a1a0e2084,
// file internal/pkg/operator/common.go: the constant operatorsConfigsV1Label
// only. Changes: renamed with a capital letter (OperatorsConfigsV1Label) so isc
// can use it.

package operator

const (
	OperatorsConfigsV1Label string = "operators.operatorframework.io.index.configs.v1"
)
