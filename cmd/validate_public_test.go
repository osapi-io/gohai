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

package cmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/spec"
)

type ValidatePublicTestSuite struct {
	suite.Suite
}

func TestValidatePublicTestSuite(t *testing.T) {
	suite.Run(t, new(ValidatePublicTestSuite))
}

// factsFiles writes, to a file system that validate then reads, the facts of
// an uptime collect as valid.json, and a document that breaks the schema as
// invalid.json. It returns the facts, the two paths, a path that does not
// exist, and the restore of the file system.
func factsFiles(
	s *suite.Suite,
) ([]byte, string, string, string, func()) {
	fs := memfs.New()
	dir := "/facts"
	s.Require().NoError(fs.MkdirAll(dir, 0o700))
	valid := fs.Join(dir, "valid.json")
	invalid := fs.Join(dir, "invalid.json")
	var facts bytes.Buffer
	s.Require().Zero(cmd.Execute(context.Background(), cmd.New(),
		[]string{"collect", "--no-defaults", "--collector.uptime"},
		strings.NewReader(""), &facts, io.Discard))
	s.Require().NoError(fs.WriteFile(valid, facts.Bytes(), 0o600))
	s.Require().NoError(fs.WriteFile(invalid, []byte(`{"cpu": 7}`), 0o600))

	return facts.Bytes(), valid, invalid, fs.Join(dir, "missing.json"), cmd.SetHostFS(fs)
}

