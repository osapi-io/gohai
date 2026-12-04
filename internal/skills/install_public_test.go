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

package skills_test

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/skills"
)

type InstallPublicTestSuite struct {
	suite.Suite
}

func TestInstallPublicTestSuite(t *testing.T) {
	suite.Run(t, new(InstallPublicTestSuite))
}

// vfsFail is fs whose methods fail for the paths of fail.
type vfsFail struct {
	avfs.VFS
	fail map[string]string
}

func (v vfsFail) MkdirAll(
	path string,
	perm os.FileMode,
) error {
	if v.fail["MkdirAll"] == path {
		return errors.New("read-only")
	}

	return v.VFS.MkdirAll(path, perm)
}

func (v vfsFail) WriteFile(
	name string,
	data []byte,
	perm os.FileMode,
) error {
	if v.fail["WriteFile"] == name {
		return errors.New("disk full")
	}

	return v.VFS.WriteFile(name, data, perm)
}

func (v vfsFail) Abs(
	path string,
) (string, error) {
	if v.fail["Abs"] == path {
		return "", errors.New("no working directory")
	}

	return v.VFS.Abs(path)
}

func (v vfsFail) Remove(
	name string,
) error {
	if v.fail["Remove"] == name {
		return errors.New("busy")
	}

	return v.VFS.Remove(name)
}

// statuses are the status of each path of results.
func statuses(
	results []skills.Result,
) map[string]skills.Status {
	out := map[string]skills.Status{}
	for _, r := range results {
		out[r.Path] = r.Status
	}

	return out
}

