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
// extension init: a go.mod, the extension with collector.New and
// gohai.Register, a test on a fake host, and a README. It is not part of
// the SDK.
package skeleton

import (
	"errors"
	"fmt"
	"strings"

	"github.com/avfs/avfs"
	"golang.org/x/mod/module"

	"github.com/osapi-io/gohai/internal/xbuild"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// Module is the module path of gohai, which the skeleton requires.
const Module = "github.com/osapi-io/gohai"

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
	// GohaiDir is a checkout of gohai, which the module uses in place of a
	// version, with a replace directive. It is for a development build of
	// gohai, which does not know its version.
	GohaiDir string
}

// ErrNoVersion is the error of a skeleton with no version of gohai and no
// checkout of it.
var ErrNoVersion = errors.New(
	"this gohai is a development build, so it does not know its version: " +
		"give --gohai-version <version> or --gohai-dir <dir>",
)

// Write writes the skeleton of o in dir of fs, and returns the path of each
// file that it wrote. dir must be empty or not exist, so that Write changes
// no file of the user.
func Write(
	fs avfs.VFS,
	dir string,
	o Options,
) ([]string, error) {
	if !collector.IsExtensionName(o.Name) {
		return nil, fmt.Errorf(
			"the name %q is not <vendor>.<name> in lower case, such as acme.raid",
			o.Name,
		)
	}
	if o.Module == "" {
		return nil, errors.New("no module path: give --module, such as github.com/acme/gohai-raid")
	}
	if err := module.CheckPath(o.Module); err != nil {
		return nil, fmt.Errorf(
			"the module path %q is not a module path, such as github.com/acme/gohai-raid: %w",
			o.Module,
			err,
		)
	}
	if o.GohaiVersion == "" && o.GohaiDir == "" {
		return nil, ErrNoVersion
	}
	if o.GohaiVersion != "" && xbuild.Version(o.GohaiVersion) != o.GohaiVersion {
		return nil, fmt.Errorf(
			"--gohai-version %q is not the version of a gohai release, such as v1.21.0: "+
				"give --gohai-dir for a checkout of gohai",
			o.GohaiVersion,
		)
	}
	if entries, err := fs.ReadDir(dir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("%s is not empty: give a new directory with --dir", dir)
	}
	gomod, err := goMod(fs, o)
	if err != nil {
		return nil, err
	}
	pkg, ident := names(o.Name)
	files := []struct {
		name string
		body string
	}{
		{"go.mod", gomod},
		{pkg + ".go", source(o, pkg, ident)},
		{pkg + "_public_test.go", test(o, pkg, ident)},
		{"README.md", readme(o)},
	}
	if err := fs.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("make %s: %w", dir, err)
	}
	written := make([]string, 0, len(files))
	for _, f := range files {
		path := fs.Join(dir, f.name)
		if err := fs.WriteFile(path, []byte(f.body), 0o644); err != nil {
			return written, fmt.Errorf("write %s: %w", path, err)
		}
		written = append(written, path)
	}

	return written, nil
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

// goMod is the go.mod of the module: it requires gohai at its version, or
// at the checkout of o.GohaiDir.
func goMod(
	fs avfs.VFS,
	o Options,
) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n\n", o.Module)
	if o.GoVersion != "" {
		fmt.Fprintf(&b, "go %s\n\n", o.GoVersion)
	}
	if o.GohaiDir == "" {
		fmt.Fprintf(&b, "require %s %s\n", Module, o.GohaiVersion)

		return b.String(), nil
	}
	abs, err := fs.Abs(o.GohaiDir)
	if err != nil {
		return "", fmt.Errorf("the checkout of gohai %s: %w", o.GohaiDir, err)
	}
	fmt.Fprintf(&b, "require %s v0.0.0\n\nreplace %s => %s\n", Module, Module, abs)

	return b.String(), nil
}

