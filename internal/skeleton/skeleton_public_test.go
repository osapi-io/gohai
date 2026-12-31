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
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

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

// mkdirTempFail is a host whose MkdirTemp fails.
type mkdirTempFail struct {
	avfs.VFS
}

func (mkdirTempFail) MkdirTemp(
	string,
	string,
) (string, error) {
	return "", errors.New("no temporary directory")
}

// readFail is a host whose ReadFile fails.
type readFail struct {
	avfs.VFS
}

func (readFail) ReadFile(
	string,
) ([]byte, error) {
	return nil, errors.New("bad sector")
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
	paths := func(files []skeleton.File) []string {
		out := make([]string, 0, len(files))
		for _, f := range files {
			out = append(out, f.Path+" "+string(f.Owner)+" "+f.Status)
		}

		return out
	}
	tests := []struct {
		name         string
		opts         skeleton.Options
		files        map[string]string
		wrap         func(avfs.VFS) avfs.VFS
		validateFunc func(fs avfs.VFS, files []skeleton.File, err error)
	}{
		{
			name: "it renders the module, its code and the seeded files, with the owner of each",
			opts: raid,
			validateFunc: func(fs avfs.VFS, files []skeleton.File, err error) {
				s.Require().NoError(err)
				s.Equal([]string{
					"/ext/.github/dependabot.yml seeded created",
					"/ext/.github/workflows/test.yml seeded created",
					"/ext/.gitignore seeded created",
					"/ext/.golangci.yml seeded created",
					"/ext/AGENTS.md seeded created",
					"/ext/README.md seeded created",
					"/ext/go.mod author created",
					"/ext/raid.go author created",
					"/ext/raid_public_test.go author created",
				}, paths(files))
				s.Equal(
					"module github.com/acme/gohai-raid\n\ngo 1.27.3\n\n"+
						"require github.com/osapi-io/gohai v1.21.0\n\n"+
						"tool github.com/osapi-io/gohai\n",
					read(fs, "/ext/go.mod"),
				)
				src := read(fs, "/ext/raid.go")
				s.Contains(src, "package raid\n")
				s.Contains(
					src,
					"var Raid = collector.New(\n\t\"acme.raid\",\n\tcollector.CategoryMisc,\n\tcollect,\n\tcollector.Unprivileged(),\n",
				)
				s.Contains(src, "goes here in\n\t// collector.ContentReads.")
				s.Contains(src, "gohai.Register(Raid)")
				s.Contains(src, `const path = "/etc/acme/raid.conf"`)
				test := read(fs, "/ext/raid_public_test.go")
				s.Contains(test, "package raid_test\n")
				s.Contains(test, `raid "github.com/acme/gohai-raid"`)
				s.Contains(test, "raid.Raid.From(facts)")
				s.Contains(test, "extensiontest.Check(t, raid.Raid)")
				s.Contains(read(fs, "/ext/AGENTS.md"), "the gohai extension acme.raid")
				s.Contains(
					read(fs, "/ext/README.md"),
					"go tool gohai xbuild --with github.com/acme/gohai-raid=.",
				)
			},
		},
		{
			name:  "a seeded file that is there stays, and the others are written",
			opts:  raid,
			files: map[string]string{"/ext/AGENTS.md": "# Our rules\n", "/ext/notes.txt": "mine\n"},
			validateFunc: func(fs avfs.VFS, files []skeleton.File, err error) {
				s.Require().NoError(err)
				s.Contains(paths(files), "/ext/AGENTS.md seeded kept")
				s.Contains(paths(files), "/ext/raid.go author created")
				s.Equal("# Our rules\n", read(fs, "/ext/AGENTS.md"))
				s.Equal("mine\n", read(fs, "/ext/notes.txt"))
			},
		},
		{
			name:  "an author file that is there is refused, and nothing is written",
			opts:  raid,
			files: map[string]string{"/ext/raid.go": "package mine\n"},
			validateFunc: func(fs avfs.VFS, files []skeleton.File, err error) {
				s.ErrorContains(err, "/ext/raid.go is there: create writes a new extension")
				var bad *skeleton.OptionError
				s.NotErrorAs(err, &bad)
				s.Empty(files)
				s.Equal("package mine\n", read(fs, "/ext/raid.go"))
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "a checkout of gohai is a replace, and no Go version is no go directive",
			opts: skeleton.Options{
				Name:      "acme.disk-cache",
				Module:    "example.com/cache",
				GohaiPath: "/src/gohai",
			},
			validateFunc: func(fs avfs.VFS, files []skeleton.File, err error) {
				s.Require().NoError(err)
				s.Contains(paths(files), "/ext/diskcache.go author created")
				s.Equal(
					"module example.com/cache\n\n"+
						"require github.com/osapi-io/gohai v0.0.0\n\n"+
						"replace github.com/osapi-io/gohai => /src/gohai\n\n"+
						"tool github.com/osapi-io/gohai\n",
					read(fs, "/ext/go.mod"),
				)
				s.Contains(read(fs, "/ext/diskcache.go"), "var DiskCache = collector.New")
			},
		},
		{
			name: "a checkout with a space in its path is quoted in go.mod",
			opts: skeleton.Options{
				Name:      "acme.raid",
				Module:    "example.com/raid",
				GohaiPath: "/src/my gohai",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.Require().NoError(err)
				s.Contains(
					read(fs, "/ext/go.mod"),
					`replace github.com/osapi-io/gohai => "/src/my gohai"`,
				)
			},
		},
		{
			name: "a name that starts with a digit gets an x",
			opts: skeleton.Options{
				Name:         "acme.9p",
				Module:       "example.com/ninep",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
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
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, `the name "raid" is not <vendor>.<name>`)
			},
		},
		{
			name: "the name acme.func is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.func",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.func" makes the package func, which is a keyword of Go`,
				)
				s.ErrorContains(err, "give another name, such as acme.func-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.type is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.type",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.type" makes the package type, which is a keyword of Go`,
				)
				s.ErrorContains(err, "give another name, such as acme.type-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.go is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.go",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.go" makes the package go, which is a keyword of Go`,
				)
				s.ErrorContains(err, "give another name, such as acme.go-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.init is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.init",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.init" makes the package init, which Go does not allow as the name of a package`,
				)
				s.ErrorContains(err, "give another name, such as acme.init-fact")
				var bad *skeleton.OptionError
				s.ErrorAs(err, &bad)
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.string is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.string",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.string" makes the package string, which is a name that Go declares`,
				)
				s.ErrorContains(err, "give another name, such as acme.string-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.main is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.main",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.main" makes the package main, which is the package of a program`,
				)
				s.ErrorContains(err, "give another name, such as acme.main-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.context is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.context",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.context" makes the package context, which is the name of context, which context_public_test.go imports with it`,
				)
				s.ErrorContains(err, "give another name, such as acme.context-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "the name acme.info is refused, as its code would not build",
			opts: skeleton.Options{
				Name:         "acme.info",
				Module:       "example.com/x",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(fs avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`the name "acme.info" makes the Go name Info, which the skeleton declares`,
				)
				s.ErrorContains(err, "give another name, such as acme.info-fact")
				_, statErr := fs.Stat("/ext/go.mod")
				s.Error(statErr)
			},
		},
		{
			name: "no module path is refused",
			opts: skeleton.Options{Name: "acme.raid", GohaiVersion: "v1.21.0"},
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, "no module path: give --module")
			},
		},
		{
			name: "a module path that is not one is refused",
			opts: skeleton.Options{
				Name: "acme.raid", Module: "-u bad", GohaiVersion: "v1.21.0",
			},
			validateFunc: func(_ avfs.VFS, files []skeleton.File, err error) {
				s.ErrorContains(err, `the module path "-u bad" is not a module path`)
				s.Empty(files)
			},
		},
		{
			name: "a gohai version with a newline is refused, so it cannot add to go.mod",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GohaiVersion: "v1.0.0 \n bad",
			},
			validateFunc: func(_ avfs.VFS, files []skeleton.File, err error) {
				s.ErrorContains(
					err,
					`--gohai-version "v1.0.0 \n bad" is not the version of a gohai release`,
				)
				s.Empty(files)
			},
		},
		{
			name: "a pseudo-version of gohai is refused, with the hint of a checkout",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GohaiVersion: "v1.20.1-0.20261204051645-21b542fbc5db",
			},
			validateFunc: func(_ avfs.VFS, files []skeleton.File, err error) {
				s.ErrorContains(err, "give --gohai-path for a checkout of gohai")
				s.Empty(files)
			},
		},
		{
			name: "a Go version that is not one is refused, so it cannot add to go.mod",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GoVersion:    "1.27\nreplace x => y",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, "is not one, such as 1.27.3")
			},
		},
		{
			name: "a Go version with one part, or an empty part, is refused",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GoVersion:    "1..3",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, `the Go version "1..3" is not one`)
			},
		},
		{
			name: "a Go version of one number is refused",
			opts: skeleton.Options{
				Name:         "acme.raid",
				Module:       "github.com/acme/gohai-raid",
				GoVersion:    "1",
				GohaiVersion: "v1.21.0",
			},
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, `the Go version "1" is not one`)
			},
		},
		{
			name: "no version and no checkout of gohai is refused",
			opts: skeleton.Options{Name: "acme.raid", Module: "example.com/raid"},
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorIs(err, skeleton.ErrNoVersion)
			},
		},
		{
			name: "a checkout with a line break in its path is refused",
			opts: skeleton.Options{
				Name:      "acme.raid",
				Module:    "example.com/raid",
				GohaiPath: "/src/gohai\nreplace x => y",
			},
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, "has a line break")
			},
		},
		{
			name: "a checkout with no absolute path is an error",
			opts: skeleton.Options{
				Name:      "acme.raid",
				Module:    "example.com/raid",
				GohaiPath: "gohai",
			},
			wrap: func(fs avfs.VFS) avfs.VFS { return absFail{VFS: fs} },
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, "the checkout of gohai gohai: no working directory")
			},
		},
		{
			name: "a directory that cannot be made is an error",
			opts: raid,
			wrap: func(fs avfs.VFS) avfs.VFS { return mkdirFail{VFS: fs} },
			validateFunc: func(_ avfs.VFS, _ []skeleton.File, err error) {
				s.ErrorContains(err, "make /ext/.github: read-only")
			},
		},
		{
			name: "a file that cannot be written is an error, with the files that were",
			opts: raid,
			wrap: func(fs avfs.VFS) avfs.VFS { return writeFail{VFS: fs, name: "/ext/go.mod"} },
			validateFunc: func(_ avfs.VFS, files []skeleton.File, err error) {
				s.ErrorContains(err, "write /ext/go.mod: disk full")
				s.Len(files, 6)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := sourcetest.FS(s.T(), tt.files)
			if tt.wrap != nil {
				fs = tt.wrap(fs)
			}
			files, err := skeleton.Write(fs, "/ext", tt.opts)
			tt.validateFunc(fs, files, err)
		})
	}
}

