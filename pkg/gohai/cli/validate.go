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

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/spf13/cobra"

	term "github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/validate"
)

func newValidateCommand(
	cfg config,
) *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate JSON against the gohai schema",
		Long: `Validate a gohai JSON document against the JSON Schema that gohai schema
prints: the built-in collectors, and the fact of each extension of this
binary.

Reads from --file or stdin. Exits 0 if valid, 1 if invalid.

Examples:
  gohai collect --pretty | gohai validate
  gohai validate --file facts.json`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			return runValidate(c.InOrStdin(), c.OutOrStdout(), c.ErrOrStderr(), file, cfg)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "Path to JSON file (default: stdin)")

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
	cfg config,
) error {
	input, err := readInput(in, file)
	if err != nil {
		return err
	}
	schema, err := schemaFn(cfg.gohai...)
	if err != nil {
		return fmt.Errorf("build the schema: %w", err)
	}

	if err := validate.JSONWith(schema, input); err != nil {
		term.Print(errOut, term.Failure(errOut, "schema validation failed"))
		term.Print(errOut, "")
		term.Print(errOut, term.Mute(errOut, err.Error()))
		term.Print(errOut, "")

		return schemaError{err: err}
	}

	term.Print(out, term.Success(out, "schema valid"))

	return nil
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
