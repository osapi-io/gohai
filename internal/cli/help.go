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

package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/template"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// usageTemplate is cobra's default usage template, with the headings, the
// names of commands and flags, and the closing hint styled. Without color it
// prints the same text as cobra's, so a program that reads help keeps
// working.
const usageTemplate = `{{define "usage"}}{{heading "Usage:"}}{{if runnable .}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

{{heading "Aliases:"}}
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

{{heading "Examples:"}}
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

{{heading "Available Commands:"}}{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{name (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{heading .Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{name (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

{{heading "Additional Commands:"}}{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{name (rpad .Name .NamePadding)}} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{heading "Flags:"}}
{{flags (usages .LocalFlags | trimTrailingWhitespaces)}}{{end}}{{if .HasAvailableInheritedFlags}}

{{heading "Global Flags:"}}
{{flags (usages .InheritedFlags | trimTrailingWhitespaces)}}{{end}}{{if .HasHelpSubCommands}}

{{heading "Additional help topics:"}}{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{name (rpad .CommandPath .CommandPathPadding)}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

{{mute (printf "Use \"%s [command] --help\" for more information about a command." .CommandPath)}}{{end}}
{{end}}`

// helpTemplate is cobra's default help template, but it prints Short and
// then Long, because Long continues Short, as osapi does. The section
// titles of Long, such as "Output formats:", are styled as headings, and
// the usage is usageTemplate's.
const helpTemplate = `{{with .Short}}{{sentence .}}

{{end}}{{with .Long}}{{sections (trimTrailingWhitespaces .)}}

{{end}}{{if or (runnable .) .HasSubCommands}}{{template "usage" .}}{{end}}`

// helpTemplates is the usage and help templates that Help parses.
var helpTemplates = usageTemplate + helpTemplate

// ApplyHelp styles the help of root and of each command under it, and adds a
// pointer to the help after an unknown flag. The colors follow the writer of
// the command, so help that goes to a pipe is plain. With --json, help is
// the command as JSON, for an agent to read, with version in it.
func ApplyHelp(
	root *cobra.Command,
	version string,
) {
	root.SetHelpFunc(func(
		c *cobra.Command,
		_ []string,
	) {
		if WantsJSON(c) {
			// The document is structs and strings, so it always marshals.
			//nolint:errcheck // the document is structs and strings
			out, _ := HelpJSON(c, version)
			_, _ = fmt.Fprintln(c.OutOrStdout(), string(out))

			return
		}
		if err := Help(c.OutOrStdout(), c); err != nil {
			c.PrintErrln(err)
		}
	})
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &usageError{err: err}
	})
}

// Help writes the help of c to w, styled for w. cobra renders usage into a
// buffer of its own, which takes no color, so Help renders both templates
// itself, with the functions of cobra's templates that they use.
func Help(
	w io.Writer,
	c *cobra.Command,
) error {
	t := template.New("help").Funcs(template.FuncMap{
		"heading":  func(s string) string { return Heading(w, s) },
		"name":     func(s string) string { return Name(w, s) },
		"mute":     func(s string) string { return Mute(w, s) },
		"flags":    func(s string) string { return Flags(w, s) },
		"sections": func(s string) string { return Sections(w, s) },
		"usages":   Usages,
		"runnable": Runnable,
		"sentence": sentence,
		"rpad": func(s string, n int) string {
			return fmt.Sprintf("%-*s", n, s)
		},
		"trimTrailingWhitespaces": func(s string) string {
			return strings.TrimRightFunc(s, unicode.IsSpace)
		},
	})
	t, err := t.Parse(helpTemplates)
	if err != nil {
		return fmt.Errorf("parse help: %w", err)
	}

	if err := t.Execute(w, c); err != nil {
		return fmt.Errorf("write help: %w", err)
	}

	return nil
}

// sentence is a Short as one sentence, with one period at its end.
func sentence(
	s string,
) string {
	return strings.TrimSuffix(s, ".") + "."
}

// Flags styles the flag usages that pflag writes: each flag name as a name,
// and each default as secondary text. The padding is pflag's, and the escapes
// take no width, so the columns stay aligned.
func Flags(
	w io.Writer,
	usages string,
) string {
	if !isTTY(w) {
		return usages
	}

	lines := strings.Split(usages, "\n")
	for i, l := range lines {
		lines[i] = flagLine(w, l)
	}

	return strings.Join(lines, "\n")
}

// flagLine styles one line of flag usages, such as "  -p, --pretty   pretty
// output (default true)". A line that does not start with a flag, such as
// the rest of a long usage, stays as it is.
func flagLine(
	w io.Writer,
	l string,
) string {
	body := strings.TrimLeft(l, " ")
	indent := l[:len(l)-len(body)]

	short := ""
	if len(body) > 4 && body[0] == '-' && body[1] != '-' && body[2:4] == ", " {
		short, body = Name(w, body[:2])+", ", body[4:]
	}
	if !strings.HasPrefix(body, "--") {
		return l
	}

	end := strings.IndexAny(body, " =[")
	if end < 0 {
		end = len(body)
	}
	long, rest := body[:end], body[end:]

	if d := strings.LastIndex(rest, "(default "); d >= 0 && strings.HasSuffix(rest, ")") {
		rest = rest[:d] + Mute(w, rest[d:])
	}

	return indent + short + Name(w, long) + rest
}

