package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/operator-framework/operator-registry/alpha/declcfg"
	"github.com/spf13/cobra"

	"github.com/tom-stockwell/isc/internal/catalog"
	"github.com/tom-stockwell/isc/internal/isc"
	"github.com/tom-stockwell/isc/internal/validate"
)

// catalogFlags are the flags every command that reads catalogs takes.
type catalogFlags struct {
	cacheDir     string
	authFile     string
	tlsVerify    bool
	fetchTimeout int
}

func (f *catalogFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.cacheDir, "cache-dir", "", "catalog cache directory (default ${XDG_CACHE_HOME:-~/.cache}/isc)")
	cmd.Flags().StringVar(&f.authFile, "authfile", "", "registry credentials file (default: the containers/image lookup)")
	cmd.Flags().BoolVar(&f.tlsVerify, "tls-verify", true, "verify registry TLS certificates")
	cmd.Flags().IntVar(&f.fetchTimeout, "fetch-timeout", 1800, "seconds allowed to fetch each catalog")
}

func (f *catalogFlags) options() (catalog.Options, error) {
	dir := f.cacheDir
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return catalog.Options{}, usageError{fmt.Errorf("no default cache directory (%w): set --cache-dir", err)}
		}
		dir = filepath.Join(base, "isc")
	}
	if f.fetchTimeout < 0 {
		return catalog.Options{}, usageError{errors.New("--fetch-timeout must not be negative")}
	}
	return catalog.Options{
		CacheDir:  dir,
		AuthFile:  f.authFile,
		TLSVerify: f.tlsVerify,
		Timeout:   time.Duration(f.fetchTimeout) * time.Second,
	}, nil
}

// loggingSource reports each catalog fetch on stderr, for -v.
type loggingSource struct {
	src catalog.Source
	out io.Writer
}

func (s loggingSource) Load(ctx context.Context, ref string) (*declcfg.DeclarativeConfig, catalog.Info, error) {
	dc, info, err := s.src.Load(ctx, ref)
	if err == nil {
		how := "fetched"
		if info.CacheHit {
			how = "from cache"
		}
		if info.Digest != "" {
			fmt.Fprintf(s.out, "catalog %s: %s %s\n", ref, info.Digest, how)
		} else {
			fmt.Fprintf(s.out, "catalog %s: read from the layout\n", ref)
		}
	}
	return dc, info, err
}

func newValidateCmd(global *globalOptions) *cobra.Command {
	var (
		offline bool
		strict  bool
		cat     catalogFlags
	)
	cmd := &cobra.Command{
		Use:   "validate [flags] FILE...",
		Short: "Check ImageSetConfigurations are valid and that oc-mirror will run with them",
		Long: `Check each ImageSetConfiguration file is valid and that oc-mirror will run with it,
before running oc-mirror: oc-mirror's own loading and validation, then (unless
--offline) oc-mirror's operator filter run on each catalog.

Findings go to stderr, one per line. "validation successful" goes to stdout only
if there are no errors (and, with --strict, no warnings). Use - to read one ISC
from stdin.

Exit codes: 0 valid, 1 invalid or couldn't check, 2 usage error.`,
		Args: usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, files []string) error {
			stdin := 0
			for _, f := range files {
				if f == "-" {
					stdin++
				}
			}
			if stdin > 1 {
				return usageError{errors.New("- (stdin) can be given only once")}
			}
			opts := validate.Options{Offline: offline}
			if !offline {
				catOpts, err := cat.options()
				if err != nil {
					return err
				}
				opts.Catalogs = catalog.NewRegistry(catOpts)
				if global.verbose {
					opts.Catalogs = loggingSource{src: opts.Catalogs, out: cmd.ErrOrStderr()}
				}
			}

			var errs, warnings int
			for _, f := range files {
				var findings []validate.Finding
				var err error
				if f == "-" {
					findings, err = validate.Reader(cmd.Context(), isc.StdinName, cmd.InOrStdin(), opts)
				} else {
					findings, err = validate.File(cmd.Context(), f, opts)
				}
				for _, finding := range findings {
					fmt.Fprintln(cmd.ErrOrStderr(), finding)
					if finding.Level == validate.Error {
						errs++
					} else {
						warnings++
					}
				}
				if err != nil {
					return err
				}
			}

			if errs > 0 || (strict && warnings > 0) {
				return fmt.Errorf("validation failed: %s, %s", count(errs, "error"), count(warnings, "warning"))
			}
			msg := "validation successful"
			if warnings > 0 {
				msg += " (" + count(warnings, "warning") + ")"
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), msg)
			return err
		},
	}
	cmd.Flags().BoolVar(&offline, "offline", false, "static checks only: no catalog fetches, no network, no cache")
	cmd.Flags().BoolVar(&strict, "strict", false, "fail on warnings too")
	cat.add(cmd)
	return cmd
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
