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
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/spec"
)

type GuidePublicTestSuite struct {
	suite.Suite
}

func TestGuidePublicTestSuite(t *testing.T) {
	suite.Run(t, new(GuidePublicTestSuite))
}

// sample is a Spec of two kinds, the second with no term.
var sample = spec.Spec{
	Kinds: []spec.Kind{{Kind: "a", Title: "Kind A"}, {Kind: "b", Title: "Kind B"}},
	Terms: []spec.Term{
		{Kind: "a", Name: "one", Does: "does one", When: "always"},
		{Kind: "a", Name: "two", Does: "does two", When: "never"},
	},
}

func (s *GuidePublicTestSuite) TestOf() {
	tests := []struct {
		name string
		kind string
		want []string
	}{
		{name: "the terms of a kind, in order", kind: "a", want: []string{"one", "two"}},
		{name: "a kind with no term has none", kind: "b", want: nil},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var got []string
			for _, t := range sample.Of(tt.kind) {
				got = append(got, t.Name)
			}
			s.Equal(tt.want, got)
		})
	}
}

func (s *GuidePublicTestSuite) TestSections() {
	got := sample.Sections()
	s.Require().Len(got, 2)
	s.Equal("Kind A", got[0].Title)
	s.Len(got[0].Terms, 2)
	s.Equal("b", got[1].Kind)
	s.Empty(got[1].Terms)
}

func (s *GuidePublicTestSuite) TestChecks() {
	checks := spec.Checks{
		{Rule: "name", Requires: "a name", Fix: "give a name"},
		{Rule: "facts", Requires: "a field", Fix: "add a field"},
	}
	tests := []struct {
		name         string
		validateFunc func()
	}{
		{
			name: "Requires and Fix are those of the rule",
			validateFunc: func() {
				s.Equal("a field", checks.Requires("facts"))
				s.Equal("give a name", checks.Fix("name"))
			},
		},
		{
			name: "a rule with no check has no words",
			validateFunc: func() {
				s.Empty(checks.Requires("nope"))
				s.Empty(checks.Fix("nope"))
			},
		},
		{
			name: "Help has an item for each rule, with its fix",
			validateFunc: func() {
				s.Equal(
					"- `name`: a name Fix: give a name\n- `facts`: a field Fix: add a field\n",
					checks.Help(),
				)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc()
		})
	}
}

// checkSpec checks a Spec that a group declares: each term is of one of its
// kinds, each kind has a term, and each term says what it does and when.
func checkSpec(
	s *suite.Suite,
	sp spec.Spec,
) {
	kinds := map[string]bool{}
	for _, k := range sp.Kinds {
		kinds[k.Kind] = true
		s.NotEmpty(k.Title)
		s.NotEmpty(sp.Of(k.Kind))
	}
	for _, t := range sp.Terms {
		s.True(kinds[t.Kind])
		s.NotEmpty(t.Name)
		s.NotEmpty(t.Does)
		s.NotEmpty(t.When)
	}
	// The last kind is what gohai does not support yet, and each of its
	// terms tells an agent to stop and tell the person.
	s.Require().NotEmpty(sp.Kinds)
	last := sp.Kinds[len(sp.Kinds)-1]
	s.Equal("Not supported yet", last.Title)
	for _, t := range sp.Of(last.Kind) {
		s.Contains(t.When, "Stop, and tell the person", t.Name)
	}
}
