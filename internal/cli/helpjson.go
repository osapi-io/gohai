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
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// rootContract is the part of the CLI that an agent needs before it runs a
// command: how a command reports an error, and what the exit codes are. The
// JSON help of the root has it. It is the contract of osapi, word for word.
const rootContract = `With --json, a command that fails writes its error to stderr as one JSON
document:

    {"error": "<message>", "reason": "<reason>"}

Match on "reason"; the message can change between releases.

Exit codes, shared by every command:

    0    success
    1    error
    2    usage error: unknown command or flag, or a missing required flag`

// The reasons of the JSON error document: why a command failed, as a word
// that a program matches on. The message can change between releases.
const (
	// ReasonUsage is a bad invocation: an unknown command or flag, or a
	// missing required flag. The process exits 2.
	ReasonUsage = "usage_error"
	// ReasonError is each other failure.
	ReasonError = "error"
)

// The exit codes of each command.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// ErrorDocument is the JSON document that a command that fails writes to
// stderr with --json.
type ErrorDocument struct {
	Error  string `json:"error"`
	Reason string `json:"reason"`
}

// HelpCommand is one command in the JSON help. The subcommands have only
// their name and description, so an agent asks for the one that it needs
// next, and does not read the whole tree at once.
type HelpCommand struct {
	Name        string           `json:"name"`
	Path        string           `json:"path"`
	Aliases     []string         `json:"aliases"`
	Description string           `json:"description"`
	Long        string           `json:"long,omitempty"`
	Usage       string           `json:"usage"`
	Example     string           `json:"example,omitempty"`
	Runnable    bool             `json:"runnable"`
	Flags       []HelpFlag       `json:"flags"`
	Subcommands []HelpSubcommand `json:"subcommands"`
}

// HelpFlag is one flag of a command, local or inherited.
type HelpFlag struct {
	Name      string `json:"name"`
	Shorthand string `json:"shorthand,omitempty"`
	Type      string `json:"type"`
	Default   string `json:"default,omitempty"`
	Usage     string `json:"usage"`
	Required  bool   `json:"required"`
	Inherited bool   `json:"inherited"`
}

// HelpSubcommand names a subcommand, and does not describe it in full.
type HelpSubcommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// HelpDocument is what gohai help <command> --json prints.
type HelpDocument struct {
	Version string      `json:"version"`
	Command HelpCommand `json:"command"`
}

// HelpJSON describes c as JSON: its flags, which of them are required, and
// its subcommands. For the root, the long description is the contract of
// the errors and the exit codes that each command shares.
func HelpJSON(
	c *cobra.Command,
	version string,
) ([]byte, error) {
	doc := HelpDocument{
		Version: version,
		Command: HelpCommand{
			Name:        c.Name(),
			Path:        c.CommandPath(),
			Aliases:     append([]string{}, c.Aliases...),
			Description: c.Short,
			Long:        c.Long,
			Usage:       c.UseLine(),
			Example:     c.Example,
			Runnable:    runnable(c),
			Flags:       []HelpFlag{},
			Subcommands: []HelpSubcommand{},
		},
	}
	if !c.HasParent() {
		doc.Command.Long = rootContract
	}

	required := map[string]bool{}
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		required[f.Name] = isRequired(f)
	})
	add := func(inherited bool) func(*pflag.Flag) {
		return func(f *pflag.Flag) {
			if f.Hidden {
				return
			}
			doc.Command.Flags = append(doc.Command.Flags, HelpFlag{
				Name:      f.Name,
				Shorthand: f.Shorthand,
				Type:      f.Value.Type(),
				Default:   f.DefValue,
				Usage:     f.Usage,
				Required:  required[f.Name],
				Inherited: inherited,
			})
		}
	}
	c.LocalFlags().VisitAll(add(false))
	c.InheritedFlags().VisitAll(add(true))

	for _, sub := range c.Commands() {
		if !sub.IsAvailableCommand() {
			continue
		}
		doc.Command.Subcommands = append(doc.Command.Subcommands, HelpSubcommand{
			Name:        sub.Name(),
			Description: sub.Short,
		})
	}
	sort.Slice(doc.Command.Subcommands, func(i, j int) bool {
		return doc.Command.Subcommands[i].Name < doc.Command.Subcommands[j].Name
	})

	return json.MarshalIndent(doc, "", "  ")
}

// isRequired is whether MarkFlagRequired marked f.
func isRequired(
	f *pflag.Flag,
) bool {
	ann := f.Annotations[cobra.BashCompOneRequiredFlag]

	return len(ann) > 0 && ann[0] == strconv.FormatBool(true)
}

// WantsJSON is whether --json was given. It reads the persistent json flag
// of the root, so a command that a program such as osapi mounts reads the
// flag of that program. Help runs before cobra sets a variable of a command,
// and the flag has the value then.
func WantsJSON(
	c *cobra.Command,
) bool {
	f := c.Root().PersistentFlags().Lookup("json")

	return f != nil && f.Value.String() == strconv.FormatBool(true)
}

// WriteErrorJSON writes doc to w as one line of JSON.
func WriteErrorJSON(
	w io.Writer,
	doc ErrorDocument,
) {
	//nolint:errcheck // two strings always marshal
	out, _ := json.Marshal(doc)
	_, _ = fmt.Fprintln(w, string(out))
}
