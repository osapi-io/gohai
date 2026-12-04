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

package gohai_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

// raidInfo is the fact of the test extension.
type raidInfo struct {
	Disks int     `json:"disks"`
	Ratio float64 `json:"ratio,omitempty"`
}

// raidExtension is an extension as a program writes one: it embeds
// collector.Of and writes Category and Collect. It is the code under test,
// not a double: gohai runs a copy of it, which a generated mock does not
// answer for.
type raidExtension struct {
	collector.Of[raidInfo]
	FS      avfs.VFS
	deps    []string
	collect func(avfs.VFS) (any, error)
}

// newRaid is an extension named name whose Collect is collect, and which
// depends on deps.
func newRaid(
	name string,
	collect func(avfs.VFS) (any, error),
	deps ...string,
) *raidExtension {
	return &raidExtension{Of: collector.NewOf[raidInfo](name), deps: deps, collect: collect}
}

// Category is misc.
func (r *raidExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Dependencies is deps.
func (r *raidExtension) Dependencies() []string {
	return r.deps
}

// Collect is collect, on the FS that gohai gave it.
func (r *raidExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return r.collect(r.FS)
}

// giving is a collect that gives out and err.
func giving(
	out any,
	err error,
) func(avfs.VFS) (any, error) {
	return func(avfs.VFS) (any, error) {
		return out, err
	}
}

// renamedExtension writes its own Name, which is not the name of its Of.
type renamedExtension struct {
	*raidExtension
}

// Name is not the name of its Of.
func (r renamedExtension) Name() string {
	return "acme.other"
}

// badSourceExtension has an FS field of a type that Wire cannot set.
type badSourceExtension struct {
	collector.Of[raidInfo]
	FS string
}

// Category is misc.
func (b *badSourceExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Collect gives no fact.
func (b *badSourceExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return nil, nil
}

// countExtension is an extension whose fact is not a struct, and which is
// not a pointer.
type countExtension struct {
	collector.Of[int]
}

// Category is misc.
func (c countExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Collect gives the count 7.
func (c countExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	n := 7

	return &n, nil
}

// cloudExtension reads over HTTP.
type cloudExtension struct {
	collector.Of[raidInfo]
	HTTP http.RoundTripper
}

// Category is cloud.
func (c *cloudExtension) Category() collector.Category {
	return collector.CategoryCloud
}

// Collect gives no fact.
func (c *cloudExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return nil, nil
}

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// collect runs gohai with only the collectors of opts, and returns the facts.
func (s *ExtensionPublicTestSuite) collect(
	opts ...gohai.Option,
) (*gohai.Facts, error) {
	g, err := gohai.New(opts...)
	if err != nil {
		return nil, err
	}

	return g.Collect(context.Background())
}

func (s *ExtensionPublicTestSuite) TestWithExtension() {
	raid := newRaid("acme.raid", giving(&raidInfo{Disks: 2}, nil))
	tests := []struct {
		name         string
		opts         []gohai.Option
		validateFunc func(*gohai.Facts, error)
	}{
		{
			name: "the fact of an extension reads back typed, with its status",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithEnabled("acme.raid")},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				info, ok := raid.From(f)
				s.True(ok)
				s.Equal(&raidInfo{Disks: 2}, info)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
				s.Contains(f.String(), "1 collectors")
			},
		},
		{
			name: "the fact of an extension is in the JSON under its name, and reads back typed",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithEnabled("acme.raid")},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				b, err := f.JSON()
				s.Require().NoError(err)
				s.Contains(string(b), `"acme.raid":{"disks":2}`)
				var back gohai.Facts
				s.Require().NoError(json.Unmarshal(b, &back))
				info, ok := raid.From(&back)
				s.True(ok)
				s.Equal(&raidInfo{Disks: 2}, info)
			},
		},
		{
			name: "the JSON of the facts passes the schema of the extension",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithEnabled("acme.raid")},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				b, err := f.JSON()
				s.Require().NoError(err)
				schema, err := gohai.Schema(gohai.WithExtension(raid))
				s.Require().NoError(err)
				s.NoError(validate.JSONWith(schema, b))
			},
		},
		{
			name: "the default set runs an extension",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", giving(&raidInfo{Disks: 1}, nil))),
				gohai.WithCollectors("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
			},
		},
		{
			name: "an extension that gives no fact is absent",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", giving(nil, nil))),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				_, ok := raid.From(f)
				s.False(ok)
				s.Equal(gohai.StatusAbsent, f.Status["acme.raid"])
			},
		},
		{
			name: "an extension that gives a type that is not its fact fails",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", giving(&struct{}{}, nil))),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				_, ok := raid.From(f)
				s.False(ok)
				s.Equal(gohai.StatusFailed, f.Status["acme.raid"])
				s.Equal(
					"gave a *struct {}, not the *gohai_test.raidInfo of its collector.Of",
					f.Errors["acme.raid"],
				)
			},
		},
		{
			name: "an extension that is not a pointer runs",
			opts: []gohai.Option{
				gohai.WithExtension(countExtension{Of: collector.NewOf[int]("acme.count")}),
				gohai.WithEnabled("acme.count"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				n, ok := collector.NewOf[int]("acme.count").From(f)
				s.True(ok)
				s.Equal(7, *n)
			},
		},
		{
			name: "an extension reads the sources of WithSources, and the caller's value does not change",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", func(fs avfs.VFS) (any, error) {
					b, err := fs.ReadFile("/etc/raid")
					if err != nil {
						return nil, err
					}

					return &raidInfo{Disks: len(b)}, nil
				})),
				gohai.WithSources(source.Sources{
					FS: sourcetest.FS(s.T(), map[string]string{"/etc/raid": "abc"}),
				}),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				info, ok := raid.From(f)
				s.True(ok)
				s.Equal(3, info.Disks)
			},
		},
		{
			name: "a name that is not <vendor>.<name> is an error",
			opts: []gohai.Option{gohai.WithExtension(newRaid("raid", giving(nil, nil)))},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(
					err,
					`extension "raid": want a name of the form <vendor>.<name>, in lower case`,
				)
			},
		},
		{
			name: "a Name method that is not the name of its Of is an error",
			opts: []gohai.Option{
				gohai.WithExtension(renamedExtension{newRaid("acme.raid", giving(nil, nil))}),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(
					err,
					`extension "acme.other": its collector.Of has the name "acme.raid", which From reads: remove its Name method`,
				)
			},
		},
		{
			name: "two extensions with one name are an error",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithExtension(raid)},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.ErrorContains(err, `register extension "acme.raid"`)
			},
		},
		{
			name: "an extension with a source field of the wrong type is an error",
			opts: []gohai.Option{
				gohai.WithExtension(
					&badSourceExtension{Of: collector.NewOf[raidInfo]("acme.bad")},
				),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.ErrorContains(err, `register extension "acme.bad"`)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(s.collect(tt.opts...))
		})
	}
	s.Nil(raid.FS, "gohai runs a copy, so the caller's value keeps its sources")
}

