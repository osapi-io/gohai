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

package skeleton

import (
	"go/ast"
	"io/fs"

	"github.com/avfs/avfs"
)

// RenderWith exposes render, so that a test gives it a host and a template
// that fail.
func RenderWith(
	host avfs.VFS,
	tmpl fs.FS,
	d Data,
) (map[string][]byte, error) {
	return render(host, tmpl, d)
}

// SetRender replaces how Write renders the template, and returns a func
// that puts it back.
func SetRender(
	fn func(Data) (map[string][]byte, error),
) func() {
	old := renderFn
	renderFn = fn

	return func() { renderFn = old }
}

// CheckImports exposes checkImports, so that a test gives it an import path
// that ParseFile does not make.
func CheckImports(
	file *ast.File,
	n string,
	d Data,
) error {
	return checkImports(file, n, d)
}
