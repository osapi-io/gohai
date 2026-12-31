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

// Package xbuild builds a binary of a Go program with gohai extensions
// compiled in, for gohai xbuild and for a program that embeds gohai, such
// as osapi. Go cannot load a module into a binary that runs, so Build
// writes the source of a new main module and runs the go command: the
// main.go of the program, an extensions.go that blank-imports each
// extension, whose init calls gohai.Register, and a go.mod that requires
// the program and each extension.
package xbuild

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/avfs/avfs"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// goMod is the go subcommand that changes a go.mod.
const goMod = "mod"

// With is one --with: a package to compile in, at a version or from a
// directory on this host.
type With struct {
	// Package is the import path, such as github.com/acme/gohai-raid. Its
	// init registers the extension. A With of Options.Module is the
	// program, not an extension.
	Package string `json:"package"`
	// Version is the version of the module of Package, such as v1.2.0.
	// Empty is the latest, unless Dir is set.
	Version string `json:"version,omitempty"`
	// Dir is a directory that holds the module of Package, for an extension
	// that is not published, or that you change. Its go.mod names the
	// module.
	Dir string `json:"dir,omitempty"`
}

// ParseWith is the With of s: <package>, <package>@<version> or
// <package>=<dir>. The package is an import path, and the version is a
// version or a query of go get, such as v1.2.0 or latest. Neither starts
// with -, so neither is a flag of the go command.
func ParseWith(
	s string,
) (With, error) {
	if pkg, dir, ok := strings.Cut(s, "="); ok {
		if pkg == "" || dir == "" || strings.Contains(pkg, "@") {
			return With{}, fmt.Errorf(
				"--with %q: want <package>=<dir>, with no version: the directory is the version",
				s,
			)
		}
		if err := checkPackage(pkg); err != nil {
			return With{}, fmt.Errorf("--with %q: %w", s, err)
		}

		return With{Package: pkg, Dir: dir}, nil
	}
	pkg, ver, ok := strings.Cut(s, "@")
	if pkg == "" || (ok && ver == "") {
		return With{}, fmt.Errorf(
			"--with %q: want <package>, <package>@<version> or <package>=<dir>",
			s,
		)
	}
	if err := checkPackage(pkg); err != nil {
		return With{}, fmt.Errorf("--with %q: %w", s, err)
	}
	if strings.HasPrefix(ver, "-") || strings.ContainsFunc(ver, unicode.IsSpace) {
		return With{}, fmt.Errorf(
			"--with %q: the version %q is not a version or a query of go get, such as v1.2.0",
			s,
			ver,
		)
	}

	return With{Package: pkg, Version: ver}, nil
}

// checkPackage is the error of pkg when it is not an import path, such as
// a flag of the go command or a path with a space.
func checkPackage(
	pkg string,
) error {
	if err := module.CheckImportPath(pkg); err != nil {
		return fmt.Errorf(
			"the package is not an import path, such as github.com/acme/gohai-raid: %w",
			err,
		)
	}

	return nil
}

// Version is v as the version of a release, such as v1.21.0 for 1.21.0, or
// "" when v is not one: (devel), the version of a snapshot build, a
// pre-release, or the pseudo-version of a go build from a checkout. go get
// cannot fetch those, or they are a commit that may not be pushed. Thus a
// development build of a program builds from a directory: a With of
// Options.Module with a Dir.
func Version(
	v string,
) string {
	if v != "" && !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) || semver.Canonical(v) != v || semver.Prerelease(v) != "" {
		return ""
	}

	return v
}

// Options is what Build builds.
type Options struct {
	// Module is the module path of the program, such as
	// github.com/osapi-io/gohai. The last element of the path names the
	// program, and the main module that Build writes, such as
	// gohai.invalid/xbuild.
	Module string
	// Main is the main.go of the binary: package main, with a func main
	// that runs the program of Module.
	Main []byte
	// With are the --with of the build. A With of Module sets the version
	// or the directory that the program builds from.
	With []With
	// Version is the version of the program that runs the build, or "" for
	// a development build. The binary builds from it, unless a With of
	// Module says otherwise.
	Version string
	// Output is the path of the binary to write.
	Output string
	// Dir is the directory to write the source of the binary in, which
	// Build keeps, so that a person can read why a build failed. Empty is a
	// new temporary directory, which Build removes.
	Dir string
}

// ErrNoVersion is the error of a build from a development build of the
// program, which does not know a version that go get can fetch, with no
// With of Options.Module.
var ErrNoVersion = errors.New("go get cannot fetch its version")

