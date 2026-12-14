// Copied from oc-mirror (github.com/openshift/oc-mirror, Apache-2.0; see
// internal/ocmirror/LICENSE) at commit 0ff2c6c6311f60bf0269f9208d185b4a1a0e2084,
// file internal/pkg/api/v2alpha1/register.go, unchanged apart from import paths.

package v2alpha1

import "k8s.io/apimachinery/pkg/runtime/schema"

const (
	version = "v2alpha1"
	group   = "mirror.openshift.io"
)

var (
	GroupVersion = schema.GroupVersion{Group: group, Version: version}
)
