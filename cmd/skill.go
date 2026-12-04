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
	var asJSON bool
	cmd := &cobra.Command{
		Use:          "list",
		Short:        "List the skills that this binary has",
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
			if asJSON {
				return writeJSON(out, all)
			}
			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(w, "NAME\tREFERENCES")
			for _, sk := range all {
				_, _ = fmt.Fprintf(w, "%s\t%s\n", sk.Name, orNone(sk.References))
			}

			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print JSON")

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
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Print a skill, or one of its reference files",
		Long:  "It prints the file as it is. --json has the name, the reference and the content.",
		Example: "  gohai skill get --name write-an-extension\n" +
			"  gohai skill get --name write-an-extension --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			if name == "" {
				return fmt.Errorf("--name is required: gohai skill list shows the skills")
			}
			data, err := skills.Read(skillsFS(), name, reference)
			if err != nil {
				return fmt.Errorf("%w: gohai skill list shows the skills", err)
			}
			if asJSON {
				return writeJSON(
					c.OutOrStdout(),
					skillFile{Name: name, Reference: reference, Content: string(data)},
				)
			}
			_, err = c.OutOrStdout().Write(data)

			return err
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "The skill, from gohai skill list (required)")
	cmd.Flags().
		StringVar(&reference, "reference", "", "A reference file of the skill, relative to its directory")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print JSON")

	return cmd
}

// installed is what gohai skill install --json prints.
type installed struct {
	Version string          `json:"version"`
	Tools   []string        `json:"tools"`
	Changed int             `json:"changed"`
	Files   []skills.Result `json:"files"`
}

func newSkillInstallCommand() *cobra.Command {
	var (
		root   string
		tools  []string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install the skills of this binary into a repository",
		Long: `It writes the skills of this binary for each --tool, and a short section,
with the names of the skills, in the instructions file of that tool:
CLAUDE.md or AGENTS.md. It does not change the text outside the gohai section.

Run it again after you upgrade gohai. It writes the skills again to agree with
the binary, and removes the files that an older gohai installed.`,
		Example: "  gohai skill install\n" +
			"  gohai skill install --tool claude --tool codex\n" +
			"  gohai skill install --path ./repo --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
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
					return fmt.Errorf(
						"--tool %q: want one of %s",
						t,
						strings.Join(skills.ToolNames(), ", "),
					)
				}
				chosen = append(chosen, tool)
			}
			version := gohaiVersionFn()
			if version == "" {
				version = "development build"
			}
			results, err := skills.Install(hostFS, root, chosen, skillsFS(), version)
			if err != nil {
				return fmt.Errorf("install: %w", err)
			}

			return writeInstalled(c.OutOrStdout(), installed{
				Version: version,
				Tools:   tools,
				Changed: changed(results),
				Files:   results,
			}, asJSON)
		},
	}
	cmd.Flags().StringVar(&root, "path", ".", "The repository to install into")
	cmd.Flags().StringArrayVar(
		&tools,
		"tool",
		nil,
		"The agent tool to install for: "+strings.Join(skills.ToolNames(), ", ")+
			" (repeatable; default claude)",
	)
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print JSON")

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
	_, _ = fmt.Fprintf(w, "gohai %s: %d files changed\n\n", in.Version, in.Changed)
	_, _ = fmt.Fprintln(w, "FILE\tSTATUS")
	for _, r := range in.Files {
		_, _ = fmt.Fprintf(w, "%s\t%s\n", r.Path, r.Status)
	}

	return w.Flush()
}
