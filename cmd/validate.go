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

package cmd

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

func newValidateCommand() *cobra.Command {
	var (
		file             string
		extensionSchemas []string
	)

	cmd := &cobra.Command{
		Use:   verbValidate,
		Short: "Validate JSON against the gohai schema",
		Long: `Validate a gohai JSON document against the embedded JSON Schema.

Reads from --file or stdin. Exits 0 if valid, 1 if invalid.

The facts of an extension (a key such as acme.raid) pass with any value,
unless the binary has an extension, such as one that gohai xbuild built, or
--extension-schemas gives the schema of an extension. Then each extension
fact is checked against its schema, and an extension fact with no schema
fails. A --extension-schemas file replaces the schema of the extension of
its name in the binary. A program writes the schema of its extension with
validate.WriteExtensionSchema.

Examples:
  gohai collect --pretty | gohai validate
  gohai validate --file facts.json
  gohai validate --file facts.json --extension-schemas ./schemas/`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			return runValidate(
				c.InOrStdin(),
				c.OutOrStdout(),
				c.ErrOrStderr(),
				file,
				extensionSchemas,
			)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "Path to JSON file (default: stdin)")
	cmd.Flags().StringArrayVar(
		&extensionSchemas,
		"extension-schemas",
		nil,
		"A <vendor>.<name>.schema.json file, or a directory of them (repeatable)",
	)

	return cmd
}

// schemaError is the error of validate for a document that breaks the
// schema. Its text is short, because validate prints the details first, and
// it wraps the details, so that errors.As reaches the error of the schema.
type schemaError struct {
	err error
}

// Error is the text that Execute prints after the details.
func (schemaError) Error() string { return "schema validation failed" }

// Unwrap is the error of the schema, with the details.
func (e schemaError) Unwrap() error { return e.err }

// errNoInput is the error of validate when there is no JSON to read.
var errNoInput = errors.New("no input: pass --file or pipe JSON to stdin")

func runValidate(
	in io.Reader,
	out io.Writer,
	errOut io.Writer,
	file string,
	extensionSchemas []string,
) error {
	input, err := readInput(in, file)
	if err != nil {
		return err
	}

	var opts []validate.Option
	schemas, err := compiledSchemas()
	if err != nil {
		return err
	}
	if len(extensionSchemas) > 0 {
		files, err := validate.LoadExtensionSchemas(hostFS, extensionSchemas...)
		if err != nil {
			return err
		}
		maps.Copy(schemas, files)
	}
	if len(schemas) > 0 {
		opts = append(opts, validate.WithExtensionSchemas(schemas))
	}

	if err := validate.JSON(input, opts...); err != nil {
		cli.Print(errOut, cli.Failure(errOut, "schema validation failed"))
		cli.Print(errOut, "")
		cli.Print(errOut, cli.Mute(errOut, err.Error()))
		cli.Print(errOut, "")

		return schemaError{err: err}
	}

	cli.Print(out, cli.Success(out, "schema valid"))

	return nil
}

// compiledSchemas is the schema of each extension of the binary, by name,
// such as one that gohai xbuild built.
func compiledSchemas() (map[string][]byte, error) {
	schemas := map[string][]byte{}
	for _, e := range extensionsFn() {
		b, err := validate.ExtensionSchema(e)
		if err != nil {
			return nil, fmt.Errorf("the schema of the extensions of this binary: %w", err)
		}
		schemas[e.Name()] = b
	}

	return schemas, nil
}

// hostFS is the file system that validate reads --file from.
var hostFS avfs.VFS = osfs.NewWithNoIdm()

// readInput is the JSON of file, or of in when file is empty. A terminal
// on in is no input: the user ran gohai validate with nothing piped.
func readInput(
	in io.Reader,
	file string,
) ([]byte, error) {
	if file != "" {
		data, err := hostFS.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read file %s: %w", file, err)
		}

		return data, nil
	}

	if f, ok := in.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			return nil, errNoInput
		}
	}

	data, err := io.ReadAll(in)
	if err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}

	if len(data) == 0 {
		return nil, errNoInput
	}

	return data, nil
}
