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
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/spec"
)

// generated is the first line of each page that WriteDocs writes.
const generated = "<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->"

// WriteDocs writes the reference pages of the CLI into dir, and removes
// each other file there: a page for each command, from the command tree, a
// page for each spec and its rules, from the declarations that spec get
// and validate read, and an index. go generate runs it through
// cmd/docgen, and just docs-gen-check fails when a page is stale.
func WriteDocs(
	dir string,
) error {
	pages := docPages(newRootCommand())
	if err := hostFS.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove %s: %w", dir, err)
	}
	if err := hostFS.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("make %s: %w", dir, err)
	}
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		p := hostFS.Join(dir, name)
		if err := hostFS.WriteFile(p, []byte(pages[name]), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", p, err)
		}
	}

	return nil
}

// specPage is a spec, its rules, and the commands that read them.
type specPage struct {
	file     string
	title    string
	spec     spec.Spec
	checks   spec.Checks
	commands []string
}

// specPages are the spec of each group that has one.
func specPages() []specPage {
	return []specPage{
		{
			file:     "spec-collector.md",
			title:    "The parts of a collector",
			spec:     spec.CollectorSpec(),
			checks:   spec.CollectorChecks(),
			commands: []string{"gohai collector spec get", "gohai collector validate"},
		},
		{
			file:     "spec-extension.md",
			title:    "The parts of an extension",
			spec:     spec.ExtensionSpec(),
			checks:   spec.ExtensionChecks(),
			commands: []string{"gohai extension spec get", "gohai extension validate"},
		},
	}
}

// docPages are the pages of the commands under root, of the specs, and the
// index, by file name.
func docPages(
	root *cobra.Command,
) map[string]string {
	pages := map[string]string{}
	var commands []*cobra.Command
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		commands = append(commands, c)
		pages[pageName(c)] = commandPage(c)
		for _, sub := range documented(c) {
			walk(sub)
		}
	}
	walk(root)
	for _, sp := range specPages() {
		pages[sp.file] = specPageText(sp)
	}
	pages["README.md"] = indexPage(commands)

	return pages
}

// documented are the subcommands of c that have a page: each one that a
// user can run, but help and completion, which cobra adds.
func documented(
	c *cobra.Command,
) []*cobra.Command {
	var out []*cobra.Command
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() && sub.Name() != "help" && sub.Name() != "completion" {
			out = append(out, sub)
		}
	}

	return out
}

// pageName is the file of the page of c, such as gohai_collector_list.md.
func pageName(
	c *cobra.Command,
) string {
	return strings.ReplaceAll(c.CommandPath(), " ", "_") + ".md"
}

// commandPage is the page of c: its Short, its Long as the terminal shows
// it, its usage, its examples, its flags, and its subcommands.
func commandPage(
	c *cobra.Command,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", c.CommandPath(), generated)
	fmt.Fprintf(&b, "%s.\n\n", md(strings.TrimSuffix(c.Short, ".")))
	if c.Long != "" {
		long := c.Long
		if !c.HasParent() {
			long += "\n\n" + cli.Contract
		}
		fmt.Fprintf(&b, "```text\n%s\n```\n\n", strings.TrimRight(long, "\n"))
	}
	fmt.Fprintf(&b, "## Usage\n\n```text\n%s\n```\n\n", usageLine(c))
	if c.Example != "" {
		fmt.Fprintf(&b, "## Examples\n\n```bash\n%s\n```\n\n", dedent(c.Example))
	}
	writeFlagTable(&b, "Flags", c.LocalFlags())
	writeFlagTable(&b, "Global flags", c.InheritedFlags())
	if subs := documented(c); len(subs) > 0 {
		b.WriteString("## Commands\n\n")
		for _, sub := range subs {
			fmt.Fprintf(&b, "- [%s](%s): %s.\n", sub.CommandPath(), pageName(sub),
				md(strings.TrimSuffix(sub.Short, ".")))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "[All the commands](README.md)\n")

	return b.String()
}

// usageLine is how to run c, as its help says it: its use line when it
// runs, and its path with a command when it has commands.
func usageLine(
	c *cobra.Command,
) string {
	var lines []string
	if cli.Runnable(c) {
		lines = append(lines, c.UseLine())
	}
	if c.HasAvailableSubCommands() {
		lines = append(lines, c.CommandPath()+" [command]")
	}

	return strings.Join(lines, "\n")
}

// dedent is an example with the indent of the help taken from each line.
func dedent(
	example string,
) string {
	lines := strings.Split(example, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, "  ")
	}

	return strings.Join(lines, "\n")
}

