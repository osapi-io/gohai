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
)

// usageTemplate is cobra's default usage template, with the headings, the
// names of commands and flags, and the closing hint styled. Without color it
// prints the same text as cobra's, so a program that reads help keeps
// working.
const usageTemplate = `{{define "usage"}}{{heading "Usage:"}}{{if .Runnable}}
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
{{flags (.LocalFlags.FlagUsages | trimTrailingWhitespaces)}}{{end}}{{if .HasAvailableInheritedFlags}}

{{heading "Global Flags:"}}
{{flags (.InheritedFlags.FlagUsages | trimTrailingWhitespaces)}}{{end}}{{if .HasHelpSubCommands}}

{{heading "Additional help topics:"}}{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{name (rpad .CommandPath .CommandPathPadding)}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

{{mute (printf "Use \"%s [command] --help\" for more information about a command." .CommandPath)}}{{end}}
{{end}}`

// helpTemplate is cobra's default help template, with the section titles of
// the description, such as "Examples:", styled as headings, and the usage of
// usageTemplate.
const helpTemplate = `{{with (or .Long .Short)}}{{sections (trimTrailingWhitespaces .)}}

{{end}}{{if or .Runnable .HasSubCommands}}{{template "usage" .}}{{end}}`

// helpTemplates is the usage and help templates that Help parses.
var helpTemplates = usageTemplate + helpTemplate

// ApplyHelp styles the help of root and of each command under it, and adds a
// pointer to the help after an unknown flag. The colors follow the writer of
// the command, so help that goes to a pipe is plain.
func ApplyHelp(
	root *cobra.Command,
) {
	root.SetHelpFunc(func(
		c *cobra.Command,
		_ []string,
	) {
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
// flag. Its message is followed by a pointer to the help.
type usageError struct {
	err error
}

func (e *usageError) Error() string { return e.err.Error() }

func (e *usageError) Unwrap() error { return e.err }

// usagePrefixes start the errors that cobra returns, as plain errors, for an
// unknown command or the wrong number of arguments.
var usagePrefixes = []string{
	"unknown command ",
	"accepts ",
	"requires at least ",
	"requires at most ",
	"invalid argument ",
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

// PrintError writes err to w as "error: <message>", with "error:" in the
// error color. An error in how the command c was run is followed by a
// pointer to its help, as secondary text.
func PrintError(
	w io.Writer,
	c *cobra.Command,
	err error,
) {
	_, _ = fmt.Fprintf(w, "%s %v\n", Err(w, "error:"), err)
	if c != nil && isUsageError(err) {
		_, _ = fmt.Fprintln(w, Mute(w, fmt.Sprintf("Run '%s --help' for usage.", c.CommandPath())))
	}
}
