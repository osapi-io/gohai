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
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
)

type DocsPublicTestSuite struct {
	suite.Suite
}

func TestDocsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DocsPublicTestSuite))
}

// failDocsFS is a file system whose method of fail returns an error.
type failDocsFS struct {
	avfs.VFS
	fail string
}

func (f failDocsFS) RemoveAll(
	path string,
) error {
	if f.fail == "RemoveAll" {
		return errors.New("read-only")
	}

	return f.VFS.RemoveAll(path)
}

func (f failDocsFS) MkdirAll(
	path string,
	perm os.FileMode,
) error {
	if f.fail == "MkdirAll" {
		return errors.New("read-only")
	}

	return f.VFS.MkdirAll(path, perm)
}

func (f failDocsFS) WriteFile(
	name string,
	data []byte,
	perm os.FileMode,
) error {
	if f.fail == "WriteFile" {
		return errors.New("disk full")
	}

	return f.VFS.WriteFile(name, data, perm)
}

func (s *DocsPublicTestSuite) TestWriteDocs() {
	tests := []struct {
		name         string
		fail         string
		validateFunc func(fs avfs.VFS, err error)
	}{
		{
			name: "it writes a page for each command, each spec and an index, and removes the rest",
			validateFunc: func(fs avfs.VFS, err error) {
				s.Require().NoError(err)
				read := func(name string) string {
					b, err := fs.ReadFile("/docs/" + name)
					s.Require().NoError(err)

					return string(b)
				}
				_, err = fs.Stat("/docs/stale.md")
				s.ErrorIs(err, os.ErrNotExist)

				root := read("gohai.md")
				s.Contains(root, "# gohai\n")
				s.Contains(root, "Do not edit it.")
				s.Contains(root, `{"error": "<message>", "reason": "<reason>"}`)
				s.Contains(root, "gohai [command]")
				s.Contains(root, "- [gohai collector](gohai_collector.md): ")

				get := read("gohai_collector_get.md")
				s.Contains(get, "Show a collector: ")
				s.Contains(get, "```bash\ngohai collector get --name services\n")
				s.Contains(
					get,
					"| `--name` | string |  | The collector, from gohai collector list (required) |",
				)
				s.Contains(get, "## Global flags")
				s.Contains(get, "| `-j, --json` | bool |  | Print JSON |")

				group := read("gohai_collector_spec.md")
				s.Contains(group, "gohai collector spec [command]")
				s.NotContains(group, "## Flags")

				extension := read("spec-extension.md")
				s.Contains(extension, "## Not supported yet")
				s.Contains(extension, `\<vendor>.\<name>`)
				s.Contains(extension, "| `schema` | ")

				s.Contains(read("README.md"), "- [The parts of a collector](spec-collector.md)")
			},
		},
		{
			name: "a directory that cannot be removed is an error",
			fail: "RemoveAll",
			validateFunc: func(_ avfs.VFS, err error) {
				s.EqualError(err, "remove /docs: read-only")
			},
		},
		{
			name: "a directory that cannot be made is an error",
			fail: "MkdirAll",
			validateFunc: func(_ avfs.VFS, err error) {
				s.EqualError(err, "make /docs: read-only")
			},
		},
		{
			name: "a page that cannot be written is an error",
			fail: "WriteFile",
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "write /docs/README.md: disk full")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			mem := memfs.New()
			s.Require().NoError(mem.MkdirAll("/docs", 0o755))
			s.Require().NoError(mem.WriteFile("/docs/stale.md", []byte("old"), 0o644))
			defer cmd.SetHostFS(failDocsFS{VFS: mem, fail: tt.fail})()
			tt.validateFunc(mem, cmd.WriteDocs("/docs"))
		})
	}
}

func (s *DocsPublicTestSuite) TestWriteFlagTable() {
	tests := []struct {
		name         string
		flags        func() *pflag.FlagSet
		validateFunc func(table string)
	}{
		{
			name: "a flag is a row, with its default, and a hidden flag is not",
			flags: func() *pflag.FlagSet {
				fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
				fs.String("shown", "a", "A flag")
				fs.String("secret", "", "A hidden flag")
				s.Require().NoError(fs.MarkHidden("secret"))

				return fs
			},
			validateFunc: func(table string) {
				s.Contains(table, "## Flags\n")
				s.Contains(table, "| `--shown` | string | `a` | A flag |")
				s.NotContains(table, "secret")
			},
		},
		{
			name: "a set of no flag but help writes no table",
			flags: func() *pflag.FlagSet {
				fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
				fs.Bool("help", false, "help for t")

				return fs
			},
			validateFunc: func(table string) {
				s.Empty(table)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var b strings.Builder
			cmd.WriteFlagTable(&b, "Flags", tt.flags())
			tt.validateFunc(b.String())
		})
	}
}