func (s *SkeletonPublicTestSuite) TestWriteRenderFails() {
	defer skeleton.SetRender(func(skeleton.Data) (map[string][]byte, error) {
		return nil, errors.New("no temporary directory")
	})()
	_, err := skeleton.Write(sourcetest.FS(s.T(), nil), "/ext", skeleton.Options{
		Name: "acme.raid", Module: "example.com/raid", GohaiVersion: "v1.21.0",
	})
	s.ErrorContains(err, "no temporary directory")
}

func (s *SkeletonPublicTestSuite) TestWriteChecksTheNames() {
	tests := []struct {
		name         string
		code         string
		validateFunc func(err error)
	}{
		{
			name: "a rendered Go file that does not parse is an error",
			code: "package raid\n\nfunc {\n",
			validateFunc: func(err error) {
				s.ErrorContains(err, "read the code of the skeleton: raid.go:3:6")
			},
		},
		{
			name: "a function with the Go name of the extension is a clash",
			code: "package raid\n\nvar Raid = 1\n\nfunc Raid() {}\n",
			validateFunc: func(err error) {
				s.ErrorContains(err, "makes the Go name Raid, which the skeleton declares")
			},
		},
		{
			name: "a method with the Go name of the extension is not a clash",
			code: "package raid\n\nvar Raid = 1\n\ntype T int\n\nfunc (T) Raid() {}\n",
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer skeleton.SetRender(func(skeleton.Data) (map[string][]byte, error) {
				return map[string][]byte{
					"raid.go":   []byte(tt.code),
					"README.md": []byte("# r\n"),
				}, nil
			})()
			_, err := skeleton.Write(sourcetest.FS(s.T(), nil), "/ext", skeleton.Options{
				Name: "acme.raid", Module: "example.com/raid", GohaiVersion: "v1.21.0",
			})
			tt.validateFunc(err)
		})
	}
}

