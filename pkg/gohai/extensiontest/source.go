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

package extensiontest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/tools/go/packages"
)

// The rules of the code of an extension, which SourceProblems checks.
const (
	RulePanic = "panic"
	RuleHost  = "host"
)

// hostReads are the names that read the host around src, by the import
// path of their package: a function or a variable of the package, or a
// method as Type.Method, where Type.* is each method of the type. A nil list
// is the whole package, which an import uses.
var hostReads = map[string][]string{
	"io/ioutil": {"ReadDir", "ReadFile"},
	"net": {
		"Dial", "DialIP", "DialTCP", "DialTimeout", "DialUDP", "DialUnix",
		"InterfaceAddrs", "InterfaceByIndex", "InterfaceByName", "Interfaces",
		"Listen", "ListenPacket",
		"LookupAddr", "LookupCNAME", "LookupHost", "LookupIP", "LookupMX", "LookupNS",
		"LookupPort", "LookupSRV", "LookupTXT",
		"Dialer.*", "Resolver.*",
	},
	"net/http": {
		"DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm",
		"Client.*", "Transport.*",
	},
	"os": {
		"DirFS", "Lstat", "Open", "OpenFile", "ReadDir", "ReadFile", "Readlink", "Stat",
	},
	"os/exec":       nil,
	"path/filepath": {"EvalSymlinks", "Glob", "Walk", "WalkDir"},
	"time":          {"Now", "Since", "Until"},
}

// panicPackages are the packages whose Must helpers panic.
var panicPackages = []string{"regexp", "text/template", "html/template"}

// HostReads is the text of what the host rule finds, from the same list
// that SourceProblems checks: each package, and its names.
func HostReads() string {
	paths := make([]string, 0, len(hostReads))
	for p := range hostReads {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	parts := make([]string, 0, len(paths))
	for _, p := range paths {
		if hostReads[p] == nil {
			parts = append(parts, p+" (all of it)")

			continue
		}
		parts = append(parts, p+" ("+strings.Join(hostReads[p], ", ")+")")
	}

	return strings.Join(parts, "; ")
}

// loadMode is what SourceProblems loads of each package of the module:
// its files, its syntax and its types, so that a name is the name of the
// object it uses, not a word in the file.
const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
	packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule

// graphMode is what SourceProblems loads to find the packages of the
// module that the package in dir builds with.
const graphMode = packages.NeedName | packages.NeedImports | packages.NeedDeps |
	packages.NeedModule

// SourceProblems are the rules of the code that the package in dir, and
// each package of its module that it imports, break: a panic or a Must
// helper, and a read of the host around src. The imports of its tests
// count, so a test in a package of its own checks the extension that it
// imports. go list picks the files, so a file that a build constraint
// leaves out is not read, and a package main is not read. A test file and
// generated code are not read. Check runs it on the directory of the test.
//
// It resolves each name with go/types, so a local name that is the name of
// a package, such as a parameter called time, is not a problem, and a dot
// import is.
func SourceProblems(
	dir string,
) ([]Problem, error) {
	// root is where a place of a problem starts. A directory with no
	// absolute path keeps dir, and each place is then the whole path.
	root := dir
	if abs, err := filepath.Abs(dir); err == nil {
		root = abs
	}
	paths, err := modulePackages(root)
	if err != nil {
		return nil, fmt.Errorf("read the code of %s: %w", dir, err)
	}
	if len(paths) == 0 {
		return nil, nil
	}
	pkgs, err := load(&packages.Config{Mode: loadMode, Dir: root}, paths...)
	if err != nil {
		return nil, fmt.Errorf("read the code of %s: %w", dir, err)
	}
	fix := map[string]string{}
	for _, r := range Rules() {
		fix[r.Rule] = r.Fix
	}
	var out []Problem
	for _, p := range pkgs {
		for _, f := range packageProblems(p, root) {
			f.Fix = fix[f.Rule]
			out = append(out, f)
		}
	}

	return out, nil
}

// modulePackages are the import paths of the package in dir and of each
// package of its module that it, or its tests, import. A package main, an
// external test package and the main package of a test are not in it.
func modulePackages(
	dir string,
) ([]string, error) {
	pkgs, err := load(&packages.Config{Mode: graphMode, Dir: dir, Tests: true}, ".")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if p.Module == nil || !p.Module.Main || p.Name == "main" ||
			strings.HasSuffix(p.Name, "_test") || seen[p.PkgPath] {
			return
		}
		seen[p.PkgPath] = true
		out = append(out, p.PkgPath)
	})
	sort.Strings(out)

	return out, nil
}

