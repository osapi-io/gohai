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

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/avfs/avfs/vfs/osfs"
	"github.com/invopop/jsonschema"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

func main() {
	out := flag.String("out", "gohai.schema.json", "output file path")
	flag.Parse()

	data, err := schema()
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode the schema: %v\n", err)
		os.Exit(1)
	}

	if err := osfs.NewWithNoIdm().WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *out, err)
		os.Exit(1)
	}

	fmt.Printf("wrote %s (%d bytes)\n", *out, len(data))
}

// schema is the JSON Schema of gohai.Facts, indented, with a final newline.
// It has each built-in collector. Any key of the form <vendor>.<name> is
// open, so the facts of an extension pass; validate.WithExtensionSchemas
// checks them against the schema of each extension.
func schema() ([]byte, error) {
	r := &jsonschema.Reflector{Namer: builtinNamer}
	s := r.Reflect(&gohai.Facts{})
	s.ID = "https://gohai.dev/schemas/gohai.schema.json"
	s.Title = "gohai Facts"
	s.Description = "System facts collected by gohai (https://github.com/osapi-io/gohai)"
	s.Definitions["Facts"].PatternProperties = map[string]*jsonschema.Schema{
		collector.ExtensionPattern: {},
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}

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
