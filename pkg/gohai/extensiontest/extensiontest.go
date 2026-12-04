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

// Package extensiontest has the rules of an extension, which
// gohai extension validate applies, and checks an extension in its own go
// test with them. An extension module calls Check from a test, so a broken
// rule fails go test before a gohai binary is built.
//
// The rules are here, not in package gohai, so that the SDK that runs
// facts stays small: an author needs gohai.Register and collector.New, and
// only a check needs the rules. The gohai CLI reads them from here too, so
// they have one source.
package extensiontest

import (
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// sourceFS is the file system that Check reads the code from, which a test
// replaces.
var sourceFS avfs.VFS = osfs.NewWithNoIdm()

// Check fails t with one error for each rule that exts break, with its fix:
//
//	func TestRules(t *testing.T) {
//		extensiontest.Check(t, raid.Raid)
//	}
//
// A dependency of an extension can be a built-in collector, another of
// exts, or an extension that gohai.Register got. The fact rule also builds
// the schema of each fact, as gohai validate does in a binary with the
// extension, so a fact whose schema does not build fails here first.
//
// Check also reads the code of the package of the test, and of the
// directories under it, with SourceProblems: go test runs a test in the
// directory of its package. Thus a panic, or a read of the host around
// src, fails go test whatever the lint config of the module.
func Check(
	t testing.TB,
	exts ...collector.Extension,
) {
	t.Helper()
	problems := Problems(exts...)
	code, err := SourceProblems(sourceFS, ".")
	if err != nil {
		t.Errorf("%v", err)
	}
	for _, p := range append(problems, code...) {
		where := p.Extension
		if p.Position != "" {
			where = p.Position
		}
		t.Errorf("%s [%s]: %s Fix: %s", where, p.Rule, p.Message, p.Fix)
	}
}