func (s *ExtensionPublicTestSuite) TestFactsJSON() {
	raid := newRaid("acme.raid", giving(nil, nil))
	tests := []struct {
		name         string
		run          func() ([]byte, error)
		validateFunc func([]byte, error)
	}{
		{
			name: "a fact that does not encode is an error",
			run: func() ([]byte, error) {
				f, err := s.collect(
					gohai.WithExtension(
						newRaid("acme.raid", giving(&raidInfo{Ratio: math.NaN()}, nil)),
					),
					gohai.WithEnabled("acme.raid"),
				)
				s.Require().NoError(err)

				return f.JSON()
			},
			validateFunc: func(_ []byte, err error) {
				s.ErrorContains(err, `encode extension "acme.raid"`)
			},
		},
		{
			name: "JSON that is not an object is an error",
			run: func() ([]byte, error) {
				var f gohai.Facts

				return nil, json.Unmarshal([]byte(`[1]`), &f)
			},
			validateFunc: func(_ []byte, err error) {
				var typeErr *json.UnmarshalTypeError
				s.True(errors.As(err, &typeErr))
			},
		},
		{
			name: "a field of the wrong type is an error",
			run: func() ([]byte, error) {
				var f gohai.Facts

				return nil, json.Unmarshal([]byte(`{"collect_time":5}`), &f)
			},
			validateFunc: func(_ []byte, err error) {
				s.ErrorContains(err, "collect_time")
			},
		},
		{
			name: "a key that is not an extension name is not a fact",
			run: func() ([]byte, error) {
				var f gohai.Facts
				s.Require().NoError(json.Unmarshal(
					[]byte(`{"collect_time":"2026-04-11T12:00:00Z","raid":{"disks":1}}`),
					&f,
				))
				_, ok := raid.From(&f)

				return json.Marshal(ok)
			},
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Equal("false", string(b))
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.run())
		})
	}
}