// writeFlagTable writes a table of the flags of fs under a heading, and
// nothing for no flag. The help flag, which each command has, is not in it.
func writeFlagTable(
	b *strings.Builder,
	heading string,
	fs *pflag.FlagSet,
) {
	var rows []string
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" {
			return
		}
		name := "`--" + f.Name + "`"
		if f.Shorthand != "" {
			name = "`-" + f.Shorthand + ", --" + f.Name + "`"
		}
		usage := f.Usage
		if _, ok := f.Annotations[cobra.BashCompOneRequiredFlag]; ok {
			usage += " (required)"
		}
		def := ""
		if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "[]" {
			def = "`" + f.DefValue + "`"
		}
		rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s |",
			name, f.Value.Type(), def, cell(usage)))
	})
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(
		b,
		"## %s\n\n| Flag | Type | Default | Description |\n| --- | --- | --- | --- |\n",
		heading,
	)
	b.WriteString(strings.Join(rows, "\n") + "\n\n")
}

// md is plain text as markdown: a < or a * of the text, such as of
// <vendor>.<name> or *collector.Of[T], is a character and not markup.
func md(
	s string,
) string {
	return strings.NewReplacer("<", `\<`, "*", `\*`).Replace(s)
}

// cell is plain text for a cell of a table, with each pipe escaped.
func cell(
	s string,
) string {
	return strings.ReplaceAll(md(s), "|", `\|`)
}

// specPageText is the page of a spec: each kind with its terms, then the
// rules that validate checks.
func specPageText(
	sp specPage,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", sp.title, generated)
	fmt.Fprintf(
		&b,
		"`%s` prints this spec, and `%s` checks its rules. Each part has how it is written, what it does, and when to use it.\n\n",
		sp.commands[0],
		sp.commands[1],
	)
	for _, sec := range sp.spec.Sections() {
		fmt.Fprintf(&b, "## %s\n\n", sec.Title)
		for _, t := range sec.Terms {
			fmt.Fprintf(&b, "### `%s`\n\n%s\n\nUse: %s\n\n", t.Name, md(t.Does), md(t.When))
		}
	}
	b.WriteString("## The rules\n\n| Rule | Requires | Fix |\n| --- | --- | --- |\n")
	for _, k := range sp.checks {
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", k.Rule, cell(k.Requires), cell(k.Fix))
	}
	b.WriteString("\n[All the commands](README.md)\n")

	return b.String()
}

// indexPage is the index of the pages: each command, then each spec.
func indexPage(
	commands []*cobra.Command,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# The gohai command line\n\n%s\n\n", generated)
	b.WriteString("Each page tells one command of gohai, or one spec, as the binary tells it. " +
		"`gohai help <command> --json` gives the same as data.\n\n## Commands\n\n")
	for _, c := range commands {
		fmt.Fprintf(&b, "- [%s](%s): %s.\n", c.CommandPath(), pageName(c),
			md(strings.TrimSuffix(c.Short, ".")))
	}
	b.WriteString("\n## Specs\n\n")
	for _, sp := range specPages() {
		fmt.Fprintf(&b, "- [%s](%s): from `%s`.\n", sp.title, sp.file, sp.commands[0])
	}

	return b.String()
}
