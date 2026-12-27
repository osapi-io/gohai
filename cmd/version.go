// Copyright (c) 2026 John Dewey

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package cmd

import (
	"fmt"
	"io"
	"text/tabwriter"

	goversion "github.com/caarlos0/go-version"
	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/pkg/gohai"
)

var (
	commit    = ""
	treestate = ""
	date      = ""
	builtBy   = ""
)

// versionFn is gohai.Version, which a test replaces.
var versionFn = gohai.Version

func buildVersion() goversion.Info {
	return goversion.GetVersionInfo(
		goversion.WithAppDetails(
			"gohai",
			"SDK-first Go library for collecting system facts.\n",
			"https://github.com/osapi-io/gohai",
		),
		func(i *goversion.Info) {
			if commit != "" {
				i.GitCommit = commit
			}
			if treestate != "" {
				i.GitTreeState = treestate
			}
			if date != "" {
				i.BuildDate = date
			}
			i.GitVersion = versionFn()
			if builtBy != "" {
				i.BuiltBy = builtBy
			}
		},
	)
}

// versionInfo is what gohai version prints with --json: the build of the
// binary, with the keys of osapi version, and each extension that it has.
type versionInfo struct {
	Version    string                  `json:"version"`
	Commit     string                  `json:"commit"`
	TreeState  string                  `json:"tree_state"`
	BuildDate  string                  `json:"build_date"`
	BuiltBy    string                  `json:"built_by"`
	GoVersion  string                  `json:"go_version"`
	Platform   string                  `json:"platform"`
	Compiler   string                  `json:"compiler"`
	ModuleSum  string                  `json:"module_checksum"`
	Extensions []gohai.ExtensionModule `json:"extensions"`
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Display the version of gohai, and the extensions that it has",
		Long: `The build of this binary: its version, the commit and the tree that it was
built from, and the Go that built it. Then each extension that the binary
has, such as one that gohai xbuild built in: its name, its kind, and the
module and the version of the module that it comes from.

The version is the version of a release, or the version of the module
github.com/osapi-io/gohai in the build information of the binary, such as
a binary of gohai xbuild. It is devel for a development build. gohai
collect writes the same version and extensions under _gohai.`,
		Example:       "  gohai version\n  gohai version --json",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			v := buildVersion()
			info := versionInfo{
				Version:    v.GitVersion,
				Commit:     v.GitCommit,
				TreeState:  v.GitTreeState,
				BuildDate:  v.BuildDate,
				BuiltBy:    v.BuiltBy,
				GoVersion:  v.GoVersion,
				Platform:   v.Platform,
				Compiler:   v.Compiler,
				ModuleSum:  v.ModuleSum,
				Extensions: extensionModulesFn(extensionsFn()),
			}
			if err := writeVersion(c.OutOrStdout(), info, cli.WantsJSON(c)); err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		},
	}
}

// writeVersion writes info as a table: a row for each part of the build,
// then a row for each extension.
func writeVersion(
	out io.Writer,
	info versionInfo,
	asJSON bool,
) error {
	if asJSON {
		return writeJSON(out, info)
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, row := range [][2]string{
		{"VERSION", info.Version},
		{"COMMIT", info.Commit},
		{"TREE STATE", info.TreeState},
		{"BUILD DATE", info.BuildDate},
		{"BUILT BY", info.BuiltBy},
		{"GO VERSION", info.GoVersion},
		{"PLATFORM", info.Platform},
	} {
		_, _ = fmt.Fprintf(w, "%s\t%s\n", row[0], row[1])
	}
	if len(info.Extensions) == 0 {
		_, _ = fmt.Fprintln(w, "EXTENSIONS\tnone")

		return w.Flush()
	}
	if err := w.Flush(); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(out)

	return writeExtensionList(out, info.Extensions)
}
