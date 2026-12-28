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
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/skills"
)

// skillsFS is the skills of the binary, which a test replaces.
var skillsFS = skills.Embedded

func newSkillCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Show and install the agent skills that this binary has",
		Long: `The skills teach an agent to read facts with gohai, and to write an
extension. Each skill sends the agent to the commands of this binary, such as
gohai extension spec get, so what it reads agrees with the gohai that it runs.`,
	}
	cmd.AddCommand(newSkillListCommand(), newSkillGetCommand(), newSkillInstallCommand())

	return cmd
}

func newSkillListCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   verbList,
		Short: "List the skills that this binary has",
		Long: `Each skill of the binary, and its reference files. gohai skill get
--name <name> prints one, and gohai skill install writes them into a
repository.`,
		Example:      "  gohai skill list\n  gohai skill list --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			all, err := skills.Catalog(skillsFS())
			if err != nil {
				return err
			}
			out := c.OutOrStdout()
			if cli.WantsJSON(c) {
				return writeJSON(out, list[skills.Skill]{Items: all})
			}
			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(w, "NAME\tREFERENCES")
			for _, sk := range all {
				_, _ = fmt.Fprintf(w, "%s\t%s\n", sk.Name, orNone(sk.References))
			}

			return w.Flush()
		},
	}

	return cmd
}

// skillFile is a file of a skill, as gohai skill get --json prints it.
type skillFile struct {
	Name      string `json:"name"`
	Reference string `json:"reference,omitempty"`
	Content   string `json:"content"`
}

func newSkillGetCommand() *cobra.Command {
	var (
		name      string
		reference string
	)
	cmd := &cobra.Command{
		Use:   verbGet,
		Short: "Print a skill, or one of its reference files",
		Long:  "It prints the file as it is. --json has the name, the reference and the content.",
		Example: "  gohai skill get --name gohai-extension\n" +
			"  gohai skill get --name gohai-extension --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			data, err := skills.Read(skillsFS(), name, reference)
			if err != nil {
				return fmt.Errorf("%w: gohai skill list shows the skills", err)
			}
			if cli.WantsJSON(c) {
				return writeJSON(
					c.OutOrStdout(),
					skillFile{Name: name, Reference: reference, Content: string(data)},
				)
			}
			_, err = c.OutOrStdout().Write(data)

			return err
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "The skill, from gohai skill list")
	//nolint:errcheck // the flag is declared above
	_ = cmd.MarkFlagRequired("name")
	cmd.Flags().
		StringVar(&reference, "reference", "", "A reference file of the skill, relative to its directory")

	return cmd
}

// installed is what gohai skill install --json prints.
type installed struct {
	Version string          `json:"version"`
	Tools   []string        `json:"tools"`
	Check   bool            `json:"check"`
	Changed int             `json:"changed"`
	Files   []skills.Result `json:"files"`
	Next    []step          `json:"next"`
}

// installNext are the steps after gohai skill install of tools into root:
// after an install, commit the files and check them in CI; after a check
// that found a file that is not current, install. A check that found none
// has no step.
func installNext(
	root string,
	tools []string,
	check bool,
	changed int,
) []step {
	command := "gohai skill install"
	if root != "." {
		command += " --path " + root
	}
	command += " --tool " + strings.Join(tools, ",")
	switch {
	case check && changed > 0:
		return []step{{Step: command}}
	case check:
		return []step{}
	default:
		return []step{
			{Step: "commit the files that changed"},
			{Step: command + " --check, in CI after each change of the version of gohai"},
		}
	}
}

func newSkillInstallCommand() *cobra.Command {
	var (
		root  string
		tools []string
		check bool
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install the skills of this binary into a repository",
		Long: `It writes the skills of this binary for each --tool, and the gohai section
of AGENTS.md, which names the commands and the skills. For claude, it also
writes a section in CLAUDE.md that imports AGENTS.md, unless CLAUDE.md
already imports it. It does not change the text outside the gohai sections.

Run it again after you upgrade gohai. It writes the skills again to agree with
the binary. In the directory of each skill that it writes, it removes the files
that this binary does not have. A skill that an older gohai installed with a
different name stays: remove its directory by hand. In a module that has gohai
as a tool, run it as go tool gohai skill install, so the skills agree with the
gohai of go.mod.

With --check, it changes no file. It lists each file that is not current, and
exits 1 when there is one: run it in CI after a change of the version of gohai.

It prints each file and its status, then the steps to run next. --json has
the same as one object.`,
		Example: "  gohai skill install\n" +
			"  gohai skill install --tool claude --tool codex\n" +
			"  gohai skill install --path ./repo --json\n" +
			"  go tool gohai skill install --tool claude --tool codex --check",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			if len(tools) == 0 {
				tools = []string{"claude"}
			}
			chosen := make([]skills.Tool, 0, len(tools))
			for _, t := range tools {
				tool, ok := skills.Tools[t]
				if !ok {
					return cli.Usage(fmt.Errorf(
						"--tool %q: want one of %s",
						t,
						strings.Join(skills.ToolNames(), ", "),
					))
				}
				chosen = append(chosen, tool)
			}
			version := gohaiVersionFn()
			if version == "" {
				version = "development build"
			}
			results, err := skills.Install(hostFS, root, chosen, skillsFS(), check)
			if err != nil {
				return fmt.Errorf("install: %w", err)
			}
			in := installed{
				Version: version,
				Tools:   tools,
				Check:   check,
				Changed: changed(results),
				Files:   results,
			}
			in.Next = installNext(root, tools, check, in.Changed)
			if err := writeInstalled(c.OutOrStdout(), in, cli.WantsJSON(c)); err != nil {
				return err
			}
			if check && in.Changed > 0 {
				return fmt.Errorf(
					"%d files do not agree with gohai %s: run gohai skill install",
					in.Changed,
					version,
				)
			}

			return nil
		},
	}
	cmd.Flags().StringVar(&root, "path", ".", "The repository to install into")
	cmd.Flags().StringSliceVar(
		&tools,
		"tool",
		nil,
		"The agent tool to install for: "+strings.Join(skills.ToolNames(), ", ")+
			" (repeatable; default claude)",
	)
	cmd.Flags().BoolVar(
		&check,
		"check",
		false,
		"Change no file: list each file that is not current, and exit 1 when there is one",
	)

	return cmd
}

// changed is the number of results that are not Unchanged.
func changed(
	results []skills.Result,
) int {
	n := 0
	for _, r := range results {
		if r.Status != skills.Unchanged {
			n++
		}
	}

	return n
}

func writeInstalled(
	out io.Writer,
	in installed,
	asJSON bool,
) error {
	if asJSON {
		return writeJSON(out, in)
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	verb := "changed"
	if in.Check {
		verb = "not current"
	}
	_, _ = fmt.Fprintf(w, "gohai %s: %d files %s\n\n", in.Version, in.Changed, verb)
	_, _ = fmt.Fprintln(w, "FILE\tSTATUS")
	for _, r := range in.Files {
		_, _ = fmt.Fprintf(w, "%s\t%s\n", r.Path, r.Status)
	}
	if len(in.Next) > 0 {
		_, _ = fmt.Fprintln(w, "\nNext:")
		for _, st := range in.Next {
			_, _ = fmt.Fprintf(w, "  %s\n", st.Step)
		}
	}

	return w.Flush()
}
