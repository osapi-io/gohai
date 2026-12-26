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
	"encoding/json"
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/cli"
)

type HelpJSONPublicTestSuite struct {
	suite.Suite
}

func TestHelpJSONPublicTestSuite(t *testing.T) {
	suite.Run(t, new(HelpJSONPublicTestSuite))
}

// jsonTree is a root with a persistent -j, --json, a group, and a command
// in the group with a required flag. GuardGroups and ApplyHelp are applied.
func (s *HelpJSONPublicTestSuite) jsonTree() *cobra.Command {
	root := &cobra.Command{
		Use:           "tool",
		Short:         "Do things",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.PersistentFlags().BoolP("json", "j", false, "Print JSON")
	group := &cobra.Command{Use: "thing", Short: "Things"}
	get := &cobra.Command{
		Use:     "get",
		Short:   "Get a thing",
		Long:    "It prints the thing.",
		Example: "  tool thing get --name a",
		RunE:    func(*cobra.Command, []string) error { return nil },
	}
	get.Flags().String("name", "", "The thing")
	s.Require().NoError(get.MarkFlagRequired("name"))
	get.Flags().String("hidden", "", "A hidden flag")
	s.Require().NoError(get.Flags().MarkHidden("hidden"))
	gone := &cobra.Command{Use: "gone", Hidden: true, Run: func(*cobra.Command, []string) {}}
	group.AddCommand(get, gone)
	root.AddCommand(group)
	cli.ApplyHelp(root, "v1.2.3")
	cli.GuardGroups(root)

	return root
}

// run executes args on a new jsonTree, and is the output, the error output
// and the exit code that Execute of gohai gives.
func (s *HelpJSONPublicTestSuite) run(
	args ...string,
) (string, string, int) {
	root := s.jsonTree()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	c, err := root.ExecuteC()
	if err != nil {
		cli.PrintError(&errOut, c, err, cli.WantsJSON(root))
	}

	return out.String(), errOut.String(), cli.ExitCode(err)
}

func (s *HelpJSONPublicTestSuite) TestHelpJSON() {
	tests := []struct {
		name         string
		args         []string
		validateFunc func(doc cli.HelpDocument)
	}{
		{
			name: "the root has the contract of the errors and exit codes",
			args: []string{"--help", "--json"},
			validateFunc: func(doc cli.HelpDocument) {
				s.Equal("v1.2.3", doc.Version)
				s.Equal("tool", doc.Command.Path)
				s.Contains(doc.Command.Long, `{"error": "<message>", "reason": "<reason>"}`)
				s.Contains(doc.Command.Long, "2    usage error")
				s.Contains(
					doc.Command.Subcommands,
					cli.HelpSubcommand{Name: "thing", Description: "Things"},
				)
			},
		},
		{
			name: "a command has its flags, the required and the inherited ones",
			args: []string{"thing", "get", "--help", "-j"},
			validateFunc: func(doc cli.HelpDocument) {
				s.Equal("tool thing get", doc.Command.Path)
				s.Equal("It prints the thing.", doc.Command.Long)
				s.Equal("  tool thing get --name a", doc.Command.Example)
				s.True(doc.Command.Runnable)
				byName := map[string]cli.HelpFlag{}
				for _, f := range doc.Command.Flags {
					byName[f.Name] = f
				}
				s.True(byName["name"].Required)
				s.False(byName["name"].Inherited)
				s.True(byName["json"].Inherited)
				s.Equal("j", byName["json"].Shorthand)
				s.NotContains(byName, "hidden")
			},
		},
		{
			name: "help --json of a group says that it is a group, with no hidden command",
			args: []string{"help", "thing", "--json"},
			validateFunc: func(doc cli.HelpDocument) {
				s.False(doc.Command.Runnable)
				s.Equal(
					[]cli.HelpSubcommand{{Name: "get", Description: "Get a thing"}},
					doc.Command.Subcommands,
				)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			out, errOut, code := s.run(tt.args...)
			s.Zero(code)
			s.Empty(errOut)
			var doc cli.HelpDocument
			s.Require().NoError(json.Unmarshal([]byte(out), &doc))
			tt.validateFunc(doc)
		})
	}
}

func (s *HelpJSONPublicTestSuite) TestErrors() {
	tests := []struct {
		name         string
		args         []string
		validateFunc func(out, errOut string, code int)
	}{
		{
			name: "a missing required flag is a usage error, and help marks it",
			args: []string{"thing", "get"},
			validateFunc: func(_, errOut string, code int) {
				s.Equal(cli.ExitUsage, code)
				s.Contains(errOut, `required flag(s) "name" not set`)
			},
		},
		{
			name: "with --json, a usage error is one JSON document",
			args: []string{"thing", "get", "--json"},
			validateFunc: func(_, errOut string, code int) {
				s.Equal(cli.ExitUsage, code)
				s.JSONEq(
					`{"error":"required flag(s) \"name\" not set","reason":"usage_error"}`,
					errOut,
				)
			},
		},
		{
			name: "a group refuses a word that it does not know",
			args: []string{"thing", "lst"},
			validateFunc: func(_, errOut string, code int) {
				s.Equal(cli.ExitUsage, code)
				s.Contains(errOut, `unknown command "lst" for "tool thing"`)
			},
		},
		{
			name: "a group with no word prints its help, with no usage line of its own",
			args: []string{"thing"},
			validateFunc: func(out, _ string, code int) {
				s.Zero(code)
				s.Contains(out, "tool thing [command]")
				s.NotContains(out, "tool thing [flags]")
			},
		},
		{
			name: "the help marks a required flag",
			args: []string{"thing", "get", "--help"},
			validateFunc: func(out, _ string, code int) {
				s.Zero(code)
				s.Contains(out, "The thing (required)")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			out, errOut, code := s.run(tt.args...)
			tt.validateFunc(out, errOut, code)
		})
	}
}

func (s *HelpJSONPublicTestSuite) TestExitCode() {
	tests := []struct {
		name         string
		err          error
		validateFunc func(code int)
	}{
		{
			name:         "no error is 0",
			err:          nil,
			validateFunc: func(code int) { s.Equal(cli.ExitOK, code) },
		},
		{
			name:         "an error is 1",
			err:          errors.New("broken pipe"),
			validateFunc: func(code int) { s.Equal(cli.ExitError, code) },
		},
		{
			name:         "a reported error is 1",
			err:          cli.Reported("a rule breaks"),
			validateFunc: func(code int) { s.Equal(cli.ExitError, code) },
		},
		{
			name:         "a usage error is 2",
			err:          cli.Usage(errors.New("bad --format")),
			validateFunc: func(code int) { s.Equal(cli.ExitUsage, code) },
		},
		{
			name:         "an unknown flag of cobra is 2",
			err:          errors.New("unknown flag: --bogus"),
			validateFunc: func(code int) { s.Equal(cli.ExitUsage, code) },
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(cli.ExitCode(tt.err))
		})
	}
}

func (s *HelpJSONPublicTestSuite) TestWantsJSON() {
	tests := []struct {
		name         string
		root         func() *cobra.Command
		validateFunc func(wants bool)
	}{
		{
			name:         "a root with no json flag never wants JSON",
			root:         func() *cobra.Command { return &cobra.Command{Use: "bare"} },
			validateFunc: func(wants bool) { s.False(wants) },
		},
		{
			name:         "a root whose json flag is not set does not want JSON",
			root:         s.jsonTree,
			validateFunc: func(wants bool) { s.False(wants) },
		},
		{
			name: "a root whose json flag is set wants JSON",
			root: func() *cobra.Command {
				root := s.jsonTree()
				s.Require().NoError(root.PersistentFlags().Set("json", "true"))

				return root
			},
			validateFunc: func(wants bool) { s.True(wants) },
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(cli.WantsJSON(tt.root()))
		})
	}
}