// source is the extension: its fact, its read, and its registration.
func source(
	o Options,
	pkg string,
	ident string,
) string {
	_, last, _ := strings.Cut(o.Name, ".")
	vendor, _, _ := strings.Cut(o.Name, ".")
	r := strings.NewReplacer(
		"$NAME", o.Name,
		"$PKG", pkg,
		"$IDENT", ident,
		"$PATH", "/etc/"+vendor+"/"+last+".conf",
	)

	return r.Replace(`// Package $PKG is the $NAME extension of gohai: a collector of a fact that
// only your program needs. Its init registers it, so a program that imports
// the package, or a gohai binary that gohai xbuild built with it, has it.
package $PKG

import (
	"context"
	"fmt"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// path is the file that the extension reads. Change it, and collect, to
// read your fact.
const path = "$PATH"

// Info is the fact of $NAME. Give each exported field a JSON name.
type Info struct {
	// Lines are the lines of the file that are not empty.
	Lines []string ` + "`json:\"lines\"`" + `
}

// $IDENT is the extension $NAME. Read its fact with $IDENT.From(facts).
var $IDENT = collector.New("$NAME", collector.CategoryMisc, collect)

func init() {
	gohai.Register($IDENT)
}

// collect reads the fact from the host of src, or gives nil when the host
// does not have it. It reads the host only through src, so that a test
// gives it a fake host.
func collect(
	_ context.Context,
	src source.Sources,
	_ collector.PriorResults,
) (*Info, error) {
	b, err := src.FS.ReadFile(path)
	if collector.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	info := &Info{Lines: []string{}}
	for line := range strings.Lines(string(b)) {
		if line = strings.TrimSpace(line); line != "" {
			info.Lines = append(info.Lines, line)
		}
	}

	return info, nil
}
`)
}

// test is the test of the extension, on a fake host.
func test(
	o Options,
	pkg string,
	ident string,
) string {
	_, last, _ := strings.Cut(o.Name, ".")
	vendor, _, _ := strings.Cut(o.Name, ".")
	r := strings.NewReplacer(
		"$MODULE", o.Module,
		"$PKG", pkg,
		"$IDENT", ident,
		"$PATH", "/etc/"+vendor+"/"+last+".conf",
	)

	return r.Replace(`package $PKG` + `_test

import (
	"context"
	"slices"
	"testing"

	$PKG "$MODULE"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// TestRules checks the extension against the rules that gohai extension
// validate applies, with the fix of each.
func TestRules(t *testing.T) {
	extensiontest.Check(t, $PKG.$IDENT)
}

// TestCollect runs the extension through gohai on a fake host, as a caller
// does, and reads its fact typed.
func TestCollect(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "the lines of the file are the fact",
			files: map[string]string{"$PATH": "first\n\nsecond\n"},
			want:  []string{"first", "second"},
		},
		{
			name:  "a host with no file has no fact",
			files: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := gohai.New(
				gohai.WithCollectors($PKG.$IDENT.Name()),
				gohai.WithSources(source.Sources{FS: sourcetest.FS(t, tt.files)}),
			)
			if err != nil {
				t.Fatal(err)
			}
			facts, err := g.Collect(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			info, err := $PKG.$IDENT.From(facts)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tt.want == nil && info != nil:
				t.Fatalf("want no fact, got %+v", info)
			case tt.want != nil && (info == nil || !slices.Equal(tt.want, info.Lines)):
				t.Fatalf("want the lines %q, got %+v", tt.want, info)
			}
		})
	}
}
`)
}

// readme is the README of the module.
func readme(
	o Options,
) string {
	r := strings.NewReplacer("$NAME", o.Name, "$MODULE", o.Module)

	return r.Replace(`# $NAME

$NAME is an extension of [gohai](https://github.com/osapi-io/gohai). It is a
collector of a fact that only your program needs. Change the read and the fact
of the extension to the fact that you need.

## Test it

` + "```bash" + `
go mod tidy
go test ./...
` + "```" + `

The test checks the extension against the rules of an extension, with
` + "`extensiontest.Check`" + `, and runs it through gohai on a fake host.

## Build gohai with it

` + "```bash" + `
gohai xbuild --with $MODULE=. -o ./gohai
./gohai extension validate
./gohai collect --no-defaults --collector.$NAME --pretty
` + "```" + `

After you publish the module, build with its version:

` + "```bash" + `
gohai xbuild --with $MODULE@<version>
` + "```" + `

A program that imports the module has the extension too, because the init of
its package registers it.

## Learn more

` + "```bash" + `
gohai extension spec get
gohai skill get --name write-an-extension
gohai skill install
` + "```" + `

` + "`gohai skill install`" + ` writes the skills of gohai into this module, for
an agent.
`)
}
