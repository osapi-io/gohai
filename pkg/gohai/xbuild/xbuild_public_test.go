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

package xbuild_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
	"github.com/osapi-io/gohai/pkg/gohai/xbuild"
)

type XbuildPublicTestSuite struct {
	suite.Suite
}

func TestXbuildPublicTestSuite(t *testing.T) {
	suite.Run(t, new(XbuildPublicTestSuite))
}

func (s *XbuildPublicTestSuite) TestParseWith() {
	tests := []struct {
		name         string
		in           string
		validateFunc func(xbuild.With, error)
	}{
		{
			name: "a package is the latest version",
			in:   "github.com/acme/gohai-raid",
			validateFunc: func(w xbuild.With, err error) {
				s.Require().NoError(err)
				s.Equal(xbuild.With{Package: "github.com/acme/gohai-raid"}, w)
			},
		},
		{
			name: "a package at a version",
			in:   "github.com/acme/gohai-raid@v1.2.0",
			validateFunc: func(w xbuild.With, err error) {
				s.Require().NoError(err)
				s.Equal(xbuild.With{Package: "github.com/acme/gohai-raid", Version: "v1.2.0"}, w)
			},
		},
		{
			name: "a package from a directory",
			in:   "github.com/acme/gohai-raid=../gohai-raid",
			validateFunc: func(w xbuild.With, err error) {
				s.Require().NoError(err)
				s.Equal(xbuild.With{Package: "github.com/acme/gohai-raid", Dir: "../gohai-raid"}, w)
			},
		},
		{
			name: "a directory and a version together are refused",
			in:   "github.com/acme/gohai-raid@v1.2.0=../gohai-raid",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "the directory is the version")
			},
		},
		{
			name: "no directory after = is refused",
			in:   "github.com/acme/gohai-raid=",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "want <package>=<dir>")
			},
		},
		{
			name: "no version after @ is refused",
			in:   "github.com/acme/gohai-raid@",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "want <package>, <package>@<version> or <package>=<dir>")
			},
		},
		{
			name: "a package that is a flag of the go command is refused",
			in:   "-u",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "the package is not an import path")
			},
		},
		{
			name: "a package with a space is refused",
			in:   "a b",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "the package is not an import path")
			},
		},
		{
			name: "a relative package is refused",
			in:   "../x",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "the package is not an import path")
			},
		},
		{
			name: "a package from a directory that is not an import path is refused",
			in:   "-u=../gohai-raid",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "the package is not an import path")
			},
		},
		{
			name: "a version that is a flag is refused",
			in:   "github.com/acme/gohai-raid@-u",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, `the version "-u" is not a version or a query of go get`)
			},
		},
		{
			name: "a version with a newline is refused",
			in:   "github.com/acme/gohai-raid@v1.0.0\nbad",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "is not a version or a query of go get")
			},
		},
		{
			name: "a query of go get is a version",
			in:   "github.com/acme/gohai-raid@latest",
			validateFunc: func(w xbuild.With, err error) {
				s.Require().NoError(err)
				s.Equal("latest", w.Version)
			},
		},
		{
			name: "no package is refused",
			in:   "",
			validateFunc: func(_ xbuild.With, err error) {
				s.ErrorContains(err, "want <package>")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(xbuild.ParseWith(tt.in))
		})
	}
}

func (s *XbuildPublicTestSuite) TestVersion() {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "a release of goreleaser gets its v", in: "1.21.0", want: "v1.21.0"},
		{name: "a module version stays", in: "v1.21.0", want: "v1.21.0"},
		{
			name: "a pseudo-version of a go build from a checkout is no version",
			in:   "v1.20.1-0.20261204051645-21b542fbc5db",
			want: "",
		},
		{name: "a go build from a checkout is no version", in: "(devel)", want: ""},
		{name: "a goreleaser snapshot is no version", in: "0.5.0-SNAPSHOT-abc1234", want: ""},
		{name: "a pre-release is no version", in: "1.2.3-next", want: ""},
		{name: "a version with build metadata is no version", in: "v1.2.3+dirty", want: ""},
		{name: "a short version is no version", in: "v1.2", want: ""},
		{name: "a version with a space is no version", in: "v1.0.0 \n bad", want: ""},
		{name: "a snapshot build is no version", in: "1.20.1.dev", want: ""},
		{name: "no version is no version", in: "", want: ""},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, xbuild.Version(tt.in))
		})
	}
}