func (s *SkeletonPublicTestSuite) TestCheckImports() {
	imports := func(paths ...string) *ast.File {
		file := &ast.File{}
		for _, p := range paths {
			file.Imports = append(file.Imports, &ast.ImportSpec{
				Path: &ast.BasicLit{Kind: token.STRING, Value: p},
			})
		}

		return file
	}
	d := skeleton.Data{Name: "acme.raid", Module: "example.com/raid", Package: "raid"}
	tests := []struct {
		name         string
		file         *ast.File
		validateFunc func(error)
	}{
		{
			name: "an import of the name of the package, with the package, is a clash",
			file: imports(`"example.com/raid"`, `"example.com/other/raid"`),
			validateFunc: func(err error) {
				s.ErrorContains(
					err,
					"which is the name of example.com/other/raid, which raid.go imports",
				)
			},
		},
		{
			name: "an import of the name of the package, without the package, is no clash",
			file: imports(`"example.com/other/raid"`),
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "an import path that is not a quoted string is an error",
			file: imports(`example.com/raid`),
			validateFunc: func(err error) {
				s.ErrorContains(err, "read the import example.com/raid of raid.go")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(skeleton.CheckImports(tt.file, "raid.go", d))
		})
	}
}

func (s *SkeletonPublicTestSuite) TestRender() {
	data := skeleton.Data{
		Name: "acme.raid", Module: "example.com/raid", Package: "raid", Ident: "Raid",
		Path: "/etc/acme/raid.conf", Gohai: skeleton.Module, GohaiVersion: "v1.21.0",
	}
	tests := []struct {
		name         string
		host         func() avfs.VFS
		tmpl         fs.FS
		validateFunc func(map[string][]byte, error)
	}{
		{
			name: "the template renders each file, with .tmpl removed from its name",
			host: func() avfs.VFS { return osfs.NewWithNoIdm() },
			tmpl: skeleton.Template(),
			validateFunc: func(out map[string][]byte, err error) {
				s.Require().NoError(err)
				s.Contains(out, "raid.go")
				s.Contains(out, ".github/workflows/test.yml")
				s.NotContains(out, "go.mod.tmpl")
			},
		},
		{
			name: "no temporary directory is an error",
			host: func() avfs.VFS { return mkdirTempFail{VFS: osfs.NewWithNoIdm()} },
			tmpl: skeleton.Template(),
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "make the directory to render in: no temporary directory")
			},
		},
		{
			name: "a template that does not parse is an error",
			host: func() avfs.VFS { return osfs.NewWithNoIdm() },
			tmpl: fstest.MapFS{"bad.txt.tmpl": {Data: []byte("{{ .Name")}},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "render the skeleton")
			},
		},
		{
			name: "a rendered file that cannot be read is an error",
			host: func() avfs.VFS { return readFail{VFS: osfs.NewWithNoIdm()} },
			tmpl: skeleton.Template(),
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "read the skeleton: bad sector")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(skeleton.RenderWith(tt.host(), tt.tmpl, data))
		})
	}
}