func (s *ExtensionPublicTestSuite) TestNewRegistry() {
	tests := []struct {
		name         string
		opts         []gohai.Option
		validateFunc func(gohai.Registry, error)
	}{
		{
			name: "has each extension, with its category",
			opts: []gohai.Option{gohai.WithExtension(newRaid("acme.raid", giving(nil, nil)))},
			validateFunc: func(reg gohai.Registry, err error) {
				s.Require().NoError(err)
				s.Contains(reg.Names(), "acme.raid")
				s.Equal("misc", reg.CategoryOf("acme.raid"))
			},
		},
		{
			name: "an extension that does not register is an error",
			opts: []gohai.Option{gohai.WithExtension(newRaid("raid", giving(nil, nil)))},
			validateFunc: func(_ gohai.Registry, err error) {
				s.ErrorContains(err, `extension "raid"`)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(gohai.NewRegistry(tt.opts...))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestCollectors() {
	// failAfter is readlog.Sources that fails once fail is true.
	fail := false
	failAfter := func(platform string) (source.Sources, *readlog.Log, error) {
		if fail {
			return source.Sources{}, nil, errors.New("example failure")
		}

		return readlog.Sources(platform)
	}
	tests := []struct {
		name         string
		opts         []gohai.Option
		fail         bool
		validateFunc func([]gohai.CollectorSpec, error)
	}{
		{
			name: "an extension comes after the built-ins, with its fields and its reads",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", func(fs avfs.VFS) (any, error) {
					_, err := fs.ReadFile("/etc/raid")

					return nil, err
				})),
			},
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				last := specs[len(specs)-1]
				s.Equal("acme.raid", last.Name)
				s.True(last.Extension)
				s.Empty(last.Constructor)
				s.Equal("github.com/osapi-io/gohai/pkg/gohai_test", last.Package)
				s.Equal([]gohai.Field{
					{Name: "disks", Type: "int"},
					{Name: "ratio", Type: "float64"},
				}, last.Fields)
				s.Len(last.Reads, len(gohai.SpecPlatforms()))
				s.Equal([]string{"/etc/raid"}, last.Reads[0].Files)
				s.False(specs[0].Extension)
			},
		},
		{
			name: "an extension that reads over HTTP says so",
			opts: []gohai.Option{
				gohai.WithExtension(&cloudExtension{Of: collector.NewOf[raidInfo]("acme.cloud")}),
			},
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				s.Equal(
					"the metadata service of acme.cloud, over HTTP",
					specs[len(specs)-1].Network,
				)
			},
		},
		{
			name: "an extension that panics is an error",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", func(avfs.VFS) (any, error) {
					panic("example panic")
				})),
			},
			validateFunc: func(_ []gohai.CollectorSpec, err error) {
				s.EqualError(
					err,
					`build the spec of extension "acme.raid": collector acme.raid panicked: example panic`,
				)
			},
		},
		{
			name: "an extension whose fact is not a struct has no fields",
			opts: []gohai.Option{
				gohai.WithExtension(countExtension{Of: collector.NewOf[int]("acme.count")}),
			},
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				s.Nil(specs[len(specs)-1].Fields)
			},
		},
		{
			name: "an empty host that cannot be made is an error",
			opts: []gohai.Option{gohai.WithExtension(newRaid("acme.raid", giving(nil, nil)))},
			fail: true,
			validateFunc: func(_ []gohai.CollectorSpec, err error) {
				s.EqualError(err, `build the spec of extension "acme.raid": example failure`)
			},
		},
	}

	defer gohai.SetReadlogSourcesFn(failAfter)()
	// The built-in list is built once, before any source fails.
	_, err := gohai.Collectors()
	s.Require().NoError(err)
	for _, tt := range tests {
		s.Run(tt.name, func() {
			fail = tt.fail
			defer func() { fail = false }()
			tt.validateFunc(gohai.Collectors(tt.opts...))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestSchema() {
	tests := []struct {
		name         string
		opts         []gohai.Option
		validateFunc func([]byte, error)
	}{
		{
			name: "with no extension it is the schema that validate embeds",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Equal(string(validate.Schema()), string(b))
			},
		},
		{
			name: "an extension with a struct fact has a definition and a property",
			opts: []gohai.Option{gohai.WithExtension(newRaid("acme.raid", giving(nil, nil)))},
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				var schema struct {
					Defs map[string]struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal(b, &schema))
				s.Contains(schema.Defs, "AcmeRaidRaidInfo")
				s.JSONEq(
					`{"$ref":"#/$defs/AcmeRaidRaidInfo"}`,
					string(schema.Defs["Facts"].Properties["acme.raid"]),
				)
			},
		},
		{
			name: "an extension whose fact is not a struct has its schema inline",
			opts: []gohai.Option{
				gohai.WithExtension(countExtension{Of: collector.NewOf[int]("acme.count")}),
			},
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				var schema struct {
					Defs map[string]struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal(b, &schema))
				s.JSONEq(
					`{"type":"integer"}`,
					string(schema.Defs["Facts"].Properties["acme.count"]),
				)
			},
		},
		{
			name: "two extensions with one schema type are an error",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", giving(nil, nil))),
				gohai.WithExtension(newRaid("acme.raid", giving(nil, nil))),
			},
			validateFunc: func(_ []byte, err error) {
				s.EqualError(
					err,
					`extension "acme.raid": schema type AcmeRaidRaidInfo is already defined`,
				)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(gohai.Schema(tt.opts...))
		})
	}
}