// buildLines are the lines of the go command that a build in /build with
// gohai at v1.21.0 and acme.raid from /src/raid runs, and that answer.
func buildLines() map[string]string {
	return map[string]string{
		"go version": "go version go1.27.3 linux/amd64\n",
		"go -C /build mod init gohai.invalid/xbuild": "",
		"go -C /build mod edit -require=github.com/acme/gohai-raid@v0.0.0 " +
			"-replace=github.com/acme/gohai-raid=/src/raid": "",
		"go -C /build get github.com/osapi-io/gohai@v1.21.0": "",
		"go -C /build mod tidy":                              "",
		"go -C /build build -o /out/gohai .":                 "",
	}
}

// failFS is fs whose methods in fail return their error, for the errors of
// a file system that memfs never gives. When temp is set, MkdirTemp makes
// and returns it, so that a test knows the lines of a temporary build.
type failFS struct {
	avfs.VFS
	fail map[string]error
	temp string
}

func (f failFS) Abs(
	path string,
) (string, error) {
	if err := f.fail["Abs "+path]; err != nil {
		return "", err
	}

	return f.VFS.Abs(path)
}

func (f failFS) MkdirTemp(
	dir string,
	pattern string,
) (string, error) {
	if err := f.fail["MkdirTemp"]; err != nil {
		return "", err
	}
	if f.temp != "" {
		return f.temp, f.VFS.MkdirAll(f.temp, 0o700)
	}

	return f.VFS.MkdirTemp(dir, pattern)
}

func (f failFS) MkdirAll(
	path string,
	perm os.FileMode,
) error {
	if err := f.fail["MkdirAll"]; err != nil {
		return err
	}

	return f.VFS.MkdirAll(path, perm)
}

func (f failFS) WriteFile(
	name string,
	data []byte,
	perm os.FileMode,
) error {
	if err := f.fail["WriteFile"]; err != nil {
		return err
	}

	return f.VFS.WriteFile(name, data, perm)
}

func (f failFS) Remove(
	path string,
) error {
	if err := f.fail["Remove "+path]; err != nil {
		return err
	}

	return f.VFS.Remove(path)
}

func (f failFS) RemoveAll(
	path string,
) error {
	if err := f.fail["RemoveAll"]; err != nil {
		return err
	}

	return f.VFS.RemoveAll(path)
}

