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

package cmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/cli"
)

type RootPublicTestSuite struct {
	suite.Suite
}

func TestRootPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RootPublicTestSuite))
}

// failWriter fails each write, as a closed pipe does.
type failWriter struct{}

func (failWriter) Write(
	[]byte,
) (int, error) {
	return 0, errors.New("broken pipe")
}

// executeCase is one run of the gohai command, a row of the test of a
// function that the command reaches.
type executeCase struct {
	name string
	ctx  context.Context
	args []string
	in   io.Reader
	out  io.Writer
	// setup, when set, runs before the command and returns its restore.
	setup        func() func()
	validateFunc func(code int, out, errOut string)
}

// runExecute runs each case through cmd.Execute.
func runExecute(
	s *suite.Suite,
	tests []executeCase,
) {
	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				defer tt.setup()()
			}
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			in := tt.in
			if in == nil {
				in = strings.NewReader("")
			}
			var out, errOut bytes.Buffer
			w := tt.out
			if w == nil {
				w = &out
			}
			code := cmd.Execute(ctx, tt.args, in, w, &errOut)
			tt.validateFunc(code, out.String(), errOut.String())
		})
	}
}

func (s *RootPublicTestSuite) TestExecute() {
	tests := []executeCase{
		{
			name: "no command prints the help, with the banner",
			args: nil,
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Collect system facts")
				s.Contains(out, "collector")
			},
		},
		{
			name: "help --json of the root has no banner, and the contract",
			args: []string{"--help", "--json"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.True(json.Valid([]byte(out)), out)
				s.Contains(out, "usage error")
			},
		},
		{
			name: "an unknown command is a usage error",
			args: []string{"collector", "lst"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `unknown command "lst" for "gohai collector"`)
			},
		},
		{
			name: "with -j, an error is one JSON document on stderr",
			args: []string{"collector", "get", "--name", "nope", "-j"},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(out)
				s.JSONEq(
					`{"error":"no collector named \"nope\": gohai collector list shows them","reason":"error"}`,
					errOut,
				)
			},
		},
		{
			name: "help of a subcommand has no banner",
			args: []string{"collect", "--help"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "--format ohai")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

// TestMountedCommandsReadTheJSONOfTheHost: a program that mounts the
// exported commands, such as osapi, gives them its own persistent -j, and
// they declare no json flag of their own.
func (s *RootPublicTestSuite) TestMountedCommandsReadTheJSONOfTheHost() {
	tests := []struct {
		name         string
		mount        func(path string) *cobra.Command
		args         []string
		validateFunc func(out string)
	}{
		{
			name:  "collector list reads -j of the host",
			mount: cmd.NewCollectorCommand,
			args:  []string{"agent", "collector", "list", "-j"},
			validateFunc: func(out string) {
				s.True(json.Valid([]byte(out)), out)
			},
		},
		{
			name:  "extension spec get reads --json of the host",
			mount: cmd.NewExtensionCommand,
			args:  []string{"agent", "extension", "spec", "get", "--json"},
			validateFunc: func(out string) {
				s.True(json.Valid([]byte(out)), out)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			root := &cobra.Command{Use: "osapi", SilenceErrors: true, SilenceUsage: true}
			root.PersistentFlags().BoolP("json", "j", false, "Enable JSON output")
			agent := &cobra.Command{Use: "agent"}
			mounted := tt.mount("osapi agent " + tt.args[1])
			agent.AddCommand(mounted)
			root.AddCommand(agent)
			var walk func(c *cobra.Command)
			walk = func(c *cobra.Command) {
				s.Nil(c.LocalNonPersistentFlags().Lookup("json"), c.CommandPath())
				for _, sub := range c.Commands() {
					walk(sub)
				}
			}
			walk(mounted)

			var out bytes.Buffer
			root.SetOut(&out)
			root.SetArgs(tt.args)
			s.Require().NoError(root.Execute())
			tt.validateFunc(out.String())
		})
	}
}

// TestHelpOfEachCommand: each command has a Short and a Long, which
// continues the Short, with no examples in it, and each command that runs
// has its examples in its Example field.
func (s *RootPublicTestSuite) TestHelpOfEachCommand() {
	var walk func(path []string)
	walk = func(path []string) {
		var out bytes.Buffer
		args := append(append([]string{"help"}, path...), "--json")
		s.Require().
			Zero(cmd.Execute(context.Background(), args, strings.NewReader(""), &out, io.Discard))
		var doc cli.HelpDocument
		s.Require().NoError(json.Unmarshal(out.Bytes(), &doc))
		c := doc.Command
		s.NotEmpty(c.Description, c.Path)
		s.NotEmpty(c.Long, c.Path)
		s.NotContains(c.Long, "Examples:", c.Path)
		if len(c.Long) > 0 && len(c.Description) > 0 {
			s.False(
				strings.HasPrefix(c.Long, c.Description),
				"%s: the Long repeats the Short",
				c.Path,
			)
		}
		if c.Runnable {
			s.NotEmpty(c.Example, c.Path)
		}
		for _, sub := range c.Subcommands {
			if sub.Name == "help" || sub.Name == "completion" {
				continue
			}
			walk(append(append([]string{}, path...), sub.Name))
		}
	}
	walk(nil)
}
