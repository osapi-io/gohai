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

package spec

import "github.com/osapi-io/gohai/pkg/gohai/extensiontest"

// RuleSchema is the rule of a schema file that gohai extension validate
// --schema checks.
const RuleSchema = "schema"

// ExtensionChecks are the rules of an extension, which gohai extension
// validate prints and checks: the rules of extensiontest.Rules, which
// extensiontest.Problems applies, then the rule of a schema file. The rules
// of an extension are in the public extensiontest package, so that an
// extension's own test checks them too. This is the one place that the CLI
// reads them from.
func ExtensionChecks() Checks {
	rules := extensiontest.Rules()
	out := make(Checks, 0, len(rules)+1)
	for _, r := range rules {
		out = append(out, Check{Rule: r.Rule, Requires: r.Requires, Fix: r.Fix})
	}

	return append(out, Check{
		Rule:     RuleSchema,
		Requires: "Each --schema file is a JSON Schema, and is the schema of the extension of its name when the binary has it.",
		Fix:      "Write the file again with validate.WriteExtensionSchema, from go generate in the module of the extension.",
	})
}
