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

package cli_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/cli"
)

type HelpPublicTestSuite struct {
	suite.Suite
}

func TestHelpPublicTestSuite(t *testing.T) {
	suite.Run(t, new(HelpPublicTestSuite))
}

const (
	// heading is the escape of a heading: bold, in the lavender accent.
	heading = "\033[1m\033[38;2;180;167;214m"
	// bold is the escape of a name.
	bold = "\033[1m"
	// faint is the escape of secondary text.
	faint = "\033[0;2m"
)

// failWriter fails each write, as a closed pipe does.
type failWriter struct{}

func (failWriter) Write(
	[]byte,
) (int, error) {
	return 0, errors.New("broken pipe")
}

// newTree returns a root command with one subcommand that has an example, a
// flag with a default and a description with a section title.
func newTree() *cobra.Command {
	root := &cobra.Command{Use: "tool", Short: "Do things."}
	sub := &cobra.Command{
		Use:     "run",
		Short:   "Run a thing",
		Long:    "It runs the thing.\n\nModes:\n  fast  quickly",
		Example: "  tool run --mode fast",
		RunE:    func(*cobra.Command, []string) error { return nil },
	}
	sub.Flags().String("mode", "fast", "the mode")
	sub.Flags().BoolP("pretty", "p", false, "pretty output")
	root.AddCommand(sub)

	return root
}

// plainHelp is the help of the run command of newTree: the Short as a
// sentence, then the Long, then the usage as cobra writes it.
const plainHelp = `Run a thing.

It runs the thing.

Modes:
  fast  quickly

Usage:
  tool run [flags]

Examples:
  tool run --mode fast

Flags:
  -h, --help[=true|false]     help for run
      --mode string           the mode (default "fast")
  -p, --pretty[=true|false]   pretty output
`

func (s *HelpPublicTestSuite) TestApplyHelp() {
	tests := []struct {
		name         string
		args         []string
		out          func(*bytes.Buffer) io.Writer
		validateFunc func(out, errOut string, err error)
	}{
		{
			name: "help with color off is the text of cobra's templates",
			args: []string{"run", "--help"},
			out:  func(b *bytes.Buffer) io.Writer { return cli.Colored(b, false) },
			validateFunc: func(out, _ string, err error) {
				s.NoError(err)
				s.Equal(plainHelp, out)
			},
		},
		{
			name: "help with color on styles headings, names and defaults",
			args: []string{"run", "--help"},
			out:  func(b *bytes.Buffer) io.Writer { return cli.Colored(b, true) },
			validateFunc: func(out, _ string, err error) {
				s.NoError(err)
				s.Contains(out, heading+"Modes:"+reset)
				s.Contains(out, heading+"Usage:"+reset)
				s.Contains(out, heading+"Examples:"+reset)
				s.Contains(out, heading+"Flags:"+reset)
				s.Contains(out, "  "+bold+"-p"+reset+", "+bold+"--pretty"+reset)
				s.Contains(out, faint+`(default "fast")`+reset)
			},
		},
		{
			name: "a Short that ends in a period has one period",
			args: []string{"--help"},
			out:  func(b *bytes.Buffer) io.Writer { return cli.Colored(b, false) },
			validateFunc: func(out, _ string, err error) {
				s.NoError(err)
				s.True(strings.HasPrefix(out, "Do things.\n\n"), out)
			},
		},
		{
			name: "help of a command with subcommands names them and mutes the hint",
			args: []string{"--help"},
			out:  func(b *bytes.Buffer) io.Writer { return cli.Colored(b, true) },
			validateFunc: func(out, _ string, err error) {
				s.NoError(err)
				s.Contains(out, heading+"Available Commands:"+reset)
				s.Contains(out, "  "+bold+"run        "+reset+" Run a thing")
				s.Contains(
					out,
					faint+`Use "tool [command] --help" for more information about a command.`+reset,
				)
			},
		},
		{
			name: "an unknown flag is an error that points to the help",
			args: []string{"run", "--bogus"},
			out:  func(b *bytes.Buffer) io.Writer { return b },
			validateFunc: func(_, errOut string, err error) {
				s.EqualError(err, "unknown flag: --bogus")
				s.Equal(
					"error: unknown flag: --bogus\nRun 'tool run --help' for usage.\n",
					errOut,
				)
			},
		},
		{
			name: "help that cannot be written is an error on stderr",
			args: []string{"run", "--help"},
			out:  func(*bytes.Buffer) io.Writer { return failWriter{} },
			validateFunc: func(_, errOut string, err error) {
				s.NoError(err)
				s.Equal("write help: broken pipe\n", errOut)
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			root := newTree()
			root.SilenceErrors = true
			root.SilenceUsage = true
			cli.ApplyHelp(root, "v1.0.0")
			var out, errOut bytes.Buffer
			root.SetOut(tc.out(&out))
			root.SetErr(&errOut)
			root.SetArgs(tc.args)

			c, err := root.ExecuteC()
			if err != nil {
				cli.PrintError(&errOut, c, err, false)
			}
			tc.validateFunc(out.String(), errOut.String(), err)
		})
	}
}

func (s *HelpPublicTestSuite) TestHelp() {
	tests := []struct {
		name         string
		w            io.Writer
		templates    string
		validateFunc func(err error)
	}{
		{
			name: "help is written to w",
			w:    &bytes.Buffer{},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "a writer that fails is an error",
			w:    failWriter{},
			validateFunc: func(err error) {
				s.EqualError(err, "write help: broken pipe")
			},
		},
		{
			name:      "a template that does not parse is an error",
			w:         &bytes.Buffer{},
			templates: "{{if}",
			validateFunc: func(err error) {
				s.ErrorContains(err, "parse help: ")
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			if tc.templates != "" {
				defer cli.SetHelpTemplates(tc.templates)()
			}
			sub, _, err := newTree().Find([]string{"run"})
			s.Require().NoError(err)
			tc.validateFunc(cli.Help(tc.w, sub))
		})
	}
}