func (s *ValidatePublicTestSuite) TestReadInput() {
	facts, _, _, missing, restore := factsFiles(&s.Suite)
	defer restore()
	devNull, err := os.Open(os.DevNull)
	s.Require().NoError(err)
	defer func() { _ = devNull.Close() }()

	tests := []executeCase{
		{
			name: "validate reads stdin",
			args: []string{"validate"},
			in:   bytes.NewReader(facts),
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "schema valid")
			},
		},
		{
			name: "validate fails a file that is missing",
			args: []string{"validate", "--file", missing},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "read file")
			},
		},
		{
			name: "validate refuses a terminal on stdin",
			args: []string{"validate"},
			in:   devNull,
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "no input")
			},
		},
		{
			name: "validate refuses empty stdin",
			args: []string{"validate"},
			in:   strings.NewReader(""),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "no input")
			},
		},
		{
			name: "validate fails when stdin fails",
			args: []string{"validate"},
			in:   iotest.ErrReader(errors.New("stdin closed")),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "read stdin: stdin closed")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *ValidatePublicTestSuite) TestRunValidate() {
	_, valid, invalid, _, restore := factsFiles(&s.Suite)
	defer restore()

	tests := []executeCase{
		{
			name: "validate passes a valid file",
			args: []string{"validate", "--file", valid},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "schema valid")
			},
		},
		{
			name: "validate fails a document that breaks the schema, and prints the details once",
			args: []string{"validate", "--file", invalid},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "schema validation failed")
				s.NotContains(errOut, "error:")
			},
		},
		{
			name: "validate --json of a valid file is valid, with the number of its facts, not its metadata",
			args: []string{"validate", "--file", valid, "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				var doc factValidation
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.True(doc.Valid)
				s.Equal(1, doc.Facts)
				s.Empty(doc.Problems)
			},
		},
		{
			name: "validate --json of a document that breaks the schema has each problem, and its fix",
			args: []string{"validate", "--file", invalid, "-j"},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(errOut)
				var doc factValidation
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.False(doc.Valid)
				s.Equal(1, doc.Facts)
				s.Contains(doc.Problems, spec.FactProblem{
					Fact:    "/cpu",
					Rule:    spec.RuleFactSchema,
					Message: "got number, want object.",
					Fix:     spec.FactChecks().Fix(spec.RuleFactSchema),
				})
				s.Equal(spec.FactChecks().Fix(spec.RuleFactSchema), doc.Fixes[spec.RuleFactSchema])
			},
		},
		{
			name: "validate --json fails when its output fails",
			args: []string{"validate", "--file", valid, "--json"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

// factValidation is what gohai validate --json prints.
type factValidation struct {
	Facts    int                `json:"facts"`
	Valid    bool               `json:"valid"`
	Problems []spec.FactProblem `json:"problems"`
	Fixes    map[string]string  `json:"fixes"`
}

func (s *ValidatePublicTestSuite) TestRunValidateExtensionSchemas() {
	fs := memfs.New()
	restore := cmd.SetHostFS(fs)
	defer restore()
	s.Require().NoError(fs.MkdirAll("/schemas", 0o700))
	s.Require().NoError(fs.WriteFile("/schemas/acme.raid.schema.json",
		[]byte(`{"type": "object", "required": ["level"]}`), 0o600))
	base := `"collect_time": "2026-01-01T00:00:00Z", "collect_duration_ns": 1`
	s.Require().NoError(fs.WriteFile("/good.json",
		[]byte(`{`+base+`, "acme.raid": {"level": 5}}`), 0o600))
	s.Require().NoError(fs.WriteFile("/bad.json",
		[]byte(`{`+base+`, "acme.raid": {}}`), 0o600))
	s.Require().NoError(fs.WriteFile("/unknown.json",
		[]byte(`{`+base+`, "acme.disk": {}}`), 0o600))
	s.Require().NoError(fs.WriteFile("/listed.json",
		[]byte(`{`+base+`, "acme.disk": {}, "_gohai": {"version": "v1.21.0", "extensions": [`+
			`{"name": "acme.disk", "kind": "collector", "module": "github.com/acme/gohai-disk", "module_version": "v0.3.0"}]}}`),
		0o600))
	s.Require().NoError(fs.WriteFile("/notjson.json", []byte(`{`), 0o600))
	s.Require().NoError(fs.MkdirAll("/broken", 0o700))
	s.Require().NoError(fs.WriteFile("/broken/acme.raid.schema.json",
		[]byte(`{"type": 7}`), 0o600))

	tests := []executeCase{
		{
			name: "an extension fact passes with no --schema",
			args: []string{"validate", "--file", "/unknown.json"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "schema valid")
			},
		},
		{
			name: "an extension fact passes the schema in a directory",
			args: []string{"validate", "--file", "/good.json", "--schema", "/schemas"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "schema valid")
			},
		},
		{
			name: "an extension fact that breaks its schema fails",
			args: []string{
				"validate", "--file", "/bad.json",
				"--schema", "/schemas/acme.raid.schema.json",
			},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "acme.raid: ")
				s.Contains(errOut, "missing property 'level'")
			},
		},
		{
			name: "an extension fact with no schema fails",
			args: []string{
				"validate",
				"--file",
				"/unknown.json",
				"--schema",
				"/schemas",
			},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "acme.disk: no extension schema")
			},
		},
		{
			name: "an extension fact with no schema names the file and the module version that _gohai lists",
			args: []string{"validate", "--file", "/listed.json", "--schema", "/schemas"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(
					errOut,
					"acme.disk: no extension schema: acme.disk.schema.json of github.com/acme/gohai-disk v0.3.0",
				)
			},
		},
		{
			name: "with --json, an extension fact that breaks its schema is a problem at its key",
			args: []string{
				"validate", "--file", "/bad.json", "--json",
				"--schema", "/schemas/acme.raid.schema.json",
			},
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				var doc factValidation
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Require().Len(doc.Problems, 1)
				s.Equal("/acme.raid", doc.Problems[0].Fact)
				s.Equal(spec.RuleFactSchema, doc.Problems[0].Rule)
				s.Contains(doc.Problems[0].Message, "missing property 'level'")
			},
		},
		{
			name: "with --json, an extension fact with no schema is a problem of its rule",
			args: []string{
				"validate", "--file", "/unknown.json", "--json", "--schema", "/schemas",
			},
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				var doc factValidation
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Equal([]spec.FactProblem{{
					Fact:    "/acme.disk",
					Rule:    spec.RuleExtensionSchema,
					Message: "no extension schema: acme.disk.schema.json.",
					Fix:     spec.FactChecks().Fix(spec.RuleExtensionSchema),
				}}, doc.Problems)
			},
		},
		{
			name: "with --json, a document that is not JSON is a JSON error",
			args: []string{"validate", "--file", "/notjson.json", "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(out)
				s.Contains(errOut, `"reason":"error"`)
				s.Contains(errOut, "parse JSON")
			},
		},
		{
			name: "with --json, a schema that does not compile is a JSON error",
			args: []string{"validate", "--file", "/good.json", "--schema", "/broken", "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(out)
				s.Contains(errOut, `"reason":"error"`)
				s.Contains(errOut, "acme.raid.schema.json")
			},
		},
		{
			name: "a path of schemas that does not exist fails",
			args: []string{"validate", "--file", "/good.json", "--schema", "/missing"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "extension schemas")
			},
		},
	}

	runExecute(&s.Suite, tests)
}