func (s *SkeletonPublicTestSuite) TestRenderUsesTheEmbeddedTemplate() {
	out, err := skeleton.Render(skeleton.Data{
		Name: "acme.raid", Module: "example.com/raid", Package: "raid", Ident: "Raid",
		Path: "/etc/acme/raid.conf", Gohai: skeleton.Module, GohaiVersion: "v1.21.0",
	})
	s.Require().NoError(err)
	s.Contains(string(out["raid_public_test.go"]), "extensiontest.Check(t, raid.Raid)")
}

func (s *SkeletonPublicTestSuite) TestOwnerOf() {
	for path, want := range map[string]skeleton.Owner{
		"go.mod":                     skeleton.Author,
		"raid.go":                    skeleton.Author,
		"raid_public_test.go":        skeleton.Author,
		"README.md":                  skeleton.Seeded,
		".github/workflows/test.yml": skeleton.Seeded,
		".github/dependabot.yml":     skeleton.Seeded,
	} {
		s.Equal(want, skeleton.OwnerOf(path), path)
	}
}

// TestCreateBuildsAndTests runs gohai extension create against this checkout of
// gohai, as a person does: in a new directory, then in a repository that
// has its own AGENTS.md. Then it runs what the person runs next in the
// module, with no change to it: go vet, go test, go tool gohai, and a gohai
// binary that gohai xbuild builds with the extension. It needs the go
// command, which runs this test, so -short skips it.
// TestTemplatePinsAgree keeps the pins of the template with gohai's own:
// each action of the CI workflow of the template is the one that gohai's
// workflows use, and its golangci-lint is the version of gohai's go.mod.
// Dependabot bumps gohai's pins, and the actions of the template with
// them. It cannot bump the lint of a go run, so this test fails the bump
// of golangci-lint until the template has the new version too.
func (s *SkeletonPublicTestSuite) TestTemplatePinsAgree() {
	host := osfs.NewWithNoIdm()
	root, err := filepath.Abs("../..")
	s.Require().NoError(err)
	uses := regexp.MustCompile(`uses: ([\w.-]+/[\w.-]+)@(\S+ # \S+)`)
	gohaiPins := map[string]string{}
	workflows, err := host.ReadDir(filepath.Join(root, ".github", "workflows"))
	s.Require().NoError(err)
	files := make([]string, 0, 1+len(workflows))
	files = append(files, filepath.Join(root, ".github", "actions", "setup", "action.yml"))
	for _, w := range workflows {
		files = append(files, filepath.Join(root, ".github", "workflows", w.Name()))
	}
	for _, f := range files {
		b, err := host.ReadFile(f)
		s.Require().NoError(err)
		for _, m := range uses.FindAllStringSubmatch(string(b), -1) {
			gohaiPins[m[1]] = m[2]
		}
	}
	tmpl, err := fs.ReadFile(skeleton.Template(), ".github/workflows/test.yml")
	s.Require().NoError(err)
	pins := uses.FindAllStringSubmatch(string(tmpl), -1)
	s.Require().NotEmpty(pins)
	for _, m := range pins {
		s.Equal(gohaiPins[m[1]], m[2], "the pin of %s in the template", m[1])
	}

	goMod, err := host.ReadFile(filepath.Join(root, "go.mod"))
	s.Require().NoError(err)
	want := regexp.MustCompile(`github\.com/golangci/golangci-lint/v2 (v\S+)`).
		FindStringSubmatch(string(goMod))
	s.Require().Len(want, 2)
	got := regexp.MustCompile(`golangci-lint@(v\S+)`).FindStringSubmatch(string(tmpl))
	s.Require().Len(got, 2)
	s.Equal(want[1], got[1], "the golangci-lint of the template")
}