func (s *HelpPublicTestSuite) TestFlags() {
	usages := "  -p, --pretty        pretty output\n" +
		"      --mode string   the mode (default \"fast\")\n" +
		"                      a line with no flag\n" +
		"      --solo"

	tests := []struct {
		name         string
		w            io.Writer
		validateFunc func(string)
	}{
		{
			name: "color on styles the names and the default, and keeps the columns",
			w:    cli.Colored(&bytes.Buffer{}, true),
			validateFunc: func(got string) {
				s.Equal(
					"  "+bold+"-p"+reset+", "+bold+"--pretty"+reset+"        pretty output\n"+
						"      "+bold+"--mode"+reset+" string   the mode "+faint+"(default \"fast\")"+reset+"\n"+
						"                      a line with no flag\n"+
						"      "+bold+"--solo"+reset,
					got,
				)
			},
		},
		{
			name: "color off leaves the usages as they are",
			w:    cli.Colored(&bytes.Buffer{}, false),
			validateFunc: func(got string) {
				s.Equal(usages, got)
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(cli.Flags(tc.w, usages))
		})
	}
}

func (s *HelpPublicTestSuite) TestSections() {
	text := "Collect facts.\n\nOutput formats:\n  ohai  the default\nNot a title: it goes on."

	tests := []struct {
		name         string
		w            io.Writer
		validateFunc func(string)
	}{
		{
			name: "color on styles a line that is a section title",
			w:    cli.Colored(&bytes.Buffer{}, true),
			validateFunc: func(got string) {
				s.Equal(
					"Collect facts.\n\n"+heading+"Output formats:"+reset+
						"\n  ohai  the default\nNot a title: it goes on.",
					got,
				)
			},
		},
		{
			name: "color off leaves the text as it is",
			w:    cli.Colored(&bytes.Buffer{}, false),
			validateFunc: func(got string) {
				s.Equal(text, got)
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(cli.Sections(tc.w, text))
		})
	}
}

func (s *HelpPublicTestSuite) TestPrintError() {
	sub, _, err := newTree().Find([]string{"run"})
	s.Require().NoError(err)

	tests := []struct {
		name         string
		on           bool
		asJSON       bool
		c            *cobra.Command
		err          error
		validateFunc func(string)
	}{
		{
			name:   "with --json, an error is one JSON document with its reason",
			asJSON: true,
			c:      sub,
			err:    errors.New("no collector named \"nope\""),
			validateFunc: func(got string) {
				s.JSONEq(`{"error":"no collector named \"nope\"","reason":"error"}`, got)
			},
		},
		{
			name:   "with --json, an error in how the command ran has the reason usage_error",
			asJSON: true,
			c:      sub,
			err:    errors.New(`required flag(s) "name" not set`),
			validateFunc: func(got string) {
				s.JSONEq(
					`{"error":"required flag(s) \"name\" not set","reason":"usage_error"}`,
					got,
				)
			},
		},
		{
			name: "an error that the output of the command says is not written",
			c:    sub,
			err:  cli.Reported("a collector breaks a rule"),
			validateFunc: func(got string) {
				s.Empty(got)
			},
		},
		{
			name: "an error of Usage points to the help",
			c:    sub,
			err:  cli.Usage(errors.New(`unknown format "xml"`)),
			validateFunc: func(got string) {
				s.Equal("error: unknown format \"xml\"\nRun 'tool run --help' for usage.\n", got)
			},
		},
		{
			name: "an error that is not about usage is one line",
			on:   false,
			c:    sub,
			err:  errors.New("schema validation failed"),
			validateFunc: func(got string) {
				s.Equal("error: schema validation failed\n", got)
			},
		},
		{
			name: "an unknown command points to the help",
			on:   false,
			c:    sub.Root(),
			err:  errors.New(`unknown command "nope" for "tool"`),
			validateFunc: func(got string) {
				s.Equal(
					"error: unknown command \"nope\" for \"tool\"\nRun 'tool --help' for usage.\n",
					got,
				)
			},
		},
		{
			name: "a wrong number of arguments points to the help",
			on:   false,
			c:    sub,
			err:  errors.New("accepts 1 arg(s), received 2"),
			validateFunc: func(got string) {
				s.Contains(got, "Run 'tool run --help' for usage.\n")
			},
		},
		{
			name: "no command gives no pointer",
			on:   false,
			c:    nil,
			err:  errors.New("unknown command \"nope\""),
			validateFunc: func(got string) {
				s.Equal("error: unknown command \"nope\"\n", got)
			},
		},
		{
			name: "color on paints error: and mutes the pointer",
			on:   true,
			c:    sub,
			err:  errors.New("requires at least 1 arg(s), only received 0"),
			validateFunc: func(got string) {
				s.Equal(
					"\033[38;2;255;110;199merror:"+reset+
						" requires at least 1 arg(s), only received 0\n"+
						faint+"Run 'tool run --help' for usage."+reset+"\n",
					got,
				)
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			var b bytes.Buffer
			cli.PrintError(cli.Colored(&b, tc.on), tc.c, tc.err, tc.asJSON)
			tc.validateFunc(b.String())
		})
	}
}
