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

package gohai

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/factschema"
)

// Schema is the JSON Schema of Facts, indented, with a final newline. It has
// each built-in collector, and the fact of each extension that WithExtension
// gives, under its name. Any other key of the form <vendor>.<name> is open,
// so the facts of an extension that this program does not know still pass.
// The schema that the validate package embeds is Schema with no extensions.
// It reads only the options that add collectors.
func Schema(
	opts ...Option,
) ([]byte, error) {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}
	r := &jsonschema.Reflector{Namer: builtinNamer}
	s := r.Reflect(&Facts{})
	s.ID = "https://gohai.dev/schemas/gohai.schema.json"
	s.Title = "gohai Facts"
	s.Description = "System facts collected by gohai (https://github.com/osapi-io/gohai)"
	facts := s.Definitions["Facts"]
	facts.PatternProperties = map[string]*jsonschema.Schema{collector.ExtensionPattern: {}}
	for _, e := range cfg.extensions {
		es := factschema.Extension(e.Name(), e.FactType())
		for name, def := range es.Definitions {
			if _, taken := s.Definitions[name]; taken {
				return nil, fmt.Errorf(
					"extension %q: schema type %s is already defined",
					e.Name(),
					name,
				)
			}
			s.Definitions[name] = def
		}
		// A struct is a definition that the fact refers to. Another type,
		// such as an int, is the schema of the fact itself.
		prop := &jsonschema.Schema{Ref: es.Ref}
		if es.Ref == "" {
			es.Version = ""
			prop = es
		}
		facts.Properties.Set(e.Name(), prop)
	}
	// A Schema of reflected types has only strings, maps and slices, so it
	// always encodes.
	b, _ := json.MarshalIndent(s, "", "  ") //nolint:errcheck,errchkjson

	return append(b, '\n'), nil
}

// builtinNamer names the schema type of t. A type of a collector package
// gets the collector's name in front, so the many Info types of the
// collectors do not meet: CpuInfo, MemoryInfo.
func builtinNamer(
	t reflect.Type,
) string {
	pkg := t.PkgPath()
	name := t.Name()
	if !strings.Contains(pkg, "gohai/pkg/gohai/collectors/") {
		return name
	}
	parts := strings.Split(pkg, "/")
	c := strings.ReplaceAll(parts[len(parts)-1], "_", "")

	return strings.ToUpper(c[:1]) + c[1:] + name
}
