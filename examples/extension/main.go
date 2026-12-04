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

// Run gohai with an extension of your own, which its package registers, read
// its fact typed, and check its facts against the schema of the extension,
// as gohai validate does.
//
//	go run .
package main

import (
	"context"
	"fmt"
	"log"

	"example.com/extension/motd"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

func main() {
	// The import of motd registered the extension, so New has it.
	m := motd.Motd

	g, err := gohai.New(gohai.WithCollectors(m.Name()))
	if err != nil {
		log.Fatalf("building gohai: %v", err)
	}
	facts, err := g.Collect(context.Background())
	if err != nil {
		log.Fatalf("collecting facts: %v", err)
	}

	// The fact, typed, with no name and no type assertion.
	info, err := m.From(facts)
	if err != nil {
		log.Fatalf("reading the fact: %v", err)
	}
	if info != nil {
		fmt.Printf("motd: %q on %s\n", info.FirstLine, info.Platform)
	} else {
		fmt.Printf("motd: none (%s)\n", facts.Status["example.motd"])
	}

	b, err := facts.JSON()
	if err != nil {
		log.Fatalf("encoding the facts: %v", err)
	}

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
