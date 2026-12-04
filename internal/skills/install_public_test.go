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
					"CLAUDE.md": skills.Created,
				}, statuses(results))
				md := read(fs, "/repo/CLAUDE.md")
				s.True(strings.HasPrefix(md, "<!-- gohai:begin -->\n## gohai\n"))
				s.Contains(md, "(version v1.21.0)")
				s.Contains(md, "`gohai extension validate --help`")
			},
		},
		{
			name:  "for codex, it writes the skills of .agents and AGENTS.md",
			tools: []skills.Tool{skills.Tools["codex"]},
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
				"/repo/CLAUDE.md":                       "# Repo\n\n<!-- gohai:begin -->\nold\n<!-- gohai:end -->\nAfter.\n",
			},
			validateFunc: func(fs avfs.VFS, results []skills.Result, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]skills.Status{
					".claude/skills/read-it/SKILL.md": skills.Unchanged,
					".claude/skills/read-it/old.md":   skills.Removed,
					"CLAUDE.md":                       skills.Updated,
				}, statuses(results))
				md := read(fs, "/repo/CLAUDE.md")
				s.True(strings.HasPrefix(md, "# Repo\n\n<!-- gohai:begin -->\n## gohai\n"))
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
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "# Repo\n"},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.Require().NoError(err)
				s.True(
					strings.HasPrefix(
						read(fs, "/repo/CLAUDE.md"),
						"# Repo\n\n<!-- gohai:begin -->",
					),
				)
			},
		},
		{
			name:  "the section goes after the text of a file with no newline at its end",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "# Repo"},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.Require().NoError(err)
				s.True(
					strings.HasPrefix(
						read(fs, "/repo/CLAUDE.md"),
						"# Repo\n\n<!-- gohai:begin -->",
					),
				)
			},
		},
		{
			name:  "a begin marker with no end marker is an error, and the file stays",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "# Repo\n\n<!-- gohai:begin -->\nold\n"},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(
					err,
					"/repo/CLAUDE.md has one of <!-- gohai:begin --> and <!-- gohai:end -->",
				)
				s.Equal("# Repo\n\n<!-- gohai:begin -->\nold\n", read(fs, "/repo/CLAUDE.md"))
			},
		},
		{
			name:  "an end marker with no begin marker is an error",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": "# Repo\n<!-- gohai:end -->\n"},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "or the end first")
			},
		},
		{
			name:  "an end marker before the begin marker is an error",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{
				"/repo/CLAUDE.md": "<!-- gohai:end -->\n# Repo\n<!-- gohai:begin -->\n",
			},
			validateFunc: func(_ avfs.VFS, _ []skills.Result, err error) {
				s.ErrorContains(err, "correct the markers or remove them")
			},
		},
		{
			name:  "the section is the whole of an empty file",
			tools: claude,
			src:   fstest.MapFS{},
			files: map[string]string{"/repo/CLAUDE.md": ""},
			validateFunc: func(fs avfs.VFS, _ []skills.Result, err error) {
				s.Require().NoError(err)
				s.True(strings.HasPrefix(read(fs, "/repo/CLAUDE.md"), "<!-- gohai:begin -->"))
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
			vfs := avfs.VFS(vfsFail{VFS: mem, fail: tt.fail})
			results, err := skills.Install(vfs, "/repo", tt.tools, tt.src, "v1.21.0")
			tt.validateFunc(vfs, results, err)
		})
	}
}

func (s *InstallPublicTestSuite) TestToolNames() {
	s.Equal([]string{"claude", "codex"}, skills.ToolNames())
}