// load loads the packages of patterns with cfg, and gives the first error
// of go list or of a package that a pattern names.
func load(
	cfg *packages.Config,
	patterns ...string,
) ([]*packages.Package, error) {
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, err
	}
	for _, p := range pkgs {
		if err := packageError(p); err != nil {
			return nil, err
		}
	}

	return pkgs, nil
}

// packageError is the first error of p, or nil.
func packageError(
	p *packages.Package,
) error {
	if len(p.Errors) == 0 {
		return nil
	}

	return errors.New(p.Errors[0].Error())
}

// packageProblems are the rules of the code that the files of p break, each
// at its place from root.
func packageProblems(
	p *packages.Package,
	root string,
) []Problem {
	var out []Problem
	for _, file := range p.Syntax {
		if ast.IsGenerated(file) {
			continue
		}
		out = append(out, fileProblems(p, file, root)...)
	}

	return out
}

// fileProblems are the rules of the code that file of p breaks.
func fileProblems(
	p *packages.Package,
	file *ast.File,
	root string,
) []Problem {
	var out []Problem
	add := func(pos token.Pos, rule string, format string, args ...any) {
		position := p.Fset.Position(pos)
		if rel, err := filepath.Rel(root, position.Filename); err == nil {
			position.Filename = filepath.ToSlash(rel)
		}
		out = append(out, Problem{
			Rule:     rule,
			Position: position.String(),
			Message:  fmt.Sprintf(format, args...),
		})
	}
	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, "`\"")
		if reads, ok := hostReads[importPath]; ok && reads == nil {
			add(imp.Pos(), RuleHost, "it imports %s, which reads the host around src.", importPath)
		}
	}
	// done are the names of a selector that its selector reported, so the
	// name is not reported again by itself.
	done := map[*ast.Ident]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		var id *ast.Ident
		var pos token.Pos
		switch n := n.(type) {
		case *ast.SelectorExpr:
			id, pos = n.Sel, n.Pos()
			done[n.Sel] = true
		case *ast.Ident:
			if done[n] {
				return true
			}
			id, pos = n, n.Pos()
		default:
			return true
		}
		if rule, name, ok := objectProblem(p, p.TypesInfo.Uses[id]); ok {
			switch rule {
			case RulePanic:
				add(pos, rule, "it calls %s, a helper that panics.", name)
			case RuleHost:
				add(pos, rule, "it uses %s, which reads the host around src.", name)
			default:
				add(pos, RulePanic, "it calls panic.")
			}
		}

		return true
	})

	return out
}

// objectProblem is the rule that a use of obj in p breaks, and the name of
// obj, such as os.ReadFile or http.Client.Get. The rule "" is a call of the
// built-in panic.
func objectProblem(
	p *packages.Package,
	obj types.Object,
) (string, string, bool) {
	switch o := obj.(type) {
	case *types.Builtin:
		return "", "panic", o.Name() == "panic"
	case *types.Func:
		if o.Pkg() == nil {
			return "", "", false
		}
		path, pkgName := o.Pkg().Path(), o.Pkg().Name()
		if recv := o.Type().(*types.Signature).Recv(); recv != nil {
			typeName := receiverName(recv.Type())
			name := pkgName + "." + typeName + "." + o.Name()
			if hostRead(path, typeName+"."+o.Name()) || hostRead(path, typeName+".*") {
				return RuleHost, name, true
			}

			return "", "", false
		}
		name := pkgName + "." + o.Name()
		switch {
		case hostRead(path, o.Name()):
			return RuleHost, name, true
		case slices.Contains(panicPackages, path) && strings.HasPrefix(o.Name(), "Must"):
			return RulePanic, name, true
		case o.Pkg() == p.Types && mustName(o.Name()):
			return RulePanic, o.Name(), true
		}
	case *types.Var:
		if o.Pkg() == nil || o.Parent() != o.Pkg().Scope() {
			return "", "", false
		}
		if hostRead(o.Pkg().Path(), o.Name()) {
			return RuleHost, o.Pkg().Name() + "." + o.Name(), true
		}
	}

	return "", "", false
}

// hostRead tells whether name of the package at path reads the host.
func hostRead(
	path string,
	name string,
) bool {
	reads, ok := hostReads[path]

	return ok && slices.Contains(reads, name)
}

// receiverName is the name of the type of a method's receiver, with no
// pointer, such as Client for *http.Client.
func receiverName(
	t types.Type,
) string {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if named, ok := types.Unalias(t).(*types.Named); ok {
		return named.Obj().Name()
	}

	return t.String()
}

// mustName tells whether name is a helper that panics by its name: Must
// and then a capital, such as MustParse.
func mustName(
	name string,
) bool {
	rest, ok := strings.CutPrefix(name, "Must")
	if !ok || rest == "" {
		return false
	}

	return unicode.IsUpper([]rune(rest)[0])
}