// Build writes the source of a binary of o.Module with the extensions of o
// in a directory of fs, and runs the go command through run to build it at
// o.Output. It reads the go.mod of each With with a Dir from fs. The go
// command must be on PATH.
func Build(
	ctx context.Context,
	fs avfs.VFS,
	run source.Runner,
	o Options,
) (err error) {
	if o.Module == "" || len(o.Main) == 0 {
		return errors.New("the options have no Module or no Main of the program")
	}
	prefix, _, _ := module.SplitPathVersion(o.Module)
	name := path.Base(prefix)
	program := With{Package: o.Module, Version: o.Version}
	var exts []With
	for _, w := range o.With {
		if w.Package == o.Module {
			program = w

			continue
		}
		exts = append(exts, w)
	}
	if program.Version == "" && program.Dir == "" {
		return fmt.Errorf(
			"this %s is a development or snapshot build, so %w: "+
				"give --with %s=<dir> for a checkout of %s, or --with %s@<version> for a release",
			name, ErrNoVersion, o.Module, name, o.Module,
		)
	}
	if len(exts) == 0 {
		return errors.New("no extension: give --with <package> for each extension")
	}
	if _, err := run.Execute(ctx, "go", "version"); err != nil {
		return fmt.Errorf(
			"%s xbuild runs the go command: install Go from https://go.dev/dl and put it on PATH: %w",
			name,
			err,
		)
	}
	edits, gets, err := requirements(fs, append([]With{program}, exts...))
	if err != nil {
		return err
	}
	// go -C runs in the build directory, so a relative output would land
	// there, and be removed with it.
	out, err := fs.Abs(o.Output)
	if err != nil {
		return fmt.Errorf("the output %s: %w", o.Output, err)
	}

	dir := o.Dir
	if dir == "" {
		if dir, err = fs.MkdirTemp("", name+"-xbuild-"); err != nil {
			return fmt.Errorf("make the build directory: %w", err)
		}
		defer func() {
			if rerr := fs.RemoveAll(dir); rerr != nil && err == nil {
				err = fmt.Errorf("remove the build directory: %w", rerr)
			}
		}()
	} else if err := fs.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("make the build directory: %w", err)
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{"main.go", o.Main}, {"extensions.go", extensionsFile(exts)}} {
		if err := fs.WriteFile(fs.Join(dir, f.name), f.data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", f.name, err)
		}
	}

	// A run before this one in the same Dir left its go.mod and go.sum, and
	// go mod init refuses a go.mod: the build starts again from no module.
	for _, f := range []string{"go.mod", "go.sum"} {
		if err := fs.Remove(fs.Join(dir, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove the %s of an earlier build: %w", f, err)
		}
	}

	// The module path has a dot, as go mod tidy wants of a module path,
	// and the .invalid domain, which is never a real module.
	steps := [][]string{{goMod, "init", name + ".invalid/xbuild"}}
	if len(edits) > 0 {
		steps = append(steps, append([]string{goMod, "edit"}, edits...))
	}
	if len(gets) > 0 {
		steps = append(steps, append([]string{"get"}, gets...))
	}
	steps = append(steps,
		[]string{goMod, "tidy"},
		[]string{"build", "-o", out, "."},
	)
	for _, step := range steps {
		args := append([]string{"-C", dir}, step...)
		if _, err := run.Execute(ctx, "go", args...); err != nil {
			return fmt.Errorf("go %s: %w", strings.Join(step, " "), err)
		}
	}

	return nil
}

// requirements are the flags of go mod edit, which require and replace each
// With that has a Dir, and the arguments of go get, for each With that has
// none.
func requirements(
	fs avfs.VFS,
	withs []With,
) (edits []string, gets []string, err error) {
	for _, w := range withs {
		if w.Dir == "" {
			arg := w.Package
			if w.Version != "" {
				arg += "@" + w.Version
			}
			gets = append(gets, arg)

			continue
		}
		mod, err := modulePath(fs, w.Dir)
		if err != nil {
			return nil, nil, fmt.Errorf("--with %s=%s: %w", w.Package, w.Dir, err)
		}
		if w.Package != mod && !strings.HasPrefix(w.Package, mod+"/") {
			return nil, nil, fmt.Errorf(
				"--with %s=%s: the module of the directory is %s, which does not hold %s",
				w.Package, w.Dir, mod, w.Package,
			)
		}
		abs, err := fs.Abs(w.Dir)
		if err != nil {
			return nil, nil, fmt.Errorf("--with %s=%s: %w", w.Package, w.Dir, err)
		}
		edit := []string{"-require=" + mod + "@v0.0.0", "-replace=" + mod + "=" + abs}
		if !slices.Contains(edits, edit[1]) {
			edits = append(edits, edit...)
		}
	}

	return edits, gets, nil
}

// modulePath is the module path in the go.mod of dir.
func modulePath(
	fs avfs.VFS,
	dir string,
) (string, error) {
	b, err := fs.ReadFile(fs.Join(dir, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read the go.mod of the module: %w", err)
	}
	for line := range strings.Lines(string(b)) {
		if mod, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(mod), `"`), nil
		}
	}

	return "", errors.New("the go.mod has no module line")
}

// extensionsFile is the extensions.go of the binary: a blank import of each
// extension, so that its init registers it.
func extensionsFile(
	exts []With,
) []byte {
	var b strings.Builder
	b.WriteString("// The extensions that xbuild compiled in. The init of each registers it.\n")
	b.WriteString("package main\n\nimport (\n")
	for _, w := range exts {
		fmt.Fprintf(&b, "\t_ %q\n", w.Package)
	}
	b.WriteString(")\n")

	return []byte(b.String())
}
