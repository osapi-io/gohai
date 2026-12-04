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

// Package factschema builds the JSON Schema of the fact of an extension. Both
// gohai.Schema and the validate package use it, so the schema of an
// extension is the same in the two places.
package factschema

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
)

// Extension is the JSON Schema of t, the type of the fact of the extension
// called name. Each type that it defines has the name of the extension in
// front, such as AcmeRaidInfo for the Info of acme.raid, so the types do not
// meet a built-in type or the type of another extension. A type that JSON
// cannot hold, such as a func or a chan field, is an error: the reflector
// panics on it, and Extension gives the panic as the error.
func Extension(
	name string,
	t reflect.Type,
) (s *jsonschema.Schema, err error) {
	defer func() {
		if r := recover(); r != nil {
			s, err = nil, fmt.Errorf("the fact %s has no JSON Schema: %v", t, r)
		}
	}()
	r := &jsonschema.Reflector{Namer: namer(name)}

	return r.ReflectFromType(t), nil
}

// title is word with its first letter in upper case. word is not empty: it
// is a part of an extension's name, or the name of a named type.
func title(
	word string,
) string {
	return strings.ToUpper(word[:1]) + word[1:]
}

// namer names each schema type of the extension called name with its name
// in front. An unnamed type, such as []string, a map, a pointer or a struct
// with no name, gets no name, so the reflector puts its schema inline.
func namer(
	name string,
) func(reflect.Type) string {
	var prefix strings.Builder
	for word := range strings.FieldsFuncSeq(name, func(r rune) bool {
		return r == '.' || r == '-' || r == '_'
	}) {
		prefix.WriteString(title(word))
	}

	return func(t reflect.Type) string {
		if t.Name() == "" {
			return ""
		}

		return prefix.String() + title(t.Name())
	}
}
