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
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/spec"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// errProblems is the error of validate when a collector breaks a rule. The
// output of validate says which, so gohai writes nothing more for it.
var errProblems = cli.Reported("a collector breaks a rule")

// collectorsFn is catalog.Specs, which a test replaces.
var collectorsFn = catalog.Specs

// NewCollectorCommand returns the gohai collector command, with its list,
// get, spec get and validate subcommands, which describe and check the
// collectors in the binary. path is the command path that the command is
// mounted at, such as "gohai collector", and its examples and hints name
// that path. It is exported so that a program that embeds gohai, such as
// osapi, mounts the same commands (osapi agent collector) and prints the
// same output. The root that mounts it declares the persistent bool flag
// json (-j): the commands read it, and declare no json flag of their own,
// so a command that runs with no such root fails with unknown flag --json.
func NewCollectorCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "collector",
		Short: "List, describe and validate the collectors this binary has",
		Long: `A collector reads one kind of fact from a host, such as its services.
These commands read the collectors in the binary, so what they print
always agrees with the build that you run.`,
	}
	spec := &cobra.Command{
		Use:   "spec",
		Short: "Print the parts of a collector",
		Long: `The spec is each part of a built-in collector: its methods, and how gohai
builds and lists it. Read it before you write a collector, then check the
collector with ` + path + ` validate.`,
	}
	spec.AddCommand(newCollectorSpecGetCommand(path))
	cmd.AddCommand(
		newCollectorListCommand(path),
		newCollectorGetCommand(path),
		spec,
		newCollectorValidateCommand(path),
	)

	return cmd
}

func newCollectorListCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verbList,
		Short: "List the collectors: category, whether it runs by default, dependencies",
		Long: `Each collector of the binary: its category, whether it runs with no
--collector flag, and the collectors that run before it. ` + path + ` get
--name <name> shows one in full.`,
		Example: "  " + path + " list" + "\n" +
			"  " + path + " list --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			specs, err := collectorsFn()
			if err != nil {
				return fmt.Errorf("list the collectors: %w", err)
			}

			return writeCollectorList(c.OutOrStdout(), specs, cli.WantsJSON(c))
		},
	}

	return cmd
}

func newCollectorGetCommand(
	path string,
) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   verbGet,
		Short: "Show a collector: its constructor, its fields, and what it reads on each platform",
		Long: `The reads are what the collector reads on an empty host of each platform:
the files that it opens or looks at, and the commands that it runs. With
content, it also reads under these paths. A fake host of a test gives each
one, and a fact that no collector reads is a change to gohai first.`,
		Example: "  " + path + " get --name services" + "\n" +
			"  " + path + " get --name services --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			specs, err := collectorsFn()
			if err != nil {
				return fmt.Errorf("get the collector: %w", err)
			}
			i := slices.IndexFunc(specs, func(c catalog.Spec) bool {
				return c.Name == name
			})
			if i < 0 {
				return fmt.Errorf("no collector named %q: %s list shows them", name, path)
			}

			return writeCollector(c.OutOrStdout(), specs[i], cli.WantsJSON(c))
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "The collector, from "+path+" list")
	//nolint:errcheck // the flag is declared above
	_ = cmd.MarkFlagRequired("name")

	return cmd
}

func newCollectorSpecGetCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verbGet,
		Short: "Print each part of a collector, what it does and when to use it",
		Long: `Each part, by kind: how it is written, what it does, and when to use it.
The last kind is what gohai does not support yet: stop there, and tell the
person. --json has the kinds, each with its terms.`,
		Example: "  " + path + " spec get" + "\n" +
			"  " + path + " spec get --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			return writeSpec(c.OutOrStdout(), spec.CollectorSpec(), cli.WantsJSON(c))
		},
	}

	return cmd
}

func newCollectorValidateCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verbValidate,
		Short: "Check every collector against the rules, and print the fix of each problem",
		Long: "It exits 1 when a collector breaks a rule.\n\nThe rules:\n\n" + spec.CollectorChecks().
			Help(),
		Example: "  " + path + " validate" + "\n" +
			"  " + path + " validate --json",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			specs, err := collectorsFn()
			if err != nil {
				return fmt.Errorf("validate the collectors: %w", err)
			}

			return writeProblems(
				c.OutOrStdout(),
				len(specs),
				spec.Problems(specs),
				cli.WantsJSON(c),
			)
		},
	}

	return cmd
}

// list is what a list command prints with --json.
type list[T any] struct {
	Items []T `json:"items"`
}

// kinds is what a spec get command prints with --json: each kind of part,
// with its parts.
type kinds struct {
	Kinds []spec.Section `json:"kinds"`
}

// collectorValidation is what gohai collector validate prints with --json:
// the number of collectors that it checked, whether each passes, each
// problem, and the fix of each rule that one breaks.
type collectorValidation struct {
	Collectors int               `json:"collectors"`
	Valid      bool              `json:"valid"`
	Problems   []spec.Problem    `json:"problems,omitempty"`
	Fixes      map[string]string `json:"fixes,omitempty"`
}

