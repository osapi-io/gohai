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

// Package skeleton writes the skeleton of an extension module, for gohai
// extension create. The skeleton is the template directory: files that gosod
// renders with text/template, each .tmpl file with the Data of the
// extension. It is not part of the SDK.
package skeleton

import (
	"embed"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/leaanthony/gosod"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/xbuild"
)

// Module is the module path of gohai, which the skeleton requires.
const Module = "github.com/osapi-io/gohai"

// The template is a directory of files. A file whose name has .tmpl is a
// text/template that gets Data, and loses .tmpl. A name can hold
// {{.Package}}. The Go files end in .tmpl, so the gohai module does not
// build them.
//
//go:embed all:template
var templates embed.FS

// Template is the template directory of the skeleton.
func Template() fs.FS {
	// template is a directory of the embed, so Sub cannot fail.
	sub, _ := fs.Sub(templates, "template")

	return sub
}

// renderFn is Render, which a test replaces.
var renderFn = Render

// Owner is who owns a file of the skeleton after create writes it.
type Owner string

// The owners of a file of the skeleton.
const (
	// Author is code that the author changes: go.mod and the Go files.
	// Write refuses to write one that exists.
	Author Owner = "author"
	// Seeded is a file that Write writes when it is not there, and keeps
	// when it is: the README, AGENTS.md, the lint config and the CI
	// workflow. The author changes it as they like.
	Seeded Owner = "seeded"
)

// OwnerOf is the owner of the file at the path rel of the skeleton.
func OwnerOf(
	rel string,
) Owner {
	if rel == "go.mod" || path.Ext(rel) == ".go" {
		return Author
	}

	return Seeded
}

// The statuses of a file that Write looked at.
const (
	// Created is a file that Write wrote.
	Created = "created"
	// Kept is a seeded file that was there, which Write did not change.
	Kept = "kept"
)

// File is one file of the skeleton, and what Write did with it.
type File struct {
	Path   string `json:"path"`
	Owner  Owner  `json:"owner"`
	Status string `json:"status"`
}

// Options is the extension that Write writes.
type Options struct {
	// Name is the name of the extension, <vendor>.<name>, such as acme.raid.
	Name string
	// Module is the module path of the extension, such as
	// github.com/acme/gohai-raid.
	Module string
	// GoVersion is the version of Go of the go directive, such as 1.27.3.
	// Empty writes no go directive, and go mod tidy writes one.
	GoVersion string
	// GohaiVersion is the version of gohai that the module requires, such as
	// v1.21.0.
	GohaiVersion string
	// GohaiPath is a checkout of gohai, which the module uses in place of a
	// version, with a replace directive. It is for a development build of
	// gohai, which does not know its version.
	GohaiPath string
}

// Data is what the template gets.
type Data struct {
	// Name is the name of the extension, such as acme.raid.
	Name string
	// Module is the module path of the extension.
	Module string
	// Package is the Go package name, such as raid.
	Package string
	// Ident is the Go name of the extension, such as Raid.
	Ident string
	// Path is the file that the skeleton reads, such as /etc/acme/raid.conf.
	Path string
	// GoVersion is the version of the go directive, or "".
	GoVersion string
	// Gohai is the module path of gohai.
	Gohai string
	// GohaiVersion is the version of gohai that go.mod requires.
	GohaiVersion string
	// GohaiPath is the checkout of gohai of a replace directive, quoted for
	// go.mod when it has to be, or "".
	GohaiPath string
}

// ErrNoVersion is the error of a skeleton with no version of gohai and no
// checkout of it.
var ErrNoVersion = errors.New(
	"this gohai is a development build, so it does not know its version: " +
		"give --gohai-version <version> or --gohai-path <dir>",
)

// OptionError is the error of an option of Write that it does not take,
// such as a name that is not <vendor>.<name>. The command that gave the
// option reports it as an error in how the command ran.
type OptionError struct {
	Err error
}

// Error is why Write does not take the option.
func (e *OptionError) Error() string { return e.Err.Error() }

// Unwrap is why Write does not take the option.
func (e *OptionError) Unwrap() error { return e.Err }

// option is err as an *OptionError.
func option(
	err error,
) error {
	return &OptionError{Err: err}
}

