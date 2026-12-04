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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/avfs/avfs"
)

// The rules of the code of an extension, which SourceProblems checks.
const (
	RulePanic = "panic"
	RuleHost  = "host"
)

// hostReads are the functions of a package that read the host around src,
// by the import path of the package. A nil list is the whole package.
var hostReads = map[string][]string{
	"os": {
		"DirFS", "Lstat", "Open", "OpenFile", "ReadDir", "ReadFile", "Readlink", "Stat",
	},
	"io/ioutil": {"ReadDir", "ReadFile"},
	"net/http":  {"DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm"},
	"time":      {"Now"},
	"os/exec":   nil,
}

// panicPackages are the packages whose Must helpers panic.
var panicPackages = []string{"regexp", "text/template", "html/template"}

// SourceProblems are the rules of the code that the Go files of dir, and of
// the directories under it in the same module, break: a panic or a Must
// helper, and a read of the host around src. It reads the code that is not
// a test, and is not generated. Check runs it on the directory of the
// test, which is the directory of its package.
func SourceProblems(
	vfs avfs.VFS,
	dir string,
) ([]Problem, error) {
	fix := map[string]string{}
	for _, r := range Rules() {
		fix[r.Rule] = r.Fix
	}
	var out []Problem
	root, err := vfs.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("read the code of %s: %w", dir, err)
	}
	err = avfs.WalkDir(vfs, root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return skipDir(vfs, root, p, e.Name())
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := vfs.ReadFile(p)
		if err != nil {
			return err
		}
		// WalkDir gives each path under root, so rel is the rest of it.
		rel := strings.TrimPrefix(p[len(root):], string(vfs.PathSeparator()))
		found, err := fileProblems(rel, src)
		if err != nil {
			return err
		}
		for _, f := range found {
			f.Fix = fix[f.Rule]
			out = append(out, f)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the code of %s: %w", dir, err)
	}

	return out, nil
}

// skipDir tells WalkDir to skip a directory that is not code of the
// module of dir: another module, testdata, vendor, and a directory whose
// name starts with . or _, which go build skips.
func skipDir(
	vfs avfs.VFS,
	dir string,
	p string,
	name string,
) error {
	if p == dir {
		return nil
	}
	if name == "testdata" || name == "vendor" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return fs.SkipDir
	}
	if _, err := vfs.Stat(vfs.Join(p, "go.mod")); err == nil {
		return fs.SkipDir
	}

	return nil
}

// fileProblems are the rules of the code that the Go file rel, with src,
// breaks.
func fileProblems(
	rel string,
	src []byte,
) ([]Problem, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(
		fset,
		rel,
		src,
		parser.ParseComments|parser.SkipObjectResolution,
	)
	if err != nil {
		return nil, err
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}
	var out []Problem
	add := func(pos token.Pos, rule string, format string, args ...any) {
		out = append(out, Problem{
			Rule:     rule,
			Position: fset.Position(pos).String(),
			Message:  fmt.Sprintf(format, args...),
		})
	}
	imports := map[string]string{}
	for _, imp := range file.Imports {
		// ParseFile checks that each import path is a quoted string.
		importPath, _ := strconv.Unquote(imp.Path.Value) //nolint:errcheck
		name := path.Base(importPath)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = importPath
		if reads, ok := hostReads[importPath]; ok && reads == nil {
			add(imp.Pos(), RuleHost, "it imports %s, which reads the host around src.", importPath)
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok {
				switch {
				case id.Name == "panic":
					add(n.Pos(), RulePanic, "it calls panic.")
				case mustName(id.Name):
					add(n.Pos(), RulePanic, "it calls %s, a helper that panics.", id.Name)
				}
			}
		case *ast.SelectorExpr:
			x, ok := n.X.(*ast.Ident)
			if !ok {
				return true
			}
			importPath, ok := imports[x.Name]
			if !ok {
				return true
			}
			name := x.Name + "." + n.Sel.Name
			switch {
			case slices.Contains(panicPackages, importPath) &&
				strings.HasPrefix(n.Sel.Name, "Must"):
				add(n.Pos(), RulePanic, "it calls %s, a helper that panics.", name)
			case slices.Contains(hostReads[importPath], n.Sel.Name):
				add(n.Pos(), RuleHost, "it uses %s, which reads the host around src.", name)
			}
		}

		return true
	})

	return out, nil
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