func (s *XbuildPublicTestSuite) TestBuild() {
	const gohai = "github.com/osapi-io/gohai"
	mainGo := []byte("package main\n\nfunc main() {}\n")
	raid := xbuild.With{Package: "github.com/acme/gohai-raid", Dir: "/src/raid"}
	good := xbuild.Options{
		Module:  gohai,
		Main:    mainGo,
		With:    []xbuild.With{raid},
		Version: "v1.21.0",
		Output:  "/out/gohai",
		Dir:     "/build",
	}
	boom := errors.New("boom")
	tests := []struct {
		name         string
		opts         xbuild.Options
		files        map[string]string
		out          map[string]string
		fail         map[string]string
		fsFail       map[string]error
		temp         string
		validateFunc func(fs avfs.VFS, err error)
	}{
		{
			name: "it writes main.go and extensions.go and runs the go command from mod init to build",
			opts: good,
			files: map[string]string{
				"/src/raid/go.mod": "module github.com/acme/gohai-raid\n\ngo 1.27\n",
			},
			out: buildLines(),
			validateFunc: func(fs avfs.VFS, err error) {
				s.Require().NoError(err)
				b, err := fs.ReadFile("/build/main.go")
				s.Require().NoError(err)
				s.Equal(mainGo, b)
				b, err = fs.ReadFile("/build/extensions.go")
				s.Require().NoError(err)
				s.Contains(string(b), "package main\n")
				s.Contains(string(b), "\t_ \"github.com/acme/gohai-raid\"\n")
			},
		},
		{
			name: "a Dir of an earlier build loses its go.mod and go.sum before mod init",
			opts: good,
			files: map[string]string{
				"/src/raid/go.mod": "module github.com/acme/gohai-raid\n",
				"/build/go.mod":    "module gohai.invalid/xbuild\n",
				"/build/go.sum":    "example.com/old v1.0.0 h1:x=\n",
			},
			out: buildLines(),
			validateFunc: func(fs avfs.VFS, err error) {
				s.Require().NoError(err)
				for _, f := range []string{"/build/go.mod", "/build/go.sum"} {
					_, err := fs.Stat(f)
					s.ErrorIs(err, os.ErrNotExist)
				}
			},
		},
		{
			name:   "a go.mod of an earlier build that cannot be removed is an error",
			opts:   good,
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"Remove /build/go.mod": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "remove the go.mod of an earlier build")
			},
		},
		{
			name: "the last element of the module names the program and its main module",
			opts: xbuild.Options{
				Module:  "github.com/osapi-io/osapi",
				Main:    mainGo,
				With:    good.With,
				Version: "v1.2.0",
				Output:  "/out/osapi",
				Dir:     "/build",
			},
			files: map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out: map[string]string{
				"go version": "",
				"go -C /build mod init osapi.invalid/xbuild": "",
				"go -C /build mod edit -require=github.com/acme/gohai-raid@v0.0.0 " +
					"-replace=github.com/acme/gohai-raid=/src/raid": "",
				"go -C /build get github.com/osapi-io/osapi@v1.2.0": "",
				"go -C /build mod tidy":                             "",
				"go -C /build build -o /out/osapi .":                "",
			},
			validateFunc: func(_ avfs.VFS, err error) {
				s.NoError(err)
			},
		},
		{
			name: "no Module or no Main is refused",
			opts: xbuild.Options{Module: gohai, With: good.With, Version: "v1.21.0"},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "no Module or no Main")
			},
		},
		{
			name: "a package below the module of a directory, a published package and gohai from a directory",
			opts: xbuild.Options{
				Module: gohai,
				Main:   mainGo,
				With: []xbuild.With{
					{Package: "github.com/acme/gohai-raid/raid", Dir: "/src/raid"},
					{Package: "github.com/acme/gohai-raid/cache", Dir: "/src/raid"},
					{Package: "github.com/acme/gohai-tape", Version: "v0.3.0"},
					{Package: "github.com/acme/gohai-disk"},
					{Package: gohai, Dir: "/src/gohai"},
				},
				Output: "/out/gohai",
				Dir:    "/build",
			},
			files: map[string]string{
				"/src/raid/go.mod":  "// The raid extension.\nmodule \"github.com/acme/gohai-raid\"\n",
				"/src/gohai/go.mod": "module github.com/osapi-io/gohai\n",
			},
			out: map[string]string{
				"go version": "",
				"go -C /build mod init gohai.invalid/xbuild": "",
				"go -C /build mod edit -require=github.com/osapi-io/gohai@v0.0.0 " +
					"-replace=github.com/osapi-io/gohai=/src/gohai " +
					"-require=github.com/acme/gohai-raid@v0.0.0 " +
					"-replace=github.com/acme/gohai-raid=/src/raid": "",
				"go -C /build get github.com/acme/gohai-tape@v0.3.0 github.com/acme/gohai-disk": "",
				"go -C /build mod tidy":              "",
				"go -C /build build -o /out/gohai .": "",
			},
			validateFunc: func(fs avfs.VFS, err error) {
				s.Require().NoError(err)
				b, err := fs.ReadFile("/build/extensions.go")
				s.Require().NoError(err)
				s.Contains(string(b), "\t_ \"github.com/acme/gohai-raid/raid\"\n")
				s.Contains(string(b), "\t_ \"github.com/acme/gohai-raid/cache\"\n")
				s.NotContains(string(b), "_ \"github.com/osapi-io/gohai\"")
			},
		},
		{
			name: "with no Dir, it builds in a temporary directory, and removes it",
			opts: xbuild.Options{
				Module:  gohai,
				Main:    mainGo,
				With:    good.With,
				Version: "v1.21.0",
				Output:  "/out/gohai",
			},
			files: map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:   map[string]string{"go version": ""},
			validateFunc: func(fs avfs.VFS, err error) {
				s.ErrorContains(err, "go mod init gohai.invalid/xbuild")
				entries, rerr := fs.ReadDir(fs.TempDir())
				s.Require().NoError(rerr)
				s.Empty(entries)
			},
		},
		{
			name: "a development build with no version of gohai is refused",
			opts: xbuild.Options{
				Module: gohai,
				Main:   mainGo,
				With:   good.With,
				Output: "/out/gohai",
			},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, xbuild.ErrNoVersion)
				s.ErrorContains(err, "this gohai is a development or snapshot build")
				s.ErrorContains(
					err,
					"give --with github.com/osapi-io/gohai=<dir> for a checkout of gohai",
				)
			},
		},
		{
			name: "no extension is refused",
			opts: xbuild.Options{
				Module:  gohai,
				Main:    mainGo,
				Version: "v1.21.0",
				Output:  "/out/gohai",
			},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "no extension: give --with <package>")
			},
		},
		{
			name: "no go command tells where to get Go",
			opts: good,
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(
					err,
					"gohai xbuild runs the go command: install Go from https://go.dev/dl",
				)
			},
		},
		{
			name: "a directory with no go.mod is refused",
			opts: good,
			out:  map[string]string{"go version": ""},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "--with github.com/acme/gohai-raid=/src/raid: read the go.mod")
			},
		},
		{
			name:  "a go.mod with no module line is refused",
			opts:  good,
			files: map[string]string{"/src/raid/go.mod": "go 1.27\n"},
			out:   map[string]string{"go version": ""},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "the go.mod has no module line")
			},
		},
		{
			name:  "a directory whose module does not hold the package is refused",
			opts:  good,
			files: map[string]string{"/src/raid/go.mod": "module github.com/acme/other\n"},
			out:   map[string]string{"go version": ""},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "the module of the directory is github.com/acme/other")
			},
		},
		{
			name:   "a directory with no absolute path is an error",
			opts:   good,
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"Abs /src/raid": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "--with github.com/acme/gohai-raid=/src/raid")
			},
		},
		{
			name:   "an output with no absolute path is an error",
			opts:   good,
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"Abs /out/gohai": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "the output /out/gohai")
			},
		},
		{
			name: "a temporary directory that cannot be made is an error",
			opts: xbuild.Options{
				Module:  gohai,
				Main:    mainGo,
				With:    good.With,
				Version: "v1.21.0",
				Output:  "/out/gohai",
			},
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"MkdirTemp": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "make the build directory")
			},
		},
		{
			name:   "a kept directory that cannot be made is an error",
			opts:   good,
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"MkdirAll": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "make the build directory")
			},
		},
		{
			name:   "a main.go that cannot be written is an error",
			opts:   good,
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"WriteFile": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "write main.go")
			},
		},
		{
			name:  "a step of the go command that fails names the step",
			opts:  good,
			files: map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:   buildLines(),
			fail:  map[string]string{"go -C /build mod tidy": "missing module"},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "go mod tidy")
				s.ErrorContains(err, "missing module")
			},
		},
		{
			name: "a temporary directory that cannot be removed is an error of a build that worked",
			opts: xbuild.Options{
				Module:  gohai,
				Main:    mainGo,
				With:    good.With,
				Version: "v1.21.0",
				Output:  "/out/gohai",
			},
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    buildLines(),
			fsFail: map[string]error{"RemoveAll": boom},
			temp:   "/build",
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorIs(err, boom)
				s.ErrorContains(err, "remove the build directory")
			},
		},
		{
			name: "a build that failed keeps its own error when the removal fails too",
			opts: xbuild.Options{
				Module:  gohai,
				Main:    mainGo,
				With:    good.With,
				Version: "v1.21.0",
				Output:  "/out/gohai",
			},
			files:  map[string]string{"/src/raid/go.mod": "module github.com/acme/gohai-raid\n"},
			out:    map[string]string{"go version": ""},
			fsFail: map[string]error{"RemoveAll": boom},
			validateFunc: func(_ avfs.VFS, err error) {
				s.ErrorContains(err, "go mod init")
				s.NotErrorIs(err, boom)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := avfs.VFS(
				failFS{VFS: sourcetest.FS(s.T(), tt.files), fail: tt.fsFail, temp: tt.temp},
			)
			cmds := sourcetest.Commands{Out: tt.out, Err: map[string]error{}}
			for line, msg := range tt.fail {
				cmds.Err[line] = errors.New(msg)
			}
			err := xbuild.Build(context.Background(), fs, cmds.Runner(s.T()), tt.opts)
			tt.validateFunc(fs, err)
		})
	}
}
