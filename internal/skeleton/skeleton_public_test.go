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

package skeleton_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/stretchr/testify/suite"

	gohaicmd "github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/skeleton"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type SkeletonPublicTestSuite struct {
	suite.Suite
}

func TestSkeletonPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SkeletonPublicTestSuite))
}

// absFail is fs whose Abs fails, an error that memfs never gives.
type absFail struct {
	avfs.VFS
}

func (absFail) Abs(
	string,
) (string, error) {
	return "", errors.New("no working directory")
}

// writeFail is fs whose WriteFile fails for name.
type writeFail struct {
	avfs.VFS
	name string
}

func (w writeFail) WriteFile(
	name string,
	data []byte,
	perm os.FileMode,
) error {
	if name == w.name {
		return errors.New("disk full")
	}

	return w.VFS.WriteFile(name, data, perm)
}

// mkdirFail is fs whose MkdirAll fails.
type mkdirFail struct {
	avfs.VFS
}

func (mkdirFail) MkdirAll(
	string,
	os.FileMode,
) error {
	return errors.New("read-only")
}

func (s *SkeletonPublicTestSuite) TestWrite() {
	raid := skeleton.Options{
		Name:         "acme.raid",
		Module:       "github.com/acme/gohai-raid",
		GoVersion:    "1.27.3",
		GohaiVersion: "v1.21.0",
	}
	read := func(fs avfs.VFS, path string) string {
		b, err := fs.ReadFile(path)
		s.Require().NoError(err)

		return string(b)
	}
	tests := []struct {
		name         string
		opts         skeleton.Options
		files        map[string]string
		wrap         func(avfs.VFS) avfs.VFS
		validateFunc func(fs avfs.VFS, written []string, err error)
	}{
		{
			name: "it writes the module, the extension, its test and a README",
			opts: raid,
			validateFunc: func(fs avfs.VFS, written []string, err error) {
				s.Require().NoError(err)
				s.Equal([]string{
					"/ext/go.mod", "/ext/raid.go", "/ext/raid_public_test.go", "/ext/README.md",
				}, written)
				s.Equal(
					"module github.com/acme/gohai-raid\n\ngo 1.27.3\n\n"+
						"require github.com/osapi-io/gohai v1.21.0\n",
					read(fs, "/ext/go.mod"),
				)
				src := read(fs, "/ext/raid.go")
				s.Contains(src, "package raid\n")
				s.Contains(
					src,
					`var Raid = collector.New("acme.raid", collector.CategoryMisc, collect)`,
				)
				s.Contains(src, "gohai.Register(Raid)")
				s.Contains(src, `const path = "/etc/acme/raid.conf"`)
				test := read(fs, "/ext/raid_public_test.go")
				s.Contains(test, "package raid_test\n")
				s.Contains(test, `raid "github.com/acme/gohai-raid"`)
				s.Contains(test, "raid.Raid.From(facts)")
				s.Contains(test, "extensiontest.Check(t, raid.Raid)")
				s.Contains(
					read(fs, "/ext/README.md"),
					"gohai xbuild --with github.com/acme/gohai-raid=.",
				)
			},
		},
		{
			name: "a checkout of gohai is a replace, and no Go version is no go directive",
			opts: skeleton.Options{
				Name:     "acme.disk-cache",
				Module:   "example.com/cache",
				GohaiDir: "/src/gohai",
			},
			validateFunc: func(fs avfs.VFS, written []string, err error) {
				s.Require().NoError(err)
				s.Contains(written, "/ext/diskcache.go")
				s.Equal(
					"module example.com/cache\n\n"+
						"require github.com/osapi-io/gohai v0.0.0\n\n"+
						"replace github.com/osapi-io/gohai => /src/gohai\n",
					read(fs, "/ext/go.mod"),
				)
				s.Contains(read(fs, "/ext/diskcache.go"), "var DiskCache = collector.New")
			},
		},
		{
			name: "a name that starts with a digit gets an x",
			opts: skeleton.Options{
				Name:         "acme.9p",
				Module:       "example.com/ninep",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []string, err error) {
				s.Require().NoError(err)
				src := read(fs, "/ext/x9p.go")
				s.Contains(src, "package x9p\n")
				s.Contains(src, "var X9p = collector.New")
			},
		},
		{
			name: "a name that is not <vendor>.<name> is refused",
			opts: skeleton.Options{
				Name:         "raid",
				Module:       "example.com/raid",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(_ avfs.VFS, _ []string, err error) {
				s.ErrorContains(err, `the name "raid" is not <vendor>.<name>`)
			},
		},
		{
			name: "no module path is refused",
			opts: skeleton.Options{Name: "acme.raid", GohaiVersion: "v1.21.0"},
			validateFunc: func(_ avfs.VFS, _ []string, err error) {
				s.ErrorContains(err, "no module path: give --module")
			},
		},
		{
			name: "a module path that is not one is refused",
			opts: skeleton.Options{
				Name: "acme.raid", Module: "-u bad", GohaiVersion: "v1.21.0",
			},
			validateFunc: func(_ avfs.VFS, written []string, err error) {
				s.ErrorContains(err, `the module path "-u bad" is not a module path`)
				s.Empty(written)
			},
		},
		{
			name: "a gohai version with a newline is refused, so it cannot add to go.mod",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GohaiVersion: "v1.0.0 \n bad",
			},
			validateFunc: func(_ avfs.VFS, written []string, err error) {
				s.ErrorContains(
					err,
					`--gohai-version "v1.0.0 \n bad" is not the version of a gohai release`,
				)
				s.Empty(written)
			},
		},
		{
			name: "a pseudo-version of gohai is refused, with the hint of a checkout",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GohaiVersion: "v1.20.1-0.20261204051645-21b542fbc5db",
			},
			validateFunc: func(_ avfs.VFS, written []string, err error) {
				s.ErrorContains(err, "give --gohai-dir for a checkout of gohai")
				s.Empty(written)
			},
		},
		{
			name: "no version and no checkout of gohai is refused",
			opts: skeleton.Options{Name: "acme.raid", Module: "example.com/raid"},
			validateFunc: func(_ avfs.VFS, _ []string, err error) {
				s.ErrorIs(err, skeleton.ErrNoVersion)
			},
		},
		{
			name:  "a directory that is not empty is refused, and keeps its files",
			opts:  raid,
			files: map[string]string{"/ext/main.go": "package main\n"},
			validateFunc: func(fs avfs.VFS, _ []string, err error) {
				s.ErrorContains(err, "/ext is not empty")
				s.Equal("package main\n", read(fs, "/ext/main.go"))
			},
		},
		{
			name: "a checkout with no absolute path is an error",
			opts: skeleton.Options{
				Name:     "acme.raid",
				Module:   "example.com/raid",
				GohaiDir: "gohai",
			},
			wrap: func(fs avfs.VFS) avfs.VFS { return absFail{VFS: fs} },
			validateFunc: func(_ avfs.VFS, _ []string, err error) {
				s.ErrorContains(err, "the checkout of gohai gohai: no working directory")
			},
		},
		{
			name: "a directory that cannot be made is an error",
			opts: raid,
			wrap: func(fs avfs.VFS) avfs.VFS { return mkdirFail{VFS: fs} },
			validateFunc: func(_ avfs.VFS, _ []string, err error) {
				s.ErrorContains(err, "make /ext: read-only")
			},
		},
		{
			name: "a file that cannot be written is an error, with the files that were",
			opts: raid,
			wrap: func(fs avfs.VFS) avfs.VFS { return writeFail{VFS: fs, name: "/ext/raid.go"} },
			validateFunc: func(_ avfs.VFS, written []string, err error) {
				s.ErrorContains(err, "write /ext/raid.go: disk full")
				s.Equal([]string{"/ext/go.mod"}, written)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := sourcetest.FS(s.T(), tt.files)
			if tt.wrap != nil {
				fs = tt.wrap(fs)
			}
			written, err := skeleton.Write(fs, "/ext", tt.opts)
			tt.validateFunc(fs, written, err)
		})
	}
}

