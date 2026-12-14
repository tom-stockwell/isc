// Package validate checks that an ImageSetConfiguration is valid and that
// oc-mirror will run with it, using oc-mirror's own loading and filtering.
package validate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/operator-framework/operator-registry/alpha/declcfg"

	"github.com/tom-stockwell/isc/internal/catalog"
	"github.com/tom-stockwell/isc/internal/isc"
	"github.com/tom-stockwell/isc/internal/ocmirror/api/v2alpha1"
	"github.com/tom-stockwell/isc/internal/ocmirror/operator"
)

// Level is how serious a finding is.
type Level int

const (
	// Error means oc-mirror would reject the ISC or fail while mirroring it.
	Error Level = iota
	// Warning means oc-mirror would run, but probably not as intended.
	Warning
)

func (l Level) String() string {
	if l == Warning {
		return "warning"
	}
	return "error"
}

// Finding is one problem in an ISC. The fields after Level say where it is; the
// empty ones are left out when it's printed.
type Finding struct {
	Level   Level
	File    string
	Catalog string
	Package string
	Channel string
	Message string
}

// String formats the finding as one line, e.g.
// "warning: isc.yaml: catalog REF: package foo: not in the catalog".
func (f Finding) String() string {
	parts := []string{f.Level.String()}
	for _, p := range []struct{ label, value string }{
		{"", f.File}, {"catalog ", f.Catalog}, {"package ", f.Package}, {"channel ", f.Channel},
	} {
		if p.value != "" {
			parts = append(parts, p.label+p.value)
		}
	}
	return strings.Join(append(parts, f.Message), ": ")
}

// Options configure a check.
type Options struct {
	// Offline skips the catalog checks: no catalog is fetched.
	Offline bool
	// Catalogs loads catalogs for the catalog checks.
	Catalogs catalog.Source
}

// File checks the ISC at path. Findings are problems in the ISC; the error means
// it couldn't be checked (a catalog fetch failed, or the file couldn't be read).
func File(ctx context.Context, path string, opts Options) ([]Finding, error) {
	doc, err := isc.Load(path)
	return check(ctx, path, doc, err, opts)
}

// Reader checks the ISC read from r, named name in findings (e.g. isc.StdinName).
func Reader(ctx context.Context, name string, r io.Reader, opts Options) ([]Finding, error) {
	doc, err := isc.LoadReader(name, r)
	return check(ctx, name, doc, err, opts)
}

func check(ctx context.Context, name string, doc *isc.Document, loadErr error, opts Options) ([]Finding, error) {
	if loadErr != nil {
		// What oc-mirror's loader rejects is a finding for each check that failed
		// (ReadConfig and Validate, internal/pkg/config); anything else means the
		// file couldn't be checked.
		var le *isc.LoadError
		if !errors.As(loadErr, &le) {
			return nil, loadErr
		}
		var findings []Finding
		for _, p := range le.Problems() {
			findings = append(findings, Finding{Level: Error, File: name, Message: p.Error()})
		}
		return findings, nil
	}

	var findings []Finding
	var toFilter []v2alpha1.Operator
	for _, op := range doc.Config.Mirror.Operators {
		// The filter configuration oc-mirror builds for the entry
		// (filterFromImageSetConfig, internal/pkg/operator/catalog_handler.go).
		if _, err := operator.FilterFromImageSetConfig(op); err != nil {
			findings = append(findings, Finding{Level: Error, File: name, Catalog: op.Catalog, Message: err.Error()})
			continue
		}
		if len(op.Packages) == 0 && !op.Full {
			findings = append(findings, Finding{Level: Warning, File: name, Catalog: op.Catalog,
				Message: "no packages listed, so oc-mirror mirrors every package in the catalog (the head of each channel)"})
		}
		toFilter = append(toFilter, op)
	}
	if opts.Offline {
		return findings, nil
	}

	loaded := map[string]*declcfg.DeclarativeConfig{}
	for _, op := range toFilter {
		dc, ok := loaded[op.Catalog]
		if !ok {
			var err error
			dc, _, err = opts.Catalogs.Load(ctx, op.Catalog)
			if errors.Is(err, catalog.ErrNoConfigsLabel) {
				findings = append(findings, Finding{Level: Error, File: name, Catalog: op.Catalog, Message: catalog.ErrNoConfigsLabel.Error()})
				continue
			}
			if err != nil {
				return findings, err
			}
			loaded[op.Catalog] = dc
		}
		catFindings, err := checkCatalog(ctx, name, op, dc)
		if err != nil {
			return findings, err
		}
		findings = append(findings, catFindings...)
	}
	return findings, nil
}

// checkCatalog checks one operator entry against its catalog.
func checkCatalog(ctx context.Context, name string, op v2alpha1.Operator, dc *declcfg.DeclarativeConfig) ([]Finding, error) {
	// oc-mirror mirrors the whole catalog unfiltered for this case
	// (filterOperator, internal/pkg/operator/filtered_collector.go).
	if op.Full && len(op.Packages) == 0 {
		return nil, nil
	}

	var findings []Finding
	// catalog-filter skips missing packages and channels without an error, so
	// oc-mirror succeeds but mirrors nothing for them.
	for _, pkg := range op.Packages {
		at := Finding{Level: Warning, File: name, Catalog: op.Catalog, Package: pkg.Name}
		channels := catalogChannels(dc, pkg.Name)
		if channels == nil {
			at.Message = "not in the catalog"
			findings = append(findings, at)
			continue
		}
		for _, ch := range pkg.Channels {
			if !slices.Contains(channels, ch.Name) {
				f := at
				f.Channel, f.Message = ch.Name, "not in the catalog"
				findings = append(findings, f)
			}
		}
		if pkg.DefaultChannel != "" && !slices.Contains(channels, pkg.DefaultChannel) {
			f := at
			f.Message = fmt.Sprintf("defaultChannel %q is not in the catalog", pkg.DefaultChannel)
			findings = append(findings, f)
		}
	}

	// The filter run exactly as oc-mirror runs it, on a copy, since catalog-filter
	// can modify its input. Errors keep oc-mirror's wording (filterOperator).
	cp, err := catalog.Clone(dc)
	if err != nil {
		return nil, err
	}
	if _, err := operator.FilterCatalog(ctx, *cp, op); err != nil {
		findings = append(findings, Finding{Level: Error, File: name, Catalog: op.Catalog,
			Message: fmt.Sprintf("collect catalog %q: %v", op.Catalog, err)})
	}
	return findings, nil
}

// catalogChannels returns the names of pkg's channels in dc, or nil if dc has no
// such package.
func catalogChannels(dc *declcfg.DeclarativeConfig, pkg string) []string {
	found := false
	for _, p := range dc.Packages {
		if p.Name == pkg {
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	channels := []string{}
	for _, ch := range dc.Channels {
		if ch.Package == pkg {
			channels = append(channels, ch.Name)
		}
	}
	return channels
}
