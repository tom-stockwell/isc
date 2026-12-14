// Package ocmirror records which oc-mirror commit the code copied into its
// subpackages came from. The subpackages hold only code copied from oc-mirror,
// each file with a header naming its source; see README.md here.
package ocmirror

// Commit is the oc-mirror commit (github.com/openshift/oc-mirror) the copied
// code comes from. When copying more code, copy it from this commit, or update
// every copied file and this constant together.
const Commit = "0ff2c6c6311f60bf0269f9208d185b4a1a0e2084"