// fixes is the fix of each rule of problems, by the rule, or nil for no
// problem.
func fixes[P any](
	problems []P,
	ruleFix func(P) (string, string),
) map[string]string {
	if len(problems) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, p := range problems {
		rule, fix := ruleFix(p)
		out[rule] = fix
	}

	return out
}

// writeJSON writes v as indented JSON.
func writeJSON(
	out io.Writer,
	v any,
) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")

	return enc.Encode(v)
}

func writeCollectorList(
	out io.Writer,
	specs []catalog.Spec,
	asJSON bool,
) error {
	if asJSON {
		return writeJSON(out, list[catalog.Spec]{Items: specs})
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tCATEGORY\tDEFAULT\tDEPENDS ON")
	for _, c := range specs {
		def := "no"
		if c.DefaultEnabled {
			def = "yes"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", c.Name, c.Category, def, orNone(c.Dependencies))
	}

	return w.Flush()
}

func writeCollector(
	out io.Writer,
	c catalog.Spec,
	asJSON bool,
) error {
	if asJSON {
		return writeJSON(out, c)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Collector:    %s\n", c.Name)
	fmt.Fprintf(&b, "Category:     %s\n", c.Category)
	fmt.Fprintf(&b, "Default:      %t\n", c.DefaultEnabled)
	fmt.Fprintf(&b, "Depends on:   %s\n", orNone(c.Dependencies))
	fmt.Fprintf(&b, "Package:      %s\n", c.Package)
	fmt.Fprintf(&b, "Constructor:  %s\n", c.Constructor)
	if c.Network != "" {
		fmt.Fprintf(&b, "Network:      %s\n", c.Network)
	}
	writePrivilege(&b, c.Privilege)
	fmt.Fprintf(&b, "\nFields (%d):\n", len(c.Fields))
	for _, f := range c.Fields {
		fmt.Fprintf(&b, "  %s  %s", f.Name, f.Type)
		if f.Doc != "" {
			fmt.Fprintf(&b, "  %s", f.Doc)
		}
		b.WriteString("\n")
	}
	for _, r := range c.Reads {
		fmt.Fprintf(&b, "\nReads on %s:\n", r.Platform)
		if len(r.Files)+len(r.Commands) == 0 {
			b.WriteString("  nothing\n")
		}
		for _, f := range r.Files {
			fmt.Fprintf(&b, "  file     %s\n", f)
		}
		for _, cmd := range r.Commands {
			fmt.Fprintf(&b, "  command  %s\n", cmd)
		}
	}
	_, err := io.WriteString(out, b.String())

	return err
}

// writeSpec writes the sections of sp: a title for each kind, then each
// term, what it does and when to use it. JSON is the kinds, each with its
// terms.
func writeSpec(
	out io.Writer,
	sp spec.Spec,
	asJSON bool,
) error {
	if asJSON {
		return writeJSON(out, kinds{Kinds: sp.Sections()})
	}
	var b strings.Builder
	for _, sec := range sp.Sections() {
		fmt.Fprintf(&b, "%s\n\n", sec.Title)
		for _, t := range sec.Terms {
			fmt.Fprintf(&b, "  %s\n    %s\n    Use: %s\n\n", t.Name, t.Does, t.When)
		}
	}
	_, err := io.WriteString(out, b.String())

	return err
}

func writeProblems(
	out io.Writer,
	collectors int,
	problems []spec.Problem,
	asJSON bool,
) error {
	if asJSON {
		if err := writeJSON(out, collectorValidation{
			Collectors: collectors,
			Valid:      len(problems) == 0,
			Problems:   problems,
			Fixes: fixes(problems, func(p spec.Problem) (string, string) {
				return p.Rule, p.Fix
			}),
		}); err != nil {
			return err
		}
	} else {
		if len(problems) == 0 {
			_, _ = fmt.Fprintln(out, "Every collector passes each rule.")

			return nil
		}
		for _, p := range problems {
			_, _ = fmt.Fprintf(out, "%s [%s]: %s Fix: %s\n", p.Collector, p.Rule, p.Message, p.Fix)
		}
	}
	if len(problems) > 0 {
		return errProblems
	}

	return nil
}

// orNone is list joined, or none.
func orNone(
	list []string,
) string {
	if len(list) == 0 {
		return "none"
	}

	return strings.Join(list, ", ")
}

// writePrivilege writes what a collector reads that only root can read,
// and what a run that is not root gives.
func writePrivilege(
	b *strings.Builder,
	p collector.Privilege,
) {
	if p.None {
		b.WriteString("Privilege:    none\n")

		return
	}
	fmt.Fprintf(b, "Privilege:    %s\n", p.Needs)
	fmt.Fprintf(b, "Without it:   %s (status %s)\n", p.Without, p.Status)
}