func (s *SkeletonPublicTestSuite) TestCreateBuildsAndTests() {
	if testing.Short() {
		s.T().Skip("runs the go command on a new module")
	}
	if _, err := exec.LookPath("go"); err != nil {
		s.T().Skip("no go command on PATH")
	}
	root, err := filepath.Abs("../..")
	s.Require().NoError(err)
	// GODEBUG of the test, such as fips140=only, is not for the go command,
	// and a go.work of the user is not for the new module.
	s.T().Setenv("GODEBUG", "")
	s.T().Setenv("GOWORK", "off")
	gohai := func(args ...string) string {
		var out, errOut bytes.Buffer
		code := gohaicmd.Execute(
			context.Background(),
			gohaicmd.New(),
			args,
			bytes.NewReader(nil),
			&out,
			&errOut,
		)
		s.T().Log(out.String(), errOut.String())
		s.Require().Zero(code, "gohai %v", args)

		return out.String()
	}
	goIn := func(dir string, args ...string) (string, error) {
		cmd := exec.CommandContext(context.Background(), "go", args...)
		cmd.Dir = dir

		out, err := cmd.CombinedOutput()
		s.T().Log(string(out))

		return string(out), err
	}

	host := osfs.NewWithNoIdm()
	dir := filepath.Join(s.T().TempDir(), "acme-thing")
	gohai("extension", "create", "--name", "acme.thing", "--dir", dir, "--gohai-path", root)
	for _, args := range [][]string{{"vet", "./..."}, {"test", "./..."}} {
		_, err := goIn(dir, args...)
		s.Require().NoError(err, "go %v", args)
	}
	spec, err := goIn(dir, "tool", "gohai", "extension", "spec", "get")
	s.Require().NoError(err)
	s.Contains(spec, "collector.New(name, category, collect, opts...)")
	agents, err := host.ReadFile(filepath.Join(dir, "AGENTS.md"))
	s.Require().NoError(err)
	s.Contains(string(agents), "the gohai extension acme.thing")
	s.Contains(string(agents), "<!-- gohai:begin -->")
	claude, err := host.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	s.Require().NoError(err)
	s.Contains(string(claude), "@AGENTS.md")

	// The managed files agree with the gohai of go.mod, until a person
	// changes one.
	check := []string{
		"tool",
		"gohai",
		"skill",
		"install",
		"--tool",
		"claude",
		"--tool",
		"codex",
		"--check",
	}
	_, err = goIn(dir, check...)
	s.Require().NoError(err)

	// Each step of the CI workflow of the module passes as create wrote it:
	// its test, its lint with the lint config of the template, and its
	// check of the managed files.
	workflow, err := host.ReadFile(filepath.Join(dir, ".github", "workflows", "test.yml"))
	s.Require().NoError(err)
	steps := regexp.MustCompile(`(?m)^\s+run: (.+)$`).FindAllStringSubmatch(string(workflow), -1)
	s.Require().NotEmpty(steps)
	for _, step := range steps {
		cmd := exec.CommandContext(context.Background(), "sh", "-c", step[1])
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		s.T().Log(string(out))
		s.Require().NoError(err, "the CI step %q", step[1])
	}

	skill := filepath.Join(dir, ".claude", "skills", "gohai", "SKILL.md")
	b, err := host.ReadFile(skill)
	s.Require().NoError(err)
	s.Require().NoError(host.WriteFile(skill, append(b, "\nA change.\n"...), 0o644))
	out, err := goIn(dir, check...)
	s.Require().Error(err)
	s.Contains(out, ".claude/skills/gohai/SKILL.md")
	s.Require().NoError(host.WriteFile(skill, b, 0o644))

	// A copy of the module with a panic in its code fails go test: the
	// rule of extensiontest.Check, whatever the lint config.
	broken := filepath.Join(s.T().TempDir(), "broken")
	s.Require().NoError(avfs.WalkDir(host, dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(broken, strings.TrimPrefix(p, dir))
		if e.IsDir() {
			return host.MkdirAll(target, 0o755)
		}
		b, err := host.ReadFile(p)
		if err != nil {
			return err
		}

		return host.WriteFile(target, b, 0o644)
	}))
	s.Require().NoError(host.WriteFile(
		filepath.Join(broken, "oops.go"),
		[]byte("package thing\n\nfunc oops() {\n\tpanic(\"no\")\n}\n"),
		0o644,
	))
	out, err = goIn(broken, "test", "./...")
	s.Require().Error(err)
	s.Contains(out, "oops.go:4:2 [panic]: it calls panic.")

	// A gohai binary with the new extension, and what a person runs with it:
	// the rules, a collect, and the schema of its facts, which builds the
	// schema of the extension's fact.
	bin := filepath.Join(s.T().TempDir(), "gohai")
	gohai(
		"xbuild",
		"--with", "github.com/osapi-io/gohai="+root,
		"--with", "example.com/acme/gohai-thing="+dir,
		"-o", bin,
	)
	run := func(stdin []byte, args ...string) []byte {
		cmd := exec.CommandContext(context.Background(), bin, args...)
		cmd.Stdin = bytes.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		s.T().Log(string(out))
		s.Require().NoError(err, "gohai %v", args)

		return out
	}
	s.Contains(string(run(nil, "extension", "validate")), "Each extension passes each rule.")
	facts := run(nil, "collect", "--no-defaults", "--collector.acme.thing")
	run(facts, "validate")

	// A repository with its own AGENTS.md and lint config keeps them, and
	// gets the gohai section after its own text.
	repo := s.T().TempDir()
	s.Require().
		NoError(host.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Our rules\n"), 0o644))
	s.Require().
		NoError(host.WriteFile(filepath.Join(repo, ".golangci.yml"), []byte("version: \"2\"\n"), 0o644))
	out = gohai("extension", "create", "--name", "acme.raid", "--dir", repo, "--gohai-path", root)
	s.Contains(out, "kept "+filepath.Join(repo, "AGENTS.md")+" (seeded)")
	agents, err = host.ReadFile(filepath.Join(repo, "AGENTS.md"))
	s.Require().NoError(err)
	s.True(strings.HasPrefix(string(agents), "# Our rules\n"), string(agents))
	s.Contains(string(agents), "<!-- gohai:begin -->")
	lint, err := host.ReadFile(filepath.Join(repo, ".golangci.yml"))
	s.Require().NoError(err)
	s.Equal("version: \"2\"\n", string(lint))
	_, err = goIn(repo, "test", "./...")
	s.Require().NoError(err)
}
