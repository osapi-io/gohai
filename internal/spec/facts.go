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

import (
	"errors"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

// The rules of a document of facts, which gohai validate checks.
const (
	RuleFactSchema      = "schema"
	RuleExtensionSchema = "extension_schema"
)

// FactChecks are the rules of a document of facts, which gohai validate
// prints and checks.
func FactChecks() Checks {
	return Checks{
		{
			Rule:     RuleFactSchema,
			Requires: "Each fact agrees with the JSON Schema of this gohai, and each extension fact with the schema of its extension.",
			Fix:      "Validate with the gohai of the version that _gohai.version names, or collect the facts again with this gohai. For an extension fact, give the schema of the module version that _gohai.extensions names.",
		},
		{
			Rule:     RuleExtensionSchema,
			Requires: "When the binary has an extension, or --schema gives a schema, each extension fact has a schema.",
			Fix:      "Give the <vendor>.<name>.schema.json of the extension, of the module version that _gohai.extensions names, with --schema. Or validate with a gohai that gohai xbuild built with the extension.",
		},
	}
}

// FactProblem is a rule that a fact of a document breaks. Fact is the
// JSON pointer of the value that breaks it, such as /cpu/cores.
type FactProblem struct {
	Fact    string `json:"fact"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// printer writes the message of a schema error in English, as the error of
// the jsonschema package does.
var printer = message.NewPrinter(language.English)

// FactProblems are the problems of err, the error of validate.JSON: one for
// each value that breaks the schema of gohai or of an extension, and one for
// each extension fact that has no schema. An error that is not about a fact,
// such as JSON that does not parse, is the error that it returns.
func FactProblems(
	err error,
) ([]FactProblem, error) {
	if err == nil {
		return nil, nil
	}
	errs := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		errs = joined.Unwrap()
	}
	checks := FactChecks()
	var out []FactProblem
	for _, e := range errs {
		prefix := ""
		var ext *validate.ExtensionError
		if errors.As(e, &ext) {
			prefix = "/" + pointerToken(ext.Name)
			if errors.Is(e, validate.ErrNoExtensionSchema) {
				out = append(out, FactProblem{
					Fact:    prefix,
					Rule:    RuleExtensionSchema,
					Message: ext.Err.Error() + ".",
					Fix:     checks.Fix(RuleExtensionSchema),
				})

				continue
			}
		}
		var ve *jsonschema.ValidationError
		if !errors.As(e, &ve) {
			return nil, e
		}
		for _, leaf := range leaves(ve) {
			out = append(out, FactProblem{
				Fact:    prefix + pointer(leaf.InstanceLocation),
				Rule:    RuleFactSchema,
				Message: leaf.ErrorKind.LocalizedString(printer) + ".",
				Fix:     checks.Fix(RuleFactSchema),
			})
		}
	}

	return out, nil
}

// leaves are the errors of ve that have no cause: each value that breaks a
// keyword of the schema.
func leaves(
	ve *jsonschema.ValidationError,
) []*jsonschema.ValidationError {
	if len(ve.Causes) == 0 {
		return []*jsonschema.ValidationError{ve}
	}
	var out []*jsonschema.ValidationError
	for _, c := range ve.Causes {
		out = append(out, leaves(c)...)
	}

	return out
}

// pointer is the JSON pointer of the location of a value, such as
// /cpu/cores.
func pointer(
	location []string,
) string {
	var b strings.Builder
	for _, token := range location {
		b.WriteString("/" + pointerToken(token))
	}

	return b.String()
}

// pointerToken is one token of a JSON pointer, with ~ and / escaped.
func pointerToken(
	token string,
) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(token)
}
