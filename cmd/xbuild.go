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
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/skeleton"
	"github.com/osapi-io/gohai/pkg/gohai/xbuild"
)

// xbuildMain is the main.go of a binary that gohai xbuild builds: the main
// of gohai.
const xbuildMain = `// Command gohai is gohai with extensions, which gohai xbuild built.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/osapi-io/gohai/cmd"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cmd.Execute(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
`

// built is what gohai xbuild --json prints: the binary that it wrote, each
// --with that it has, and the steps after it.
type built struct {
	Output string   `json:"output"`
	With   []string `json:"with"`
	Next   []step   `json:"next"`
}

// xbuildRunner is the runner of the go command for gohai xbuild, which a
// test replaces.
var xbuildRunner = xbuild.Toolchain()

// readBuildInfo is debug.ReadBuildInfo, which a test replaces.
var readBuildInfo = debug.ReadBuildInfo

// gohaiVersionFn is gohaiVersion, which a test replaces.
var gohaiVersionFn = gohaiVersion

func newXbuildCommand() *cobra.Command {
	var (
		withs  []string
		output string
		dir    string
	)
	cmd := &cobra.Command{
		Use:   "xbuild",
		Short: "Build a gohai binary with extensions compiled in",
		Long: `An extension is a Go module whose init calls gohai.Register. xbuild writes
a main.go that runs gohai, an extensions.go that imports each extension, and
a go.mod, and runs the go command to build them, so the go command must be
on PATH. The binary that it builds has each extension in collect, validate
and gohai extension list.

Give --with for each package whose init registers an extension:

  <package>            the latest version of its module
  <package>@<version>  that version of its module
  <package>=<dir>      the module in dir, such as one that you change

A replace directive in the go.mod of an extension does nothing here, as Go
reads replace only in the main module: give the replace as its own --with,
such as --with github.com/osapi-io/gohai=<dir>.

The binary builds from the version of this gohai. go get cannot fetch the
version of a development or snapshot build of gohai, such as a go build of
a checkout: give --with github.com/osapi-io/gohai=<dir> for the checkout,
or --with github.com/osapi-io/gohai@<version> for a release.`,
		Example: `  gohai xbuild --with github.com/acme/gohai-raid@v1.2.0
  gohai xbuild --with github.com/acme/gohai-raid=../gohai-raid -o ./gohai
  gohai xbuild --with github.com/acme/gohai-raid --dir ./build`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			opts := xbuild.Options{
				Module:  skeleton.Module,
				Main:    []byte(xbuildMain),
				Version: gohaiVersionFn(),
				Output:  output,
				Dir:     dir,
			}
			for _, s := range withs {
				w, err := xbuild.ParseWith(s)
				if err != nil {
					return cli.Usage(err)
				}
				opts.With = append(opts.With, w)
			}
			if err := xbuild.Build(c.Context(), hostFS, xbuildRunner, opts); err != nil {
				return fmt.Errorf("xbuild: %w", err)
			}
			out := c.OutOrStdout()
			next := []step{
				{Step: output + " extension list"},
				{Step: output + " extension validate"},
			}
			if cli.WantsJSON(c) {
				return writeJSON(out, built{Output: output, With: withs, Next: next})
			}
			cli.Print(out, cli.Success(out, "built "+output))
			cli.Print(out, "")
			cli.Print(out, "Next:")
			for _, st := range next {
				cli.Print(out, "  "+st.Step)
			}

			return nil
		},
	}
	cmd.Flags().StringSliceVar(
		&withs,
		"with",
		nil,
		"A package whose init registers an extension: <package>, <package>@<version> or <package>=<dir> (repeatable)",
	)
	//nolint:errcheck // the flag is declared above
	_ = cmd.MarkFlagRequired("with")
	cmd.Flags().
		StringVarP(&output, "output", "o", "gohai", "The path of the binary to write, which xbuild replaces when it is there")
	cmd.Flags().StringVar(
		&dir,
		"dir",
		"",
		"Write the source of the binary in this directory, and keep it (default: a temporary directory)",
	)

	return cmd
}

// gohaiVersion is the module version of the gohai that runs: the version of
// a release, or of the gohai module in the build information of a binary
// that go install or gohai xbuild built. It is "" for a development build,
// and for a gohai that a replace directive points to a directory.
func gohaiVersion() string {
	if v := xbuild.Version(version); v != "" {
		return v
	}
	info, ok := readBuildInfo()
	if !ok {
		return ""
	}
	if info.Main.Path == skeleton.Module {
		// go tool gohai in a module that replaces gohai with a directory
		// gives the version of its require, such as v0.0.0, which go get
		// cannot fetch.
		if info.Main.Replace != nil {
			return ""
		}

		return xbuild.Version(info.Main.Version)
	}
	for _, d := range info.Deps {
		if d.Path == skeleton.Module && d.Replace == nil {
			return xbuild.Version(d.Version)
		}
	}

	return ""
}
