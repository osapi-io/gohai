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

package validate_test

import (
	"context"
	"encoding/json"
	iofs "io/fs"
	"math"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/failfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/invopop/jsonschema"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

// raidInfo is the fact of the test extension acme.raid.
type raidInfo struct {
	Level int    `json:"level"`
	Name  string `json:"name"`
}

// newRaid is a test extension called name whose fact is a raidInfo.
func newRaid(
	name string,
) *collector.Of[raidInfo] {
	return collector.New(
		name,
		collector.CategoryMisc,
		func(context.Context, source.Sources, collector.FactReader) (*raidInfo, error) {
			return &raidInfo{Level: 5, Name: "md0"}, nil
		},
	)
}

// arrayInfo is a fact with the field types that have no type name: a
// slice, a map, a pointer and a struct with no name.
type arrayInfo struct {
	Lines  []string          `json:"lines"`
	Labels map[string]string `json:"labels"`
	Raid   *raidInfo         `json:"raid"`
	Spare  struct {
		Slot int `json:"slot"`
	} `json:"spare"`
}

// nanInfo is a fact whose schema has a default that JSON cannot hold.
type nanInfo struct {
	Level float64 `json:"level"`
}

// JSONSchemaExtend gives the schema of nanInfo a default of NaN.
func (nanInfo) JSONSchemaExtend(
	schema *jsonschema.Schema,
) {
	schema.Default = math.NaN()
}

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// raidFacts is the JSON of a run with the acme.raid extension.
func (s *ExtensionPublicTestSuite) raidFacts() []byte {
	g, err := gohai.New(
		gohai.WithExtension(newRaid("acme.raid")),
		gohai.WithCollectors("acme.raid"),
	)
	s.Require().NoError(err)
	facts, err := g.Collect(context.Background())
	s.Require().NoError(err)
	b, err := facts.JSON()
	s.Require().NoError(err)

	return b
}

func (s *ExtensionPublicTestSuite) TestExtensionSchema() {
	tests := []struct {
		name         string
		ext          collector.Extension
		validateFunc func([]byte, error)
	}{
		{
			name: "is a JSON Schema of the fact, with its name as the title",
			ext:  newRaid("acme.raid"),
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				var doc struct {
					Title string                     `json:"title"`
					ID    string                     `json:"$id"`
					Defs  map[string]json.RawMessage `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal(b, &doc))
				s.Equal("acme.raid", doc.Title)
				s.Equal("https://gohai.dev/schemas/extensions/acme.raid.schema.json", doc.ID)
				s.Contains(doc.Defs, "AcmeRaidRaidInfo")
				s.Equal(byte('\n'), b[len(b)-1])
				s.NoError(validate.Compile(b))
			},
		},
		{
			name: "a fact with slice, map, pointer and unnamed struct fields has a schema",
			ext: collector.New(
				"acme.array",
				collector.CategoryMisc,
				func(context.Context, source.Sources, collector.FactReader) (*arrayInfo, error) {
					return &arrayInfo{Lines: []string{"md0"}}, nil
				},
			),
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Require().NoError(validate.Compile(b))
				s.Contains(string(b), "AcmeArrayArrayInfo")
				s.Contains(string(b), "AcmeArrayRaidInfo")
			},
		},
		{
			name: "a fact with a field that JSON cannot hold is an error, not a panic",
			ext: collector.New(
				"acme.run",
				collector.CategoryMisc,
				func(context.Context, source.Sources, collector.FactReader) (*struct {
					Run func() `json:"run"`
				}, error,
				) {
					return nil, nil
				},
			),
			validateFunc: func(b []byte, err error) {
				s.Nil(b)
				s.ErrorContains(err, `extension "acme.run": the fact`)
				s.ErrorContains(err, "unsupported type func()")
			},
		},
		{
			name: "a schema that JSON cannot hold is an error",
			ext: collector.New(
				"acme.nan",
				collector.CategoryMisc,
				func(context.Context, source.Sources, collector.FactReader) (*nanInfo, error) {
					return &nanInfo{}, nil
				},
			),
			validateFunc: func(b []byte, err error) {
				s.Nil(b)
				s.ErrorContains(err, `extension "acme.nan": encode the schema`)
				s.ErrorContains(err, "unsupported value: NaN")
			},
		},
		{
			name: "refuses a name that is not <vendor>.<name>",
			ext:  newRaid("raid"),
			validateFunc: func(_ []byte, err error) {
				s.ErrorContains(err, `extension "raid": the name is not <vendor>.<name>`)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(validate.ExtensionSchema(tt.ext))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestCheckExtensionSchema() {
	good, err := validate.ExtensionSchema(newRaid("acme.raid"))
	s.Require().NoError(err)
	tests := []struct {
		name         string
		schema       []byte
		validateFunc func(error)
	}{
		{
			name:   "the schema of an extension compiles",
			schema: good,
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name:   "a file that is not JSON is an error with the name",
			schema: []byte("not json"),
			validateFunc: func(err error) {
				s.ErrorContains(err, "extension schema acme.raid: unmarshal schema")
			},
		},
		{
			name:   "JSON that is not a JSON Schema is an error",
			schema: []byte(`{"type": 7}`),
			validateFunc: func(err error) {
				s.ErrorContains(err, "extension schema acme.raid: compile schema")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(validate.CheckExtensionSchema("acme.raid", tt.schema))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestWriteExtensionSchema() {
	tests := []struct {
		name         string
		ext          collector.Extension
		dir          string
		validateFunc func(avfs.VFS, string, error)
	}{
		{
			name: "writes <name>.schema.json in dir",
			ext:  newRaid("acme.raid"),
			dir:  "/schemas",
			validateFunc: func(fs avfs.VFS, path string, err error) {
				s.Require().NoError(err)
				s.Equal("/schemas/acme.raid.schema.json", path)
				got, err := fs.ReadFile(path)
				s.Require().NoError(err)
				want, err := validate.ExtensionSchema(newRaid("acme.raid"))
				s.Require().NoError(err)
				s.Equal(string(want), string(got))
			},
		},
		{
			name: "fails for a name that is not <vendor>.<name>",
			ext:  newRaid("raid"),
			dir:  "/schemas",
			validateFunc: func(_ avfs.VFS, _ string, err error) {
				s.ErrorContains(err, "the name is not <vendor>.<name>")
			},
		},
		{
			name: "fails when dir does not exist",
			ext:  newRaid("acme.raid"),
			dir:  "/missing",
			validateFunc: func(_ avfs.VFS, _ string, err error) {
				s.ErrorContains(err, "write extension schema")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := memfs.New()
			s.Require().NoError(fs.MkdirAll("/schemas", 0o700))
			path, err := validate.WriteExtensionSchema(fs, tt.dir, tt.ext)
			tt.validateFunc(fs, path, err)
		})
	}
}

func (s *ExtensionPublicTestSuite) TestLoadExtensionSchemas() {
	raidSchema, err := validate.ExtensionSchema(newRaid("acme.raid"))
	s.Require().NoError(err)

	tests := []struct {
		name         string
		files        map[string]string
		fail         avfs.FnVFS
		paths        []string
		validateFunc func(map[string][]byte, error)
	}{
		{
			name:  "reads a file by its name",
			files: map[string]string{"/s/acme.raid.schema.json": string(raidSchema)},
			paths: []string{"/s/acme.raid.schema.json"},
			validateFunc: func(got map[string][]byte, err error) {
				s.Require().NoError(err)
				s.Equal(string(raidSchema), string(got["acme.raid"]))
			},
		},
		{
			name: "reads the *.schema.json files of a directory, not of its subdirectories",
			files: map[string]string{
				"/s/acme.raid.schema.json":      "{}",
				"/s/acme.disk.schema.json":      "{}",
				"/s/README.md":                  "x",
				"/s/sub/acme.other.schema.json": "{}",
			},
			paths: []string{"/s"},
			validateFunc: func(got map[string][]byte, err error) {
				s.Require().NoError(err)
				s.Len(got, 2)
				s.Contains(got, "acme.raid")
				s.Contains(got, "acme.disk")
			},
		},
		{
			name: "joins the schemas of each path",
			files: map[string]string{
				"/a/acme.raid.schema.json": "{}",
				"/b/acme.disk.schema.json": "{}",
			},
			paths: []string{"/a", "/b/acme.disk.schema.json"},
			validateFunc: func(got map[string][]byte, err error) {
				s.Require().NoError(err)
				s.Len(got, 2)
			},
		},
		{
			name: "refuses two schemas of one extension",
			files: map[string]string{
				"/a/acme.raid.schema.json": "{}",
				"/b/acme.raid.schema.json": "{}",
			},
			paths: []string{"/a", "/b"},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "acme.raid has two schemas")
			},
		},
		{
			name:  "refuses a file name that is not <vendor>.<name>.schema.json",
			files: map[string]string{"/s/raid.json": "{}"},
			paths: []string{"/s/raid.json"},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "the file name is not <vendor>.<name>.schema.json")
			},
		},
		{
			name:  "refuses a directory with no schema",
			files: map[string]string{"/s/README.md": "x"},
			paths: []string{"/s"},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "no *.schema.json file")
			},
		},
		{
			name:  "fails when a schema file cannot be read",
			files: map[string]string{"/s/acme.raid.schema.json": "{}"},
			fail:  avfs.FnReadFile,
			paths: []string{"/s"},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "read extension schema")
			},
		},
		{
			name:  "fails when a directory cannot be read",
			files: map[string]string{"/s/acme.raid.schema.json": "{}"},
			fail:  avfs.FnReadDir,
			paths: []string{"/s"},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "extension schemas")
			},
		},
		{
			name:  "fails for a path that does not exist",
			paths: []string{"/missing"},
			validateFunc: func(_ map[string][]byte, err error) {
				s.ErrorContains(err, "extension schemas")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := memfs.New()
			for path, body := range tt.files {
				s.Require().NoError(fs.MkdirAll(fs.Dir(path), 0o700))
				s.Require().NoError(fs.WriteFile(path, []byte(body), 0o600))
			}
			f := failfs.New(fs)
			s.Require().NoError(f.SetFailFunc(func(
				_ avfs.VFSBase,
				fn avfs.FnVFS,
				_ *failfs.FailParam,
			) error {
				if tt.fail != 0 && fn == tt.fail {
					return iofs.ErrPermission
				}

				return nil
			}))
			tt.validateFunc(validate.LoadExtensionSchemas(f, tt.paths...))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestWithExtensionSchemas() {
	raidSchema, err := validate.ExtensionSchema(newRaid("acme.raid"))
	s.Require().NoError(err)
	facts := s.raidFacts()

	tests := []struct {
		name         string
		data         []byte
		opts         []validate.Option
		validateFunc func(error)
	}{
		{
			name: "without the option, any extension fact passes",
			data: []byte(
				`{"collect_time": "2026-01-01T00:00:00Z", "collect_duration_ns": 1, "acme.raid": "not an object"}`,
			),
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "the facts of a run pass the schema of the extension",
			data: facts,
			opts: []validate.Option{
				validate.WithExtensionSchemas(map[string][]byte{"acme.raid": raidSchema}),
			},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "a fact that breaks the schema of its extension fails",
			data: []byte(`{"acme.raid": {"level": "five"}}`),
			opts: []validate.Option{
				validate.WithExtensionSchemas(map[string][]byte{"acme.raid": raidSchema}),
			},
			validateFunc: func(err error) {
				s.ErrorContains(err, "acme.raid: ")
				s.NotErrorIs(err, validate.ErrNoExtensionSchema)
				var ee *validate.ExtensionError
				s.Require().ErrorAs(err, &ee)
				s.Equal("acme.raid", ee.Name)
			},
		},
		{
			name: "an extension fact with no schema fails",
			data: []byte(`{"acme.disk": {}}`),
			opts: []validate.Option{
				validate.WithExtensionSchemas(map[string][]byte{"acme.raid": raidSchema}),
			},
			validateFunc: func(err error) {
				s.ErrorIs(err, validate.ErrNoExtensionSchema)
				s.ErrorContains(err, "acme.disk: no extension schema: acme.disk.schema.json")
				var ee *validate.ExtensionError
				s.Require().ErrorAs(err, &ee)
				s.Equal("acme.disk", ee.Name)
			},
		},
		{
			name: "an extension fact with no schema names the module version that _gohai lists",
			data: []byte(
				`{"acme.disk": {}, "acme.tape": {}, "_gohai": {"version": "v1.21.0", "extensions": [` +
					`{"name": "acme.raid", "kind": "collector", "module": "github.com/acme/gohai-raid", "module_version": "v1.2.0"},` +
					`{"name": "acme.disk", "kind": "collector", "module": "github.com/acme/gohai-disk", "module_version": "v0.3.0"},` +
					`{"name": "acme.tape", "kind": "collector", "module": "", "module_version": ""}]}}`,
			),
			opts: []validate.Option{
				validate.WithExtensionSchemas(map[string][]byte{"acme.raid": raidSchema}),
			},
			validateFunc: func(err error) {
				s.ErrorIs(err, validate.ErrNoExtensionSchema)
				s.ErrorContains(
					err,
					"acme.disk: no extension schema: acme.disk.schema.json of github.com/acme/gohai-disk v0.3.0",
				)
				s.ErrorContains(err, "acme.tape: no extension schema: acme.tape.schema.json")
				s.NotContains(err.Error(), "acme.tape.schema.json of")
			},
		},
		{
			name: "an empty set of schemas still makes each extension fact need one",
			data: []byte(`{"acme.disk": {}}`),
			opts: []validate.Option{validate.WithExtensionSchemas(map[string][]byte{})},
			validateFunc: func(err error) {
				s.ErrorIs(err, validate.ErrNoExtensionSchema)
			},
		},
		{
			name: "two options join their schemas",
			data: []byte(
				`{"collect_time": "2026-01-01T00:00:00Z", "collect_duration_ns": 1, "acme.raid": {"level": 1, "name": "md0"}, "acme.disk": {}}`,
			),
			opts: []validate.Option{
				validate.WithExtensionSchemas(map[string][]byte{"acme.raid": raidSchema}),
				validate.WithExtensionSchemas(map[string][]byte{"acme.disk": []byte(`{}`)}),
			},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "a schema that does not compile fails for its extension",
			data: []byte(`{"acme.raid": {}}`),
			opts: []validate.Option{
				validate.WithExtensionSchemas(
					map[string][]byte{"acme.raid": []byte(`{"type": 5}`)},
				),
			},
			validateFunc: func(err error) {
				s.ErrorContains(err, "acme.raid: compile schema")
			},
		},
		{
			name: "a document that is not an object fails only the main schema",
			data: []byte(`[]`),
			opts: []validate.Option{validate.WithExtensionSchemas(nil)},
			validateFunc: func(err error) {
				s.Error(err)
				s.NotErrorIs(err, validate.ErrNoExtensionSchema)
			},
		},
		{
			name: "the errors of the main schema and of the extensions join",
			data: []byte(`{"cpu": 7, "acme.disk": {}}`),
			opts: []validate.Option{validate.WithExtensionSchemas(nil)},
			validateFunc: func(err error) {
				s.ErrorIs(err, validate.ErrNoExtensionSchema)
				s.ErrorContains(err, "/cpu")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(validate.JSON(tt.data, tt.opts...))
		})
	}
}
