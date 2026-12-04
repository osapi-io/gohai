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

// Package extensiontest checks an extension in its own go test, with the
// rules of gohai.ExtensionRules, which gohai extension validate applies. An
// extension module calls Check from a test, so a broken rule fails go test
// before a gohai binary is built.
package extensiontest

import (
	"reflect"
	"testing"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

// Check fails t with one error for each rule that exts break, with its fix:
//
//	func TestRules(t *testing.T) {
//		extensiontest.Check(t, raid.Raid)
//	}
//
// A dependency of an extension can be a built-in collector, another of
// exts, or an extension that gohai.Register got. Check also builds the
// schema of each fact, as gohai validate does in a binary with the
// extension, so a fact whose schema does not build fails here first.
func Check(
	t testing.TB,
	exts ...collector.Extension,
) {
	t.Helper()
	for _, p := range gohai.CheckExtensions(exts...) {
		t.Errorf("%s [%s]: %s Fix: %s", p.Extension, p.Rule, p.Message, p.Fix)
	}
	// The name and collect rules above report a nil extension and a bad
	// name, which have no schema.
	for _, e := range exts {
		if e == nil || reflect.ValueOf(e).IsNil() || !collector.IsExtensionName(e.Name()) {
			continue
		}
		if _, err := validate.ExtensionSchema(e); err != nil {
			t.Errorf("%s [schema]: %v", e.Name(), err)
		}
	}
}
