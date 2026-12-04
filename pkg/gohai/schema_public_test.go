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
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/validate"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/schemas"
)

type SchemaPublicTestSuite struct {
	suite.Suite
}

func TestSchemaPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SchemaPublicTestSuite))
}

// nestedInfo is a fact with a struct in it, which gets its own definition.
type nestedInfo struct {
	Disk raidInfo `json:"disk"`
}

// nestedExtension is an extension whose fact is nestedInfo.
type nestedExtension struct {
	gohai.Extension[nestedInfo]
}

// Category is misc.
func (*nestedExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Collect gives no fact.
func (*nestedExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return nil, nil
}

func (s *SchemaPublicTestSuite) TestSchema() {
	// facts is a document with the fact value under the name acme.raid.
	facts := func(value string) []byte {
		return []byte(`{"collect_time":"2026-04-11T12:00:00Z","collect_duration_ns":1,` +
			`"acme.raid":` + value + `}`)
	}
	tests := []struct {
		name         string
		opts         []gohai.Option
		validateFunc func([]byte, error)
	}{
		{
			name: "with no extensions it is the committed schema",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Equal(string(schemas.SchemaJSON), string(b))
			},
		},
		{
			name: "with no extensions an extension's fact of any type passes",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.NoError(validate.JSONWith(b, facts(`"two disks"`)))
			},
		},
		{
			name: "with no extensions a key that is not an extension's name fails",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Error(validate.JSONWith(b, []byte(
					`{"collect_time":"2026-04-11T12:00:00Z","collect_duration_ns":1,"raid":{}}`,
				)))
			},
		},
		{
			name: "an extension's fact is under its name, with the schema of its type",
			opts: []gohai.Option{
				gohai.WithExtension(newRaidExtension("acme.raid", giving(nil, nil))),
			},
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				var doc struct {
					Defs map[string]struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal(b, &doc))
				s.JSONEq(
					`{"$ref":"#/$defs/AcmeRaidRaidInfo"}`,
					string(doc.Defs["Facts"].Properties["acme.raid"]),
				)
				s.Contains(doc.Defs["AcmeRaidRaidInfo"].Properties, "disks")
				s.NoError(validate.JSONWith(b, facts(`{"disks":2}`)))
				s.Error(validate.JSONWith(b, facts(`"two disks"`)))
			},
		},
		{
			name: "a struct in an extension's fact has its own definition",
			opts: []gohai.Option{
				gohai.WithExtension(&nestedExtension{
					Extension: gohai.NewExtension[nestedInfo]("acme.nested"),
				}),
			},
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				var doc struct {
					Defs map[string]json.RawMessage `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal(b, &doc))
				s.Contains(doc.Defs, "AcmeNestedNestedInfo")
				s.Contains(doc.Defs, "AcmeNestedRaidInfo")
			},
		},
		{
			name: "an extension's fact that is not a struct has the schema of its type",
			opts: []gohai.Option{
				gohai.WithExtension(&countExtension{
					Extension: gohai.NewExtension[int]("acme.raid"),
				}),
			},
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				var doc struct {
					Defs map[string]struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal(b, &doc))
				s.JSONEq(`{"type":"integer"}`, string(doc.Defs["Facts"].Properties["acme.raid"]))
				s.NoError(validate.JSONWith(b, facts(`2`)))
				s.Error(validate.JSONWith(b, facts(`"two disks"`)))
			},
		},
		{
			name: "two extensions whose types get one name are an error",
			opts: []gohai.Option{
				gohai.WithExtension(newRaidExtension("acme.raid-x", giving(nil, nil))),
				gohai.WithExtension(newRaidExtension("acme.raid_x", giving(nil, nil))),
			},
			validateFunc: func(b []byte, err error) {
				s.Nil(b)
				s.EqualError(
					err,
					`extension "acme.raid_x": schema type AcmeRaidXRaidInfo is already defined`,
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
