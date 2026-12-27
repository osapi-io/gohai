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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/spec"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

func newValidateCommand() *cobra.Command {
	var (
		file        string
		schemaPaths []string
	)

	cmd := &cobra.Command{
		Use:   verbValidate,
		Short: "Validate JSON against the gohai schema",
		Long: `It checks a document of facts against the JSON Schema that this gohai
embeds. It reads from --file or stdin. Exits 0 if valid, 1 if invalid. With --json,
it prints the number of facts, whether each is valid, each problem with
the JSON pointer of its value, and the fix of each rule.

The facts of an extension (a key such as acme.raid) pass with any value,
unless the binary has an extension, such as one that gohai xbuild built, or
--schema gives the schema of an extension. Then each extension
fact is checked against its schema, and an extension fact with no schema
fails. The error names the file that it needs, <vendor>.<name>.schema.json,
and the module and the module version of the extension that _gohai of the
document lists. A --schema file replaces the schema of the extension of
its name in the binary. A program writes the schema of its extension with
validate.WriteExtensionSchema.

The rules:

` + spec.FactChecks().Help(),
		Example: `  gohai collect --pretty | gohai validate
  gohai validate --file facts.json
  gohai validate --file facts.json --schema ./schemas/ --json`,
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
				schemaPaths,
				cli.WantsJSON(c),
			)
		},
	}

	cmd.Flags().StringVar(&file, "file", "", "The JSON file to read (default: stdin)")
	cmd.Flags().StringSliceVar(
		&schemaPaths,
		"schema",
		nil,
		"A <vendor>.<name>.schema.json file, or a directory of them (repeatable)",
	)

	return cmd
}

// errInvalid is the error of validate for a document that breaks the
// schema. validate writes the details first, so gohai writes nothing more.
var errInvalid = cli.Reported("schema validation failed")

// errNoInput is the error of validate when there is no JSON to read.
var errNoInput = errors.New("no input: pass --file or pipe JSON to stdin")

func runValidate(
	in io.Reader,
	out io.Writer,
	errOut io.Writer,
	file string,
	schemaPaths []string,
	asJSON bool,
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
	if len(schemaPaths) > 0 {
		files, err := validate.LoadExtensionSchemas(hostFS, schemaPaths...)
		if err != nil {
			return err
		}
		maps.Copy(schemas, files)
	}
	if len(schemas) > 0 {
		opts = append(opts, validate.WithExtensionSchemas(schemas))
	}

	err = validate.JSON(input, opts...)
	if asJSON {
		return writeFactValidation(out, input, err)
	}
	if err != nil {
		cli.Print(errOut, cli.Failure(errOut, "schema validation failed"))
		cli.Print(errOut, "")
		cli.Print(errOut, cli.Mute(errOut, err.Error()))
		cli.Print(errOut, "")

		return errInvalid
	}

	cli.Print(out, cli.Success(out, "schema valid"))

	return nil
}

// factValidation is what gohai validate prints with --json: the number of
// facts of the document, whether each passes, each problem, and the fix of
// each rule that one breaks.
type factValidation struct {
	Facts    int                `json:"facts"`
	Valid    bool               `json:"valid"`
	Problems []spec.FactProblem `json:"problems,omitempty"`
	Fixes    map[string]string  `json:"fixes,omitempty"`
}

// writeFactValidation writes the validation of input, whose error of
// validate.JSON is err. A document that is not JSON is the error.
func writeFactValidation(
	out io.Writer,
	input []byte,
	err error,
) error {
	problems, err := spec.FactProblems(err)
	if err != nil {
		return err
	}
	// validate.JSON parsed input, so it is a JSON document, and a document
	// that is not an object has no facts.
	var facts map[string]json.RawMessage
	_ = json.Unmarshal(input, &facts) //nolint:errcheck // validate.JSON parsed it
	// A fact is the key of a collector: a built-in or an extension, and not
	// collect_time or _errors.
	builtins := gohai.BuiltinNames()
	n := 0
	for key := range facts {
		if slices.Contains(builtins, key) || collector.IsExtensionName(key) {
			n++
		}
	}
	if err := writeJSON(out, factValidation{
		Facts:    n,
		Valid:    len(problems) == 0,
		Problems: problems,
		Fixes: fixes(problems, func(p spec.FactProblem) (string, string) {
			return p.Rule, p.Fix
		}),
	}); err != nil {
		return err
	}
	if len(problems) > 0 {
		return errInvalid
	}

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
