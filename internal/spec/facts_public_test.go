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

package spec_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/spec"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

type FactsPublicTestSuite struct {
	suite.Suite
}

func TestFactsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(FactsPublicTestSuite))
}

func (s *FactsPublicTestSuite) TestFactChecks() {
	tests := []struct {
		name         string
		validateFunc func(checks spec.Checks)
	}{
		{
			name: "the rules are the schema, then the schema of an extension",
			validateFunc: func(checks spec.Checks) {
				rules := make([]string, 0, len(checks))
				for _, c := range checks {
					rules = append(rules, c.Rule)
				}
				s.Equal([]string{spec.RuleFactSchema, spec.RuleExtensionSchema}, rules)
			},
		},
		{
			name: "each rule has what it requires and its fix",
			validateFunc: func(checks spec.Checks) {
				s.NotEmpty(checks)
				for _, c := range checks {
					s.NotEmpty(c.Requires)
					s.NotEmpty(c.Fix)
				}
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(spec.FactChecks())
		})
	}
}

func (s *FactsPublicTestSuite) TestFactProblems() {
	schemas := validate.WithExtensionSchemas(map[string][]byte{
		"acme.raid": []byte(`{"type": "object", "required": ["level"]}`),
	})
	tests := []struct {
		name         string
		err          func() error
		validateFunc func(problems []spec.FactProblem, err error)
	}{
		{
			name: "no error is no problem",
			err:  func() error { return nil },
			validateFunc: func(problems []spec.FactProblem, err error) {
				s.NoError(err)
				s.Empty(problems)
			},
		},
		{
			name: "an error that is not about a fact is the error",
			err:  func() error { return validate.JSON([]byte(`{`)) },
			validateFunc: func(problems []spec.FactProblem, err error) {
				s.ErrorContains(err, "parse JSON")
				s.Nil(problems)
			},
		},
		{
			name: "each value that breaks the schema is a problem at its JSON pointer",
			err:  func() error { return validate.JSON([]byte(`{"cpu": 7, "a~b/c": 1}`)) },
			validateFunc: func(problems []spec.FactProblem, err error) {
				s.NoError(err)
				facts := map[string]bool{}
				for _, p := range problems {
					facts[p.Fact] = true
					s.Equal(spec.RuleFactSchema, p.Rule)
					s.Equal(spec.FactChecks().Fix(spec.RuleFactSchema), p.Fix)
				}
				s.Contains(facts, "/cpu")
				s.Contains(facts, "")
			},
		},
		{
			name: "an extension fact is under its key, and one with no schema is its own rule",
			err: func() error {
				return validate.JSON([]byte(`{"acme.raid": {}, "acme.disk": {}}`), schemas)
			},
			validateFunc: func(problems []spec.FactProblem, err error) {
				s.NoError(err)
				byFact := map[string]spec.FactProblem{}
				for _, p := range problems {
					byFact[p.Fact] = p
				}
				s.Equal(spec.RuleFactSchema, byFact["/acme.raid"].Rule)
				s.Contains(byFact["/acme.raid"].Message, "missing property 'level'")
				s.Equal(spec.RuleExtensionSchema, byFact["/acme.disk"].Rule)
				s.Equal("no extension schema: acme.disk.schema.json.", byFact["/acme.disk"].Message)
			},
		},
		{
			name: "a token of a JSON pointer escapes ~ and /",
			err: func() error {
				return &validate.ExtensionError{Name: "a~b/c", Err: validate.ErrNoExtensionSchema}
			},
			validateFunc: func(problems []spec.FactProblem, err error) {
				s.NoError(err)
				s.Require().Len(problems, 1)
				s.Equal("/a~0b~1c", problems[0].Fact)
			},
		},
		{
			name: "an extension error that is not about the fact is the error",
			err: func() error {
				return &validate.ExtensionError{
					Name: "acme.raid",
					Err:  errors.New("compile schema"),
				}
			},
			validateFunc: func(problems []spec.FactProblem, err error) {
				s.EqualError(err, "acme.raid: compile schema")
				s.Nil(problems)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(spec.FactProblems(tt.err()))
		})
	}
}