// Sections styles the section titles of a command's description, such as
// "Examples:" or "Output formats:", as headings.
func Sections(
	w io.Writer,
	s string,
) string {
	if !isTTY(w) {
		return s
	}

	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if sectionTitle(l) {
			lines[i] = Heading(w, l)
		}
	}

	return strings.Join(lines, "\n")
}

// sectionTitle is whether l is a line that starts a section: a capital
// letter, then letters and spaces, then a colon that ends the line.
func sectionTitle(
	l string,
) bool {
	title, ok := strings.CutSuffix(l, ":")
	if !ok || title == "" || title[0] < 'A' || title[0] > 'Z' {
		return false
	}

	return strings.IndexFunc(title, func(r rune) bool {
		return !unicode.IsLetter(r) && r != ' '
	}) < 0
}

// usageError is an error in how the command was run, such as an unknown
// flag. Its message is followed by a pointer to the help, and the process
// exits 2.
type usageError struct {
	err error
}

func (e *usageError) Error() string { return e.err.Error() }

func (e *usageError) Unwrap() error { return e.err }

// Usage marks err as an error in how the command was run, such as a value
// of a flag that the command does not take. The process exits 2.
func Usage(
	err error,
) error {
	return &usageError{err: err}
}

// usagePrefixes start the errors that cobra returns, as plain errors, for a
// bad invocation. The prefix is the only way to tell them apart.
var usagePrefixes = []string{
	"unknown command",
	"unknown flag",
	"unknown shorthand flag",
	"required flag",
	"accepts ",
	"requires ",
	"invalid argument",
	"flag needs an argument",
	"if any flags in the group",
}

// isUsageError is whether err is an error in how the command was run.
func isUsageError(
	err error,
) bool {
	var ue *usageError
	if errors.As(err, &ue) {
		return true
	}
	for _, p := range usagePrefixes {
		if strings.HasPrefix(err.Error(), p) {
			return true
		}
	}

	return false
}

// ExitCode is the exit code of the process for err: 0 for no error, 2 for an
// error in how the command was run, and 1 for each other error.
func ExitCode(
	err error,
) int {
	switch {
	case err == nil:
		return ExitOK
	case isUsageError(err):
		return ExitUsage
	default:
		return ExitError
	}
}

// reportedError is the error of a command whose output already says what
// failed, such as a validate that found a problem.
type reportedError struct {
	msg string
}

func (e reportedError) Error() string { return e.msg }

// Reported is an error that PrintError does not write, because the output of
// the command already says what failed. The process exits 1. A program that
// mounts the command, and does not know the error, writes msg.
func Reported(
	msg string,
) error {
	return reportedError{msg: msg}
}

// PrintError writes err to w as "error: <message>", with "error:" in the
// error color. An error in how the command c was run is followed by a
// pointer to its help, as secondary text. With asJSON, it writes the JSON
// error document instead. It writes nothing for an error of Reported.
func PrintError(
	w io.Writer,
	c *cobra.Command,
	err error,
	asJSON bool,
) {
	var reported reportedError
	if errors.As(err, &reported) {
		return
	}
	if asJSON {
		reason := ReasonError
		if isUsageError(err) {
			reason = ReasonUsage
		}
		WriteErrorJSON(w, ErrorDocument{Error: err.Error(), Reason: reason})

		return
	}
	_, _ = fmt.Fprintf(w, "%s %v\n", Err(w, "error:"), err)
	if c != nil && isUsageError(err) {
		_, _ = fmt.Fprintln(w, Mute(w, fmt.Sprintf("Run '%s --help' for usage.", c.CommandPath())))
	}
}

// Usages is the help of each flag in fs, with each required flag marked
// (required). Thus a flag says that it is required in one place, the
// MarkFlagRequired of its command, and not in its own words.
func Usages(
	fs *pflag.FlagSet,
) string {
	fs.VisitAll(func(f *pflag.Flag) {
		if isRequired(f) && !strings.Contains(f.Usage, "(required)") {
			f.Usage += " (required)"
		}
	})

	return fs.FlagUsages()
}

// groupAnnotation marks a command that GuardGroups gave a run function only
// to refuse a word that it does not know. It is still a group: help and
// help --json say so.
const groupAnnotation = "gohai.group"

// Runnable is whether c does something of its own, and does not only group
// others.
func Runnable(
	c *cobra.Command,
) bool {
	return c.Runnable() && c.Annotations[groupAnnotation] == ""
}

// GuardGroups makes each command that only groups others refuse a word that
// it does not know. cobra checks for an unknown subcommand only at the root.
// Below it, a group given one prints its help and exits 0, so a typo such as
// gohai collector lst looks like success. A group with no word still prints
// its help. Call it after each command is added.
func GuardGroups(
	root *cobra.Command,
) {
	for _, c := range root.Commands() {
		GuardGroups(c)
	}
	if root.Runnable() || !root.HasSubCommands() || !root.HasParent() {
		return
	}
	if root.Annotations == nil {
		root.Annotations = map[string]string{}
	}
	root.Annotations[groupAnnotation] = "true"
	root.Args = cobra.ArbitraryArgs
	root.RunE = func(c *cobra.Command, args []string) error {
		if len(args) > 0 {
			return &usageError{
				err: fmt.Errorf("unknown command %q for %q", args[0], c.CommandPath()),
			}
		}

		return c.Help()
	}
}
