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

package cli_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/cli"
	"github.com/osapi-io/gohai/schemas"
)

type SchemaPublicTestSuite struct {
	suite.Suite
}

func TestSchemaPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SchemaPublicTestSuite))
}

func (s *SchemaPublicTestSuite) TestSchema() {
	tests := []executeCase{
		{
			name: "with no extensions it prints the committed schema",
			args: []string{"schema"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				s.Equal(string(schemas.SchemaJSON), out)
			},
		},
		{
			name: "it has each extension of the binary under its name",
			args: []string{"schema"},
			opts: []cli.Option{cli.WithExtension(newRaid())},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				var doc struct {
					Defs map[string]struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"$defs"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Contains(doc.Defs["Facts"].Properties, "acme.raid")
			},
		},
		{
			name: "a schema that cannot be built is an error",
			args: []string{"schema"},
			setup: func() func() {
				return cli.SetSchemaFn(func(...gohai.Option) ([]byte, error) {
					return nil, errors.New("type taken")
				})
			},
			validateFunc: func(code int, _ string, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "build the schema: type taken")
			},
		},
	}

	runExecute(&s.Suite, tests)
}
