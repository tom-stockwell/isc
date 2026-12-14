// Copied from oc-mirror (github.com/openshift/oc-mirror, Apache-2.0; see
// internal/ocmirror/LICENSE) at commit 0ff2c6c6311f60bf0269f9208d185b4a1a0e2084,
// file internal/pkg/consts/const.go, unchanged apart from import paths.

package consts

const (
	// Protocol constants
	FileProtocol       string = "file://"
	DirProtocol        string = "dir://"
	DockerProtocol     string = "docker://"
	OciProtocol        string = "oci://"
	OciProtocolTrimmed string = "oci:"

	TestFolder string = "../../../tests/unit/testdata/"
)
