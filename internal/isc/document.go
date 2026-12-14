// Package isc loads ImageSetConfigurations with oc-mirror's own loader, so isc
// accepts exactly what oc-mirror accepts.
package isc

import (
	"errors"
	"fmt"
	"io"
	"os"

	"go.yaml.in/yaml/v3"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"

	"github.com/tom-stockwell/isc/internal/ocmirror/api/v2alpha1"
	"github.com/tom-stockwell/isc/internal/ocmirror/config"
)

// StdinName names an ISC read from standard input, in place of a file path.
const StdinName = "<stdin>"

// Document is an ImageSetConfiguration loaded from a file: the typed view for
// reading, and the YAML node tree for edits that keep comments and key order.
// Path is the name messages use: the file path, or StdinName.
type Document struct {
	Path   string
	Config v2alpha1.ImageSetConfiguration
	Node   *yaml.Node
}

// LoadError is a file that oc-mirror's loader rejects.
type LoadError struct {
	Path string
	Err  error
}

func (e *LoadError) Error() string { return fmt.Sprintf("%s: %v", e.Path, e.Err) }
func (e *LoadError) Unwrap() error { return e.Err }

// Problems splits oc-mirror's error into the separate problems it reports:
// Validate returns one aggregated error per failed check (validate.go).
func (e *LoadError) Problems() []error {
	var agg utilerrors.Aggregate
	if errors.As(e.Err, &agg) {
		return agg.Errors()
	}
	return []error{e.Err}
}

// Load reads path with oc-mirror's ReadConfig (strict YAML, kind and stanza
// checks, unknown fields rejected, and all of Validate), then parses the same
// file into a YAML node tree.
func Load(path string) (*Document, error) {
	return LoadNamed(path, path)
}

// LoadNamed is Load, with name used in place of path in the document and in
// errors.
func LoadNamed(name, path string) (*Document, error) {
	loaded, err := config.ReadConfig(path, v2alpha1.ImageSetConfigurationKind)
	if err != nil {
		return nil, &LoadError{Path: name, Err: err}
	}
	// ReadConfig returns the configuration by value for this kind (load.go).
	cfg, ok := loaded.(v2alpha1.ImageSetConfiguration)
	if !ok {
		return nil, fmt.Errorf("%s: unexpected configuration type %T", name, loaded)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &Document{Path: name, Config: cfg, Node: &node}, nil
}

// LoadReader loads an ISC from r, named name (e.g. StdinName). oc-mirror's
// ReadConfig only reads files, so the content goes through a private temporary
// file, removed afterwards: input from a reader is loaded exactly as a file is.
func LoadReader(name string, r io.Reader) (*Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	tmp, err := os.CreateTemp("", "isc-*.yaml")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return LoadNamed(name, tmp.Name())
}
