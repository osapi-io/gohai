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

// Run gohai with an extension of your own, read its fact typed, and check
// the extension and its facts the way the gohai CLI checks the built-ins.
//
//	go run .
package main

import (
	"context"
	"fmt"
	"log"

	"example.com/extension/motd"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/spec"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

func main() {
	m := motd.New()
	ext := gohai.WithExtension(m)

	// The rules of a collector, as gohai collector validate checks them.
	specs, err := gohai.Collectors(ext)
	if err != nil {
		log.Fatalf("reading the collector specs: %v", err)
	}
	for _, p := range spec.Problems(specs) {
		log.Fatalf("%s breaks %s: %s", p.Collector, p.Rule, p.Message)
	}

	g, err := gohai.New(ext, gohai.WithCollectors("example.motd"))
	if err != nil {
		log.Fatalf("building gohai: %v", err)
	}
	facts, err := g.Collect(context.Background())
	if err != nil {
		log.Fatalf("collecting facts: %v", err)
	}

	// The fact, typed, with no name and no type assertion.
	if info, ok := m.From(facts); ok {
		fmt.Printf("motd: %q on %s\n", info.FirstLine, info.Platform)
	} else {
		fmt.Printf("motd: none (%s)\n", facts.Status["example.motd"])
	}

	// The facts against the schema of the built-ins and of the extension,
	// as gohai validate checks them.
	schema, err := gohai.Schema(ext)
	if err != nil {
		log.Fatalf("building the schema: %v", err)
	}
	b, err := facts.JSON()
	if err != nil {
		log.Fatalf("encoding the facts: %v", err)
	}
	if err := validate.JSONWith(schema, b); err != nil {
		log.Fatalf("validating the facts: %v", err)
	}
	fmt.Println("the facts pass the schema")

	// The schema of the extension as data, for a program that does not
	// import it, such as the gohai CLI:
	//
	//	gohai validate --file facts.json --extension-schemas ./schemas/
	//
	// validate.WriteExtensionSchema writes the same bytes to
	// ./schemas/example.motd.schema.json.
	motdSchema, err := validate.ExtensionSchema(m)
	if err != nil {
		log.Fatalf("building the schema of the extension: %v", err)
	}
	schemas := map[string][]byte{m.Name(): motdSchema}
	if err := validate.JSON(b, validate.WithExtensionSchemas(schemas)); err != nil {
		log.Fatalf("validating the facts with the extension schema: %v", err)
	}
	fmt.Println("the facts pass the extension schema")
}
