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
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// The output formats of gohai collect.
const (
	formatOhai = "ohai"
	formatOCSF = "ocsf"
)

func newCollectCommand() *cobra.Command {
	var (
		pretty         bool
		flat           bool
		format         string
		listCollectors bool
		noDefaults     bool
		withTimings    bool
		categories     []string
		reg            *catalog.Registry
	)

	enabled := newFlagSet()
	disabled := newFlagSet()

	cmd := &cobra.Command{
		Use:   "collect",
		Short: "Collect system facts",
		Long: `It prints the facts as JSON: the default set of collectors, or the
collectors that the flags select. gohai collector list shows each
collector, and whether it runs by default.

The JSON of --format ohai also has _gohai: the version of gohai and each
extension of the binary, as gohai version --json lists them. A reader of
stored facts reads from it which schemas the facts need.

Output formats:
  --format ohai    Collector-centric JSON (default)
  --format ocsf    OCSF inventory_info event (class_uid 5001)`,
		Example: `  gohai collect --pretty
  gohai collect --format ocsf --pretty
  gohai collect --no-defaults --collector.cpu --collector.memory
  gohai collect --pretty | gohai validate`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			if listCollectors {
				return cli.WriteCollectorList(c.OutOrStdout(), reg)
			}

			return runCollect(
				c.Context(),
				c.OutOrStdout(),
				enabled,
				disabled,
				categories,
				format,
				pretty,
				flat,
				noDefaults,
				withTimings,
			)
		},
	}

	cmd.Flags().StringVar(
		&format,
		"format",
		formatOhai,
		"output format: ohai (default) or ocsf",
	)
	cmd.Flags().BoolVar(&pretty, "pretty", false, "Pretty-print JSON output")
	cmd.Flags().BoolVar(&flat, "flat", false, "Output flat key=value pairs")
	cmd.Flags().
		BoolVar(&listCollectors, "list-collectors", false, "list available collectors and exit")
	cmd.Flags().BoolVar(
		&noDefaults,
		"no-defaults",
		false,
		"skip the recommended default collector set; only --collector.X flags are honoured",
	)
	cmd.Flags().BoolVar(
		&withTimings,
		"with-timings",
		false,
		"embed per-collector timings and errors under _timings in the JSON output",
	)
	cmd.Flags().StringSliceVar(
		&categories,
		"category",
		nil,
		"enable every collector in a category (repeatable): system, hardware, network, cloud, virtualization, security, software, users, linux, misc",
	)
	reg = registerCollectorFlags(cmd, enabled, disabled)

	return cmd
}

// flagSet captures collector names toggled on or off via CLI flags.
type flagSet struct {
	set map[string]bool
}

func newFlagSet() *flagSet {
	return &flagSet{set: map[string]bool{}}
}

func (f *flagSet) values() []string {
	out := make([]string, 0, len(f.set))
	for n := range f.set {
		out = append(out, n)
	}
	slices.Sort(out)

	return out
}

// registerCollectorFlags adds a --collector.X and a --no-collector.X flag for
// each built-in collector and each extension, and returns the registry of the
// collectors.
func registerCollectorFlags(
	cmd *cobra.Command,
	enabled *flagSet,
	disabled *flagSet,
) *catalog.Registry {
	reg := catalog.NewRegistry()
	names := reg.Names()
	slices.Sort(names)
	on := make([]bool, len(names))
	off := make([]bool, len(names))
	for i, n := range names {
		cmd.Flags().BoolVar(
			&on[i],
			"collector."+n,
			false,
			fmt.Sprintf("Enable the %s collector", n),
		)
		cmd.Flags().BoolVar(
			&off[i],
			"no-collector."+n,
			false,
			fmt.Sprintf("Disable the %s collector", n),
		)
	}

	cmd.PreRunE = func(
		_ *cobra.Command,
		_ []string,
	) error {
		for i, n := range names {
			if on[i] {
				enabled.set[n] = true
			}
			if off[i] {
				disabled.set[n] = true
			}
		}

		return nil
	}

	return reg
}

func runCollect(
	ctx context.Context,
	out io.Writer,
	enabled *flagSet,
	disabled *flagSet,
	categories []string,
	format string,
	pretty bool,
	flat bool,
	noDefaults bool,
	withTimings bool,
) error {
	switch format {
	case formatOhai, formatOCSF:
	default:
		return cli.Usage(fmt.Errorf("unknown format %q: must be ohai or ocsf", format))
	}
	if format == formatOCSF && flat {
		return cli.Usage(errors.New("--flat does not apply to --format ocsf"))
	}
	if format == formatOCSF && withTimings {
		return cli.Usage(errors.New("--with-timings does not apply to --format ocsf"))
	}
	for _, n := range enabled.values() {
		if disabled.set[n] {
			return cli.Usage(
				fmt.Errorf("--collector.%[1]s and --no-collector.%[1]s cannot both be set", n),
			)
		}
	}

	var opts []gohai.Option
	if !noDefaults {
		opts = append(opts, gohai.WithDefaults())
	}

	if names := enabled.values(); len(names) > 0 {
		opts = append(opts, gohai.WithEnabled(names...))
	}

	if names := disabled.values(); len(names) > 0 {
		opts = append(opts, gohai.WithDisabled(names...))
	}

	if len(categories) > 0 {
		cats := make([]collector.Category, len(categories))
		for i, c := range categories {
			cats[i] = collector.Category(c)
		}
		opts = append(opts, gohai.WithCategory(cats...))
	}

	if withTimings {
		opts = append(opts, gohai.WithTimings())
	}

	g, err := gohai.New(opts...)
	if err != nil {
		return fmt.Errorf("collect: %w", err)
	}

	facts, err := g.Collect(ctx)
	if err != nil {
		return fmt.Errorf("collect: %w", err)
	}

	if format == formatOCSF {
		return cli.WriteOCSF(out, facts, pretty)
	}

	return cli.WriteOutput(out, facts, pretty, flat)
}
