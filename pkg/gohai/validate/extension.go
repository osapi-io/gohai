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

package validate

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/avfs/avfs"
	"github.com/invopop/jsonschema"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/factschema"
)

// schemaFileSuffix ends the file name of the schema of an extension.
const schemaFileSuffix = ".schema.json"

// ErrNoExtensionSchema is the error for the fact of an extension that has
// no schema, when WithExtensionSchemas is given. The error that wraps it
// names the schema file that the fact needs, and the module and the module
// version of the extension when the _gohai of the facts lists it.
var ErrNoExtensionSchema = errors.New("no extension schema")

// ExtensionError is the error of the fact of one extension: its name, and
// why the fact fails, such as ErrNoExtensionSchema or the error of its
// schema. JSON joins one for each fact that fails.
type ExtensionError struct {
	// Name is the name of the extension, such as acme.raid.
	Name string
	// Err is why its fact fails.
	Err error
}

// Error is the name, then why the fact fails.
func (e *ExtensionError) Error() string { return e.Name + ": " + e.Err.Error() }

// Unwrap is why the fact fails.
func (e *ExtensionError) Unwrap() error { return e.Err }

// Option changes how JSON validates.
type Option func(*options)

// options is what the Options set.
type options struct {
	// extensions is the schema of each extension, by name. When it is not
	// nil, each extension key of the facts must have a schema.
	extensions map[string][]byte
}

// WithExtensionSchemas validates the fact of each extension against its
// schema in schemas, by the name of the extension. With it, the fact of an
// extension that has no schema is an error that wraps ErrNoExtensionSchema.
// Without it, the facts of an extension only need the form of its name.
func WithExtensionSchemas(
	schemas map[string][]byte,
) Option {
	return func(o *options) {
		if o.extensions == nil {
			o.extensions = make(map[string][]byte, len(schemas))
		}
		for name, schema := range schemas {
			o.extensions[name] = schema
		}
	}
}

// SchemaFileName is the file name of the schema of the extension called
// name: <name>.schema.json, such as acme.raid.schema.json.
func SchemaFileName(
	name string,
) string {
	return name + schemaFileSuffix
}

// ExtensionSchema is the JSON Schema of the fact of the extension e,
// indented, with a final newline. It is the schema that gohai.Schema puts
// under the name of e, as a document of its own.
func ExtensionSchema(
	e collector.Extension,
) ([]byte, error) {
	name := e.Name()
	if !collector.IsExtensionName(name) {
		return nil, fmt.Errorf("extension %q: the name is not <vendor>.<name>", name)
	}
	s, err := factschema.Extension(name, e.FactType())
	if err != nil {
		return nil, fmt.Errorf("extension %q: %w", name, err)
	}
	s.ID = jsonschema.ID("https://gohai.dev/schemas/extensions/" + SchemaFileName(name))
	s.Title = name
	// The type of the fact can set a value of its schema, such as a
	// default, that JSON cannot hold.
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("extension %q: encode the schema: %w", name, err)
	}

	return append(b, '\n'), nil
}

// CheckExtensionSchema is the error of schema, the schema file of the
// extension called name, when it is not a JSON Schema that compiles, or nil.
// gohai extension validate checks each --schema file with it.
func CheckExtensionSchema(
	name string,
	schema []byte,
) error {
	if _, err := compile(SchemaFileName(name), schema); err != nil {
		return fmt.Errorf("extension schema %s: %w", name, err)
	}

	return nil
}

// WriteExtensionSchema writes the schema of the extension e to
// dir/<name>.schema.json in fs, and returns the path of the file.
func WriteExtensionSchema(
	fs avfs.VFS,
	dir string,
	e collector.Extension,
) (string, error) {
	b, err := ExtensionSchema(e)
	if err != nil {
		return "", err
	}
	path := fs.Join(dir, SchemaFileName(e.Name()))
	if err := fs.WriteFile(path, b, 0o644); err != nil {
		return "", fmt.Errorf("write extension schema: %w", err)
	}

	return path, nil
}

// LoadExtensionSchemas reads the schemas of extensions from paths in fs. A
// path is a file <name>.schema.json, or a directory, whose *.schema.json
// files it reads, not those of its subdirectories. It returns each schema by
// the name in its file name.
func LoadExtensionSchemas(
	fs avfs.VFS,
	paths ...string,
) (map[string][]byte, error) {
	schemas := make(map[string][]byte)
	for _, p := range paths {
		files, err := schemaFiles(fs, p)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			name, ok := strings.CutSuffix(fs.Base(f), schemaFileSuffix)
			if !ok || !collector.IsExtensionName(name) {
				return nil, fmt.Errorf(
					"extension schema %s: the file name is not <vendor>.<name>%s",
					f,
					schemaFileSuffix,
				)
			}
			if _, taken := schemas[name]; taken {
				return nil, fmt.Errorf("extension schema %s: %s has two schemas", f, name)
			}
			b, err := fs.ReadFile(f)
			if err != nil {
				return nil, fmt.Errorf("read extension schema: %w", err)
			}
			schemas[name] = b
		}
	}

	return schemas, nil
}

// schemaFiles is path, when it is a file, or the *.schema.json files of
// path, when it is a directory.
func schemaFiles(
	fs avfs.VFS,
	path string,
) ([]string, error) {
	info, err := fs.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("extension schemas: %w", err)
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	entries, err := fs.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("extension schemas: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), schemaFileSuffix) {
			files = append(files, fs.Join(path, e.Name()))
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("extension schemas %s: no *%s file", path, schemaFileSuffix)
	}

	return files, nil
}

// validateExtensions checks the fact of each extension in instance against
// its schema in schemas. It returns one *ExtensionError for each fact that
// fails.
func validateExtensions(
	instance any,
	schemas map[string][]byte,
) []error {
	facts, ok := instance.(map[string]any)
	if !ok {
		return nil
	}
	var names []string
	for name := range facts {
		if collector.IsExtensionName(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var errs []error
	for _, name := range names {
		schema, ok := schemas[name]
		if !ok {
			errs = append(errs, &ExtensionError{
				Name: name,
				Err:  fmt.Errorf("%w: %s", ErrNoExtensionSchema, wantSchema(facts, name)),
			})

			continue
		}
		sch, err := compile(SchemaFileName(name), schema)
		if err != nil {
			errs = append(errs, &ExtensionError{Name: name, Err: err})

			continue
		}
		if err := sch.Validate(facts[name]); err != nil {
			errs = append(errs, &ExtensionError{Name: name, Err: err})
		}
	}

	return errs
}

// wantSchema is the schema file that the fact of the extension name needs:
// <name>.schema.json, and the module and the module version of the
// extension when the _gohai of facts lists it, such as
// "acme.raid.schema.json of github.com/acme/gohai-raid v1.2.0".
func wantSchema(
	facts map[string]any,
	name string,
) string {
	file := SchemaFileName(name)
	run, _ := facts["_gohai"].(map[string]any)
	exts, _ := run["extensions"].([]any)
	for _, e := range exts {
		ext, _ := e.(map[string]any)
		module, _ := ext["module"].(string)
		version, _ := ext["module_version"].(string)
		if ext["name"] == name && module != "" {
			return file + " of " + strings.TrimSpace(module+" "+version)
		}
	}

	return file
}
