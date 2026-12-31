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
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/skills"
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
			code := cmd.Execute(ctx, cmd.New(), tt.args, in, w, &errOut)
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
				s.True(json.Valid([]byte(out)))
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
				s.True(json.Valid([]byte(out)))
			},
		},
		{
			name:  "extension spec get reads --json of the host",
			mount: cmd.NewExtensionCommand,
			args:  []string{"agent", "extension", "spec", "get", "--json"},
			validateFunc: func(out string) {
				s.True(json.Valid([]byte(out)))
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
			// declared is the path of each mounted command that declares a
			// json flag of its own: none does.
			var declared []string
			var walk func(c *cobra.Command)
			walk = func(c *cobra.Command) {
				if c.LocalNonPersistentFlags().Lookup("json") != nil {
					declared = append(declared, c.CommandPath())
				}
				for _, sub := range c.Commands() {
					walk(sub)
				}
			}
			walk(mounted)
			s.Empty(declared)

			var out bytes.Buffer
			root.SetOut(&out)
			root.SetArgs(tt.args)
			s.Require().NoError(root.Execute())
			tt.validateFunc(out.String())
		})
	}
}

// helpCommands are the commands of gohai as help --json gives them, the
// root first: each command that has a page, but help and completion.
func (s *RootPublicTestSuite) helpCommands() []cli.HelpCommand {
	var out []cli.HelpCommand
	var walk func(path []string)
	walk = func(path []string) {
		var b bytes.Buffer
		args := append(append([]string{"help"}, path...), "--json")
		s.Require().
			Zero(cmd.Execute(context.Background(), cmd.New(), args, strings.NewReader(""), &b, io.Discard))
		var doc cli.HelpDocument
		s.Require().NoError(json.Unmarshal(b.Bytes(), &doc))
		out = append(out, doc.Command)
		for _, sub := range doc.Command.Subcommands {
			if sub.Name == "help" || sub.Name == "completion" {
				continue
			}
			walk(append(append([]string{}, path...), sub.Name))
		}
	}
	walk(nil)

	return out
}

// TestHelpOfEachCommand: each command has a Short and a Long, which
// continues the Short, with no examples in it, and each command that runs
// has its examples in its Example field. Each command is a row.
func (s *RootPublicTestSuite) TestHelpOfEachCommand() {
	for _, c := range s.helpCommands() {
		s.Run(c.Path, func() {
			s.NotEmpty(c.Description)
			s.NotEmpty(c.Long)
			s.NotContains(c.Long, "Examples:")
			s.False(strings.HasPrefix(c.Long, c.Description))
			if c.Runnable {
				s.NotEmpty(c.Example)
			}
		})
	}
}

// userSkillsText is the text that gohai skill install writes for a user:
// each file of each skill, and the gohai section of AGENTS.md.
func (s *RootPublicTestSuite) userSkillsText() string {
	var b strings.Builder
	b.WriteString(skills.Section)
	for _, d := range s.skillDirs() {
		b.WriteString(s.skillText(d))
	}

	return b.String()
}

// skillDirs are the skills of the binary, by the name of each directory.
func (s *RootPublicTestSuite) skillDirs() []string {
	entries, err := fs.ReadDir(skills.Embedded(), ".")
	s.Require().NoError(err)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}

	return out
}

// skillText is the text of each file of the skill dir.
func (s *RootPublicTestSuite) skillText(
	dir string,
) string {
	var b strings.Builder
	s.Require().NoError(fs.WalkDir(skills.Embedded(), dir,
		func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			data, err := fs.ReadFile(skills.Embedded(), p)
			b.Write(data)

			return err
		}))

	return b.String()
}

// TestSkillsTeachEachGroup: each command group is named by a skill that a
// user installs, so a person with only the binary can learn it, as the
// skills of osapi do (osapi-io/osapi#1473). A group is a command, below the
// root, that has commands.
func (s *RootPublicTestSuite) TestSkillsTeachEachGroup() {
	text := s.userSkillsText()
	var groups, missing []string
	for _, c := range s.helpCommands()[1:] {
		if len(c.Subcommands) == 0 {
			continue
		}
		groups = append(groups, c.Path)
		if !strings.Contains(text, c.Path) {
			missing = append(missing, c.Path)
		}
	}
	s.NotEmpty(groups)
	s.Empty(missing)
}

// repoPath is a path into the repository of gohai, which a user of the
// binary does not have. A Go import path and a URL are the only paths that
// a skill has.
var repoPath = regexp.MustCompile(
	`(^|[\s(\x60])(internal|cmd|pkg|docs|examples|scripts|schemas|asset)/[\w./-]+|\.go\b`,
)

// TestSkillsPointAtNoSource: a skill that a user installs names no file of
// the repository of gohai.
func (s *RootPublicTestSuite) TestSkillsPointAtNoSource() {
	var lines []string
	for _, line := range strings.Split(s.userSkillsText(), "\n") {
		if repoPath.MatchString(line) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	s.Empty(lines)
}

// pagesURL is where the reference page of each command is, which a skill
// links: a URL, not a path of the repository.
const pagesURL = "https://github.com/osapi-io/gohai/blob/main/docs/reference/"

// commandWords are the words after gohai in a command, such as
// "collector get" of go tool gohai collector get --name x, or of bin/gohai.
var commandWords = regexp.MustCompile(`(?:^|[\s\x60/])gohai((?: [a-z][a-z-]*)+)`)

// codeSpan is a span of code in a line of markdown.
var codeSpan = regexp.MustCompile("`[^`]+`")

// named are the commands of known, by the words after gohai, that text
// names in code: in a span of code, or in a line of a fenced block. Each is
// the longest path of known that the words start with.
func named(
	text string,
	known map[string]bool,
) []string {
	out := map[string]bool{}
	fenced := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced

			continue
		}
		code := codeSpan.FindAllString(line, -1)
		if fenced {
			code = []string{line}
		}
		for _, c := range code {
			for _, m := range commandWords.FindAllStringSubmatch(c, -1) {
				words := strings.Fields(m[1])
				for n := len(words); n > 0; n-- {
					if p := strings.Join(words[:n], " "); known[p] {
						out[p] = true

						break
					}
				}
			}
		}
	}

	return slices.Sorted(maps.Keys(out))
}

// TestSkillsLinkTheirCommands: each skill links the reference page of each
// command that it names, as the skills of osapi link the pages of the docs
// site. The link is a URL, so the skill names no file of the repository.
// Each skill is a row.
func (s *RootPublicTestSuite) TestSkillsLinkTheirCommands() {
	known := map[string]bool{}
	for _, c := range s.helpCommands()[1:] {
		known[strings.TrimPrefix(c.Path, "gohai ")] = true
	}
	dirs := s.skillDirs()
	s.NotEmpty(dirs)
	for _, d := range dirs {
		s.Run(d, func() {
			text := s.skillText(d)
			commands := named(text, known)
			s.NotEmpty(commands)
			var unlinked []string
			for _, c := range commands {
				if !strings.Contains(
					text,
					pagesURL+"gohai_"+strings.ReplaceAll(c, " ", "_")+".md",
				) {
					unlinked = append(unlinked, c)
				}
			}
			s.Empty(unlinked)
		})
	}
}