func (s *InstallPublicTestSuite) TestInstall() {
	claude := []skills.Tool{skills.Tools["claude"]}
	codex := []skills.Tool{skills.Tools["codex"]}
	read := func(fs avfs.VFS, p string) string {
		b, err := fs.ReadFile(p)
		s.Require().NoError(err)

		return string(b)
	}
	tests := []struct {
		name         string
		tools        []skills.Tool
		src          fs.FS
		files        map[string]string
		fail         map[string]string
		check        bool
		root         string
		validateFunc func(fs avfs.VFS, results []skills.Result, err error)
	}{
		{
			name:  "it writes each skill and a new instructions file",
			tools: claude,
			src:   twoSkills,
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]skills.Status{
					".claude/skills/README.md":                    skills.Created,
					".claude/skills/read-it/SKILL.md":             skills.Created,
					".claude/skills/write-it/SKILL.md":            skills.Created,
					".claude/skills/write-it/references/rules.md": skills.Created,
					"AGENTS.md": skills.Created,
					"CLAUDE.md": skills.Created,
				}, statuses(results))
				s.Equal(skills.Section, read(fs, "/repo/AGENTS.md"))
				s.Contains(read(fs, "/repo/AGENTS.md"), "`go tool gohai extension spec get`")
				s.Equal(
					"<!-- gohai:begin -->\n\n@AGENTS.md\n\n<!-- gohai:end -->\n",
					read(fs, "/repo/CLAUDE.md"),
				)
			},
		},
		{
			name:  "for codex, it writes the skills of .agents and AGENTS.md",
			tools: codex,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			validateFunc: func(_ avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]skills.Status{
					".agents/skills/read-it/SKILL.md": skills.Created,
					"AGENTS.md":                       skills.Created,
				}, statuses(results))
			},
		},
		{
			name:  "a second install changes nothing, and removes a file of an older gohai",
			tools: claude,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			files: map[string]string{
				"/repo/.claude/skills/read-it/SKILL.md": "# Read it\n",
				"/repo/.claude/skills/read-it/old.md":   "old\n",
				"/repo/.claude/skills/mine/SKILL.md":    "# Mine\n",
				"/repo/AGENTS.md":                       "# Repo\n\n<!-- gohai:begin -->\nold\n<!-- gohai:end -->\nAfter.\n",
				"/repo/CLAUDE.md":                       "<!-- gohai:begin -->\n\n@AGENTS.md\n\n<!-- gohai:end -->\n",
			},
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]skills.Status{
					".claude/skills/read-it/SKILL.md": skills.Unchanged,
					".claude/skills/read-it/old.md":   skills.Removed,
					"AGENTS.md":                       skills.Updated,
					"CLAUDE.md":                       skills.Unchanged,
				}, statuses(results))
				md := read(fs, "/repo/AGENTS.md")
				s.True(strings.HasPrefix(md, "# Repo\n\n<!-- gohai:begin -->\n\n## gohai\n"))
				s.True(strings.HasSuffix(md, "<!-- gohai:end -->\nAfter.\n"))
				s.Equal("# Mine\n", read(fs, "/repo/.claude/skills/mine/SKILL.md"))
			},
		},
		{
			name:  "a skill with other content is updated",
			tools: claude,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it, new\n")}},
			files: map[string]string{"/repo/.claude/skills/read-it/SKILL.md": "# Read it\n"},
			validateFunc: func(_ avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(skills.Updated, statuses(results)[".claude/skills/read-it/SKILL.md"])
			},
		},
		{
			name:  "the section goes after the text of a file that ends in a newline",
			tools: codex,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/AGENTS.md": "# Repo\n"},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.Require().NoError(err)
				s.True(
					strings.HasPrefix(
						read(fs, "/repo/AGENTS.md"),
						"# Repo\n\n<!-- gohai:begin -->",
					),
				)
			},
		},
		{
			name:  "the section goes after the text of a file with no newline at its end",
			tools: codex,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/AGENTS.md": "# Repo"},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.Require().NoError(err)
				s.True(
					strings.HasPrefix(
						read(fs, "/repo/AGENTS.md"),
						"# Repo\n\n<!-- gohai:begin -->",
					),
				)
			},
		},
		{
			name:  "a begin marker with no end marker is an error, and the file stays",
			tools: codex,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/AGENTS.md": "# Repo\n\n<!-- gohai:begin -->\nold\n"},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(
					err,
					"/repo/AGENTS.md has one of <!-- gohai:begin --> and <!-- gohai:end -->",
				)
				s.Equal("# Repo\n\n<!-- gohai:begin -->\nold\n", read(fs, "/repo/AGENTS.md"))
			},
		},
		{
			name:  "an end marker with no begin marker is an error",
			tools: codex,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/AGENTS.md": "# Repo\n<!-- gohai:end -->\n"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "or the end first")
			},
		},
		{
			name:  "an end marker before the begin marker is an error",
			tools: codex,
			src:   fstest.MapFS{},
			files: map[string]string{
				"/repo/AGENTS.md": "<!-- gohai:end -->\n# Repo\n<!-- gohai:begin -->\n",
			},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "correct the markers or remove them")
			},
		},
		{
			name:  "the section is the whole of an empty file",
			tools: codex,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/AGENTS.md": ""},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.Require().NoError(err)
				s.True(strings.HasPrefix(read(fs, "/repo/AGENTS.md"), "<!-- gohai:begin -->"))
			},
		},
		{
			name:  "a CLAUDE.md that imports AGENTS.md stays as it is",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "# Repo\n\n@AGENTS.md\n"},
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(skills.Unchanged, statuses(results)["CLAUDE.md"])
				s.Equal("# Repo\n\n@AGENTS.md\n", read(fs, "/repo/CLAUDE.md"))
			},
		},
		{
			name:  "a CLAUDE.md with its own text gets the section that imports AGENTS.md",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "# Repo\n"},
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(skills.Updated, statuses(results)["CLAUDE.md"])
				s.Equal(
					"# Repo\n\n<!-- gohai:begin -->\n\n@AGENTS.md\n\n<!-- gohai:end -->\n",
					read(fs, "/repo/CLAUDE.md"),
				)
			},
		},
		{
			name:  "a CLAUDE.md with a broken section is an error",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "<!-- gohai:begin -->\n"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "/repo/CLAUDE.md has one of")
			},
		},
		{
			name:  "check gives what would change, and changes no file",
			tools: claude,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it, new\n")}},
			files: map[string]string{
				"/repo/.claude/skills/read-it/SKILL.md": "# Read it\n",
				"/repo/.claude/skills/read-it/old.md":   "old\n",
				"/repo/AGENTS.md":                       "# Repo\n",
			},
			check: true,
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]skills.Status{
					".claude/skills/read-it/SKILL.md": skills.Updated,
					".claude/skills/read-it/old.md":   skills.Removed,
					"AGENTS.md":                       skills.Updated,
					"CLAUDE.md":                       skills.Created,
				}, statuses(results))
				s.Equal("# Read it\n", read(fs, "/repo/.claude/skills/read-it/SKILL.md"))
				s.Equal("old\n", read(fs, "/repo/.claude/skills/read-it/old.md"))
				s.Equal("# Repo\n", read(fs, "/repo/AGENTS.md"))
				_, statErr := fs.Stat("/repo/CLAUDE.md")
				s.Error(statErr)
			},
		},
		{
			name:  "check of a skill that is not installed has no file of an older gohai",
			tools: codex,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			check: true,
			validateFunc: func(_ avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]skills.Status{
					".agents/skills/read-it/SKILL.md": skills.Created,
					"AGENTS.md":                       skills.Created,
				}, statuses(results))
			},
		},
		{
			name:  "a second install in the working directory keeps the skills that it wrote",
			tools: claude,
			root:  ".",
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			files: map[string]string{"/repo/.claude/skills/read-it/SKILL.md": "# Read it\n"},
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(skills.Unchanged, statuses(results)[".claude/skills/read-it/SKILL.md"])
				s.NotContains(statuses(results), "claude/skills/read-it/SKILL.md")
				s.Equal("# Read it\n", read(fs, "/repo/.claude/skills/read-it/SKILL.md"))
			},
		},
		{
			name:  "a repository with no absolute path is an error",
			tools: claude,
			src:   fstest.MapFS{},
			fail:  map[string]string{"Abs": "/repo"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "the repository /repo: no working directory")
			},
		},
		{
			name: "no tool writes nothing",
			src:  fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			validateFunc: func(_ avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Empty(results)
			},
		},
		{
			name:  "a skill file that cannot be read is an error",
			tools: claude,
			src:   failFS{FS: twoSkills, fail: map[string]bool{"read-it/SKILL.md": true}},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "install skills for claude: permission denied")
			},
		},
		{
			name:  "a directory of skills that cannot be read is an error",
			tools: claude,
			src:   failFS{FS: twoSkills, fail: map[string]bool{".": true}},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "install skills for claude: permission denied")
			},
		},
		{
			name:  "a directory that cannot be made is an error",
			tools: claude,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			fail:  map[string]string{"MkdirAll": "/repo/.claude/skills/read-it"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "create /repo/.claude/skills/read-it: read-only")
			},
		},
		{
			name:  "a file that cannot be written is an error",
			tools: claude,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			fail:  map[string]string{"WriteFile": "/repo/.claude/skills/read-it/SKILL.md"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "write /repo/.claude/skills/read-it/SKILL.md: disk full")
			},
		},
		{
			name:  "an instructions file that cannot be written is an error",
			tools: claude,
			src:   fstest.MapFS{},
			fail:  map[string]string{"WriteFile": "/repo/AGENTS.md"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "write /repo/AGENTS.md: disk full")
			},
		},
		{
			name:  "a CLAUDE.md that cannot be written is an error",
			tools: claude,
			src:   fstest.MapFS{},
			fail:  map[string]string{"WriteFile": "/repo/CLAUDE.md"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "write /repo/CLAUDE.md: disk full")
			},
		},
		{
			name:  "a file of an older gohai that cannot be removed is an error",
			tools: claude,
			src:   fstest.MapFS{"read-it/SKILL.md": {Data: []byte("# Read it\n")}},
			files: map[string]string{"/repo/.claude/skills/read-it/old.md": "old\n"},
			fail:  map[string]string{"Remove": "/repo/.claude/skills/read-it/old.md"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "remove stale skill files: busy")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			mem := memfs.New()
			s.Require().NoError(mem.MkdirAll("/repo", 0o755))
			for p, body := range tt.files {
				s.Require().NoError(mem.MkdirAll(mem.Dir(p), 0o755))
				s.Require().NoError(mem.WriteFile(p, []byte(body), 0o644))
			}
			s.Require().NoError(mem.Chdir("/repo"))
			vfs := avfs.VFS(vfsFail{VFS: mem, fail: tt.fail})
			root := "/repo"
			if tt.root != "" {
				root = tt.root
			}
			results, err := skills.Install(vfs, root, tt.tools, tt.src, tt.check)
			tt.validateFunc(vfs, results, err)
		})
	}
}

func (s *InstallPublicTestSuite) TestToolNames() {
	s.Equal([]string{"claude", "codex"}, skills.ToolNames())
}
