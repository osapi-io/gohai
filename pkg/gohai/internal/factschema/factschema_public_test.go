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

package factschema_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/internal/factschema"
)

type diskInfo struct {
	Size int `json:"size"`
}

type arrayInfo struct {
	Lines   []string          `json:"lines"`
	Labels  map[string]string `json:"labels"`
	Disk    *diskInfo         `json:"disk"`
	Members []diskInfo        `json:"members"`
	Spare   struct {
		Slot int `json:"slot"`
	} `json:"spare"`
}

type FactschemaPublicTestSuite struct {
	suite.Suite
}

func TestFactschemaPublicTestSuite(t *testing.T) {
	suite.Run(t, new(FactschemaPublicTestSuite))
}

// funcInfo has a field that JSON cannot hold.
type funcInfo struct {
	Run func() `json:"run"`
}

func (s *FactschemaPublicTestSuite) TestExtensionError() {
	sch, err := factschema.Extension("acme.run", reflect.TypeFor[funcInfo]())
	s.Nil(sch)
	s.ErrorContains(
		err,
		"the fact factschema_test.funcInfo has no JSON Schema: unsupported type func()",
	)
}

func (s *FactschemaPublicTestSuite) TestExtension() {
	tests := []struct {
		name         string
		ext          string
		t            reflect.Type
		validateFunc func(ref string, defs []string)
	}{
		{
			name: "a struct is a definition with the name of the extension in front",
			ext:  "acme-corp.disk_io",
			t:    reflect.TypeFor[diskInfo](),
			validateFunc: func(ref string, defs []string) {
				s.Equal("#/$defs/AcmeCorpDiskIoDiskInfo", ref)
				s.Equal([]string{"AcmeCorpDiskIoDiskInfo"}, defs)
			},
		},
		{
			name: "slice, map, pointer and unnamed struct fields need no name",
			ext:  "acme.raid",
			t:    reflect.TypeFor[arrayInfo](),
			validateFunc: func(ref string, defs []string) {
				s.Equal("#/$defs/AcmeRaidArrayInfo", ref)
				s.ElementsMatch([]string{"AcmeRaidArrayInfo", "AcmeRaidDiskInfo"}, defs)
			},
		},
		{
			name: "an unnamed struct is the schema itself, with no definition",
			ext:  "acme.raid",
			t: reflect.TypeFor[struct {
				Lines []string `json:"lines"`
			}](),
			validateFunc: func(ref string, defs []string) {
				s.Empty(ref)
				s.Empty(defs)
			},
		},
		{
			name: "another type is the schema itself, with no definition",
			ext:  "acme.count",
			t:    reflect.TypeFor[int](),
			validateFunc: func(ref string, defs []string) {
				s.Empty(ref)
				s.Empty(defs)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			sch, err := factschema.Extension(tt.ext, tt.t)
			s.Require().NoError(err)
			var defs []string
			for name := range sch.Definitions {
				defs = append(defs, name)
			}
			tt.validateFunc(sch.Ref, defs)
		})
	}
}