// Write renders the template for o and writes it in dir of fs. A seeded
// file that is there stays, so dir can be a repository that has a README
// or an AGENTS.md. Write refuses, and writes nothing, when an author file
// is there: go.mod or a Go file of the skeleton.
func Write(
	fs avfs.VFS,
	dir string,
	o Options,
) ([]File, error) {
	data, err := dataOf(fs, o)
	if err != nil {
		return nil, err
	}
	rendered, err := renderFn(data)
	if err != nil {
		return nil, err
	}
	if err := checkNames(data, rendered); err != nil {
		return nil, option(err)
	}
	names := slices.Sorted(maps.Keys(rendered))
	for _, n := range names {
		p := fs.Join(dir, n)
		if _, err := fs.Stat(p); err == nil && OwnerOf(n) == Author {
			return nil, fmt.Errorf(
				"%s is there: create writes a new extension, so give a new --dir, or remove the file",
				p,
			)
		}
	}
	var files []File
	for _, n := range names {
		p := fs.Join(dir, n)
		f := File{Path: p, Owner: OwnerOf(n), Status: Created}
		if _, err := fs.Stat(p); err == nil {
			f.Status = Kept
			files = append(files, f)

			continue
		}
		if err := fs.MkdirAll(fs.Dir(p), 0o755); err != nil {
			return files, fmt.Errorf("make %s: %w", fs.Dir(p), err)
		}
		if err := fs.WriteFile(p, rendered[n], 0o644); err != nil {
			return files, fmt.Errorf("write %s: %w", p, err)
		}
		files = append(files, f)
	}

	return files, nil
}

// dataOf checks o, and gives the Data of the template for it.
func dataOf(
	fs avfs.VFS,
	o Options,
) (Data, error) {
	if !collector.IsExtensionName(o.Name) {
		return Data{}, option(fmt.Errorf(
			"the name %q is not <vendor>.<name> in lower case, such as acme.raid",
			o.Name,
		))
	}
	if o.Module == "" {
		return Data{}, option(errors.New(
			"no module path: give --module, such as github.com/acme/gohai-raid",
		))
	}
	if err := module.CheckPath(o.Module); err != nil {
		return Data{}, option(fmt.Errorf(
			"the module path %q is not a module path, such as github.com/acme/gohai-raid: %w",
			o.Module,
			err,
		))
	}
	if o.GohaiVersion == "" && o.GohaiPath == "" {
		return Data{}, option(ErrNoVersion)
	}
	if o.GohaiVersion != "" && xbuild.Version(o.GohaiVersion) != o.GohaiVersion {
		return Data{}, option(fmt.Errorf(
			"--gohai-version %q is not the version of a gohai release, such as v1.21.0: "+
				"give --gohai-path for a checkout of gohai",
			o.GohaiVersion,
		))
	}
	if o.GoVersion != "" && !goVersion(o.GoVersion) {
		return Data{}, option(
			fmt.Errorf("the Go version %q is not one, such as 1.27.3", o.GoVersion),
		)
	}
	pkg, ident := names(o.Name)
	vendor, last, _ := strings.Cut(o.Name, ".")
	if why := packageNameProblem(pkg); why != "" {
		return Data{}, option(nameError(o.Name, "makes the package "+pkg+", which "+why))
	}
	d := Data{
		Name:         o.Name,
		Module:       o.Module,
		Package:      pkg,
		Ident:        ident,
		Path:         "/etc/" + vendor + "/" + last + ".conf",
		GoVersion:    o.GoVersion,
		Gohai:        Module,
		GohaiVersion: o.GohaiVersion,
	}
	if o.GohaiPath != "" {
		abs, err := fs.Abs(o.GohaiPath)
		if err != nil {
			return Data{}, fmt.Errorf("the checkout of gohai %s: %w", o.GohaiPath, err)
		}
		if strings.ContainsAny(abs, "\r\n") {
			return Data{}, fmt.Errorf("the checkout of gohai %q has a line break", abs)
		}
		d.GohaiVersion = "v0.0.0"
		d.GohaiPath = modfile.AutoQuote(abs)
	}

	return d, nil
}

// goVersion tells whether v is a version of Go, such as 1.27 or 1.27.3.
func goVersion(
	v string,
) bool {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}

	return true
}

// Render renders the template with d, and gives each file by its path in
// the module.
func Render(
	d Data,
) (map[string][]byte, error) {
	return render(osfs.NewWithNoIdm(), Template(), d)
}

