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
	"encoding/json"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/skills"
)

type SkillPublicTestSuite struct {
	suite.Suite
}

func TestSkillPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SkillPublicTestSuite))
}

// brokenSkills is a directory of skills that cannot be read.
type brokenSkills struct{}

func (brokenSkills) Open(
	string,
) (fs.File, error) {
	return nil, errors.New("permission denied")
}

func (s *SkillPublicTestSuite) TestList() {
	tests := []executeCase{
		{
			name: "list has each skill of the binary",
			args: []string{"skill", "list"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "gohai ")
				s.Contains(out, "write-an-extension")
			},
		},
		{
			name: "list --json has the description of each skill",
			args: []string{"skill", "list", "--json"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				var got struct {
					Items []skills.Skill `json:"items"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &got))
				s.Require().Len(got.Items, 2)
				s.NotEmpty(got.Items[1].Description)
			},
		},
		{
			name: "list fails when the skills cannot be read",
			args: []string{"skill", "list"},
			setup: func() func() {
				return cmd.SetSkillsFS(func() fs.FS { return brokenSkills{} })
			},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "list skills: permission denied")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *SkillPublicTestSuite) TestGet() {
	refs := func() func() {
		return cmd.SetSkillsFS(func() fs.FS {
			return fstest.MapFS{
				"write-it/SKILL.md":            {Data: []byte("# Write it\n")},
				"write-it/references/rules.md": {Data: []byte("# Rules\n")},
			}
		})
	}
	tests := []executeCase{
		{
			name: "get prints the skill as it is",
			args: []string{"skill", "get", "--name", "write-an-extension"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "name: write-an-extension\n")
				s.Contains(out, "gohai extension spec get --json")
			},
		},
		{
			name: "get --reference prints a reference file, and --json has its name",
			args: []string{
				"skill",
				"get",
				"--name",
				"write-it",
				"--reference",
				"references/rules.md",
				"--json",
			},
			setup: refs,
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.JSONEq(
					`{"name":"write-it","reference":"references/rules.md","content":"# Rules\n"}`,
					out,
				)
			},
		},
		{
			name: "get with no --name is a usage error",
			args: []string{"skill", "get"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `required flag(s) "name" not set`)
			},
		},
		{
			name: "get of a skill the binary does not have says where the names are",
			args: []string{"skill", "get", "--name", "nope"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, `skill "nope": not found: gohai skill list shows the skills`)
			},
		},
	}

	runExecute(&s.Suite, tests)
}

// skillFile is the SKILL.md of the embedded skill name.
func skillFile(
	name string,
) string {
	b, err := fs.ReadFile(skills.Embedded(), name+"/SKILL.md")
	if err != nil {
		return err.Error()
	}

	return string(b)
}

func (s *SkillPublicTestSuite) TestInstall() {
	host := func(version string, files ...string) func() func() {
		return func() func() {
			fs := memfs.New()
			for i := 0; i+1 < len(files); i += 2 {
				s.Require().NoError(fs.MkdirAll(fs.Dir(files[i]), 0o755))
				s.Require().NoError(fs.WriteFile(files[i], []byte(files[i+1]), 0o644))
			}
			restoreFS := cmd.SetHostFS(fs)
			restoreVersion := cmd.SetGohaiVersionFn(func() string { return version })

			return func() {
				restoreVersion()
				restoreFS()
			}
		}
	}
	tests := []executeCase{
		{
			name:  "install writes the skills for claude, with the version of gohai",
			args:  []string{"skill", "install", "--path", "/repo"},
			setup: host("v1.21.0"),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "gohai v1.21.0: 4 files changed")
				s.Contains(out, ".claude/skills/write-an-extension/SKILL.md")
				s.Contains(out, "AGENTS.md")
				s.Contains(out, "CLAUDE.md")
				s.Contains(out, "Next:\n  commit the files that changed\n"+
					"  gohai skill install --path /repo --tool claude --check, in CI")
			},
		},
		{
			name: "install --json for two tools, from a development build",
			args: []string{
				"skill",
				"install",
				"--path",
				"/repo",
				"--tool",
				"claude",
				"--tool",
				"codex",
				"--json",
			},
			setup: host(""),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				var got struct {
					Version string   `json:"version"`
					Tools   []string `json:"tools"`
					Changed int      `json:"changed"`
					Next    []struct {
						Step string `json:"step"`
					} `json:"next"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &got))
				s.Equal("development build", got.Version)
				s.Equal([]string{"claude", "codex"}, got.Tools)
				s.Equal(6, got.Changed)
				s.Require().Len(got.Next, 2)
				s.Equal(
					"gohai skill install --path /repo --tool claude,codex --check, "+
						"in CI after each change of the version of gohai",
					got.Next[1].Step,
				)
			},
		},
		{
			name: "--tool claude,codex is the same as two --tool",
			args: []string{
				"skill",
				"install",
				"--path",
				"/repo",
				"--tool",
				"claude,codex",
				"--json",
			},
			setup: host(""),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				var got struct {
					Tools []string `json:"tools"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &got))
				s.Equal([]string{"claude", "codex"}, got.Tools)
			},
		},
		{
			name:  "install --check of a repository with no skills lists them, and fails",
			args:  []string{"skill", "install", "--path", "/repo", "--check"},
			setup: host("v1.21.0"),
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Contains(out, "gohai v1.21.0: 4 files not current")
				s.Contains(out, "AGENTS.md")
				s.Contains(out, "Next:\n  gohai skill install --path /repo --tool claude\n")
				s.Contains(
					errOut,
					"4 files do not agree with gohai v1.21.0: run gohai skill install",
				)
			},
		},
		{
			name: "install --check of a repository whose files are current passes",
			args: []string{"skill", "install", "--path", "/repo", "--check", "--tool", "codex"},
			setup: host(
				"v1.21.0",
				"/repo/.agents/skills/gohai/SKILL.md", skillFile("gohai"),
				"/repo/.agents/skills/write-an-extension/SKILL.md", skillFile("write-an-extension"),
				"/repo/AGENTS.md", skills.Section,
			),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "gohai v1.21.0: 0 files not current")
				s.NotContains(out, "Next:")
			},
		},
		{
			name:  "install in the current directory names no --path in its steps",
			args:  []string{"skill", "install", "--json"},
			setup: host("v1.21.0"),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, `"step": "gohai skill install --tool claude --check, in CI`)
			},
		},
		{
			name:  "install that cannot print its files is an error",
			args:  []string{"skill", "install", "--path", "/repo"},
			out:   failWriter{},
			setup: host("v1.21.0"),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
		{
			name:  "install of an unknown tool names the tools, as a usage error",
			args:  []string{"skill", "install", "--tool", "vim"},
			setup: host("v1.21.0"),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `--tool "vim": want one of claude, codex`)
			},
		},
		{
			name: "install fails when the skills cannot be read",
			args: []string{"skill", "install", "--path", "/repo"},
			setup: func() func() {
				restoreHost := host("v1.21.0")()
				restoreSkills := cmd.SetSkillsFS(func() fs.FS { return brokenSkills{} })

				return func() {
					restoreSkills()
					restoreHost()
				}
			},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "install: install skills for claude")
			},
		},
	}

	runExecute(&s.Suite, tests)
}
