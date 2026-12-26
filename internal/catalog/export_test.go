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

package catalog

import "github.com/osapi-io/gohai/pkg/gohai/collector"

// BuildSpecs exposes buildSpecs, so a test can build the list from its own
// collectors and its own empty hosts.
var BuildSpecs = buildSpecs

// BuiltinSpecs exposes builtinSpecs, so a test gives it its own empty
// hosts.
var BuiltinSpecs = builtinSpecs

// Builtins exposes the keys of the built-in collectors.
var Builtins = builtins

// JSONName exposes jsonName.
var JSONName = jsonName

// CloneSpecs exposes cloneSpecs.
var CloneSpecs = cloneSpecs

// ReadsOf exposes readsOf, so a test runs a collector on a host fixture.
var ReadsOf = readsOf

// Union exposes union.
var Union = union

// SetExtensionsFn replaces how NewRegistry gets the registered extensions,
// and returns a func that puts it back.
func SetExtensionsFn(
	fn func() []collector.Extension,
) func() {
	old := extensionsFn
	extensionsFn = fn

	return func() { extensionsFn = old }
}

// ExtensionSpecsWith exposes extensionSpecs, so a test gives it its own
// empty hosts.
var ExtensionSpecsWith = extensionSpecs