// render renders tmpl with d. gosod writes the files of the operating
// system, so it renders into a temporary directory of host, which render
// reads and then removes.
func render(
	host avfs.VFS,
	tmpl fs.FS,
	d Data,
) (map[string][]byte, error) {
	tmp, err := host.MkdirTemp("", "gohai-skeleton-")
	if err != nil {
		return nil, fmt.Errorf("make the directory to render in: %w", err)
	}
	// The directory is a temporary copy, so a failure to remove it loses
	// nothing of the author.
	defer func() { _ = host.RemoveAll(tmp) }()
	if err := gosod.New(tmpl).Extract(tmp, d); err != nil {
		return nil, fmt.Errorf("render the skeleton: %w", err)
	}
	out := map[string][]byte{}
	err = avfs.WalkDir(host, tmp, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := host.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, tmp), "/")
		out[rel] = b

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the skeleton: %w", err)
	}

	return out, nil
}

// names are the package name and the Go name of the extension called name:
// raid and Raid for acme.raid, diskcache and DiskCache for acme.disk-cache.
// A name that starts with a digit gets an x, as a Go name cannot.
func names(
	name string,
) (string, string) {
	_, last, _ := strings.Cut(name, ".")
	parts := strings.FieldsFunc(last, func(r rune) bool { return r == '-' || r == '_' })
	pkg := strings.Join(parts, "")
	if pkg[0] >= '0' && pkg[0] <= '9' {
		pkg = "x" + pkg
		parts[0] = "x" + parts[0]
	}
	var ident strings.Builder
	for _, p := range parts {
		ident.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}

	return pkg, ident.String()
}

// packageNameProblem is why Go does not build or import a package called
// pkg, or "".
func packageNameProblem(
	pkg string,
) string {
	switch {
	case token.IsKeyword(pkg):
		return "is a keyword of Go"
	case pkg == "main":
		return "is the package of a program, which no package can import"
	case pkg == "init":
		return "Go does not allow as the name of a package"
	case types.Universe.Lookup(pkg) != nil:
		return "is a name that Go declares, so the code of the skeleton cannot use it"
	}

	return ""
}

// nameError is the error of the name of an extension that the skeleton
// cannot use, with a name to give in its place.
func nameError(
	name string,
	why string,
) error {
	return fmt.Errorf(
		"the name %q %s: give another name, such as %s-fact",
		name,
		why,
		name,
	)
}

// checkNames refuses a package name or a Go name of d that a name of the
// rendered code already has: the name of another package that a test
// imports with the package of d, or a name that the package declares. The
// code would not build.
func checkNames(
	d Data,
	rendered map[string][]byte,
) error {
	declared := 0
	for _, n := range slices.Sorted(maps.Keys(rendered)) {
		if path.Ext(n) != ".go" {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, n, rendered[n], parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("read the code of the skeleton: %w", err)
		}
		if err := checkImports(file, n, d); err != nil {
			return err
		}
		if !strings.HasSuffix(n, "_test.go") {
			declared += countDeclared(file, d.Ident)
		}
	}
	if declared > 1 {
		return nameError(d.Name, "makes the Go name "+d.Ident+", which the skeleton declares")
	}

	return nil
}

// checkImports refuses file, the rendered file n, when it imports the
// package of d and another package whose name is the package of d. Two
// imports of one name do not build. The package of d itself may import a
// package of its own name. An import path that is not a quoted string is
// the error too.
func checkImports(
	file *ast.File,
	n string,
	d Data,
) error {
	var mod bool
	var clash string
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return fmt.Errorf("read the import %s of %s: %w", imp.Path.Value, n, err)
		}
		switch {
		case importPath == d.Module:
			mod = true
		case path.Base(importPath) == d.Package:
			clash = importPath
		}
	}
	if !mod || clash == "" {
		return nil
	}

	return nameError(
		d.Name,
		"makes the package "+d.Package+", which is the name of "+clash+
			", which "+n+" imports with it",
	)
}

// countDeclared is how many names that file declares at the top are name.
func countDeclared(
	file *ast.File,
	name string,
) int {
	n := 0
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil && decl.Name.Name == name {
				n++
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Name.Name == name {
						n++
					}
				case *ast.ValueSpec:
					for _, id := range spec.Names {
						if id.Name == name {
							n++
						}
					}
				}
			}
		}
	}

	return n
}