// TestWriteBuildsAndTests writes a skeleton against this checkout of gohai,
// and runs go mod tidy, go vet and go test in it. It needs the go command,
// which runs this test, so -short skips it.
func (s *SkeletonPublicTestSuite) TestWriteBuildsAndTests() {
	if testing.Short() {
		s.T().Skip("runs the go command on a new module")
	}
	if _, err := exec.LookPath("go"); err != nil {
		s.T().Skip("no go command on PATH")
	}
	root, err := filepath.Abs("../..")
	s.Require().NoError(err)
	dir := filepath.Join(s.T().TempDir(), "acme-raid")
	_, err = skeleton.Write(osfs.NewWithNoIdm(), dir, skeleton.Options{
		Name:     "acme.raid",
		Module:   "example.com/acme/gohai-raid",
		GohaiDir: root,
	})
	s.Require().NoError(err)
	for _, args := range [][]string{{"mod", "tidy"}, {"vet", "./..."}, {"test", "./..."}} {
		cmd := exec.CommandContext(context.Background(), "go", args...)
		cmd.Dir = dir
		// GODEBUG of the test, such as fips140=only, is not for the go
		// command, and a go.work of the user is not for the new module.
		cmd.Env = append(os.Environ(), "GODEBUG=", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		s.T().Log(string(out))
		s.Require().NoError(err)
	}

	// Build a gohai binary with the new extension, and run what a person
	// runs next: the rules, a collect, and the schema of its facts, which
	// builds the schema of the extension's fact.
	s.T().Setenv("GODEBUG", "")
	s.T().Setenv("GOWORK", "off")
	bin := filepath.Join(s.T().TempDir(), "gohai")
	var errOut bytes.Buffer
	code := gohaicmd.Execute(context.Background(), []string{
		"xbuild",
		"--with", "github.com/osapi-io/gohai=" + root,
		"--with", "example.com/acme/gohai-raid=" + dir,
		"-o", bin,
	}, bytes.NewReader(nil), io.Discard, &errOut)
	s.T().Log(errOut.String())
	s.Require().Zero(code)
	run := func(stdin []byte, args ...string) []byte {
		cmd := exec.CommandContext(context.Background(), bin, args...)
		cmd.Stdin = bytes.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		s.T().Log(string(out))
		s.Require().NoError(err, "gohai %v", args)

		return out
	}
	s.Contains(string(run(nil, "extension", "validate")), "Each extension passes each rule.")
	facts := run(nil, "collect", "--no-defaults", "--collector.acme.raid")
	run(facts, "validate")
}
