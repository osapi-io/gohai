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

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/spec"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

type CollectorPublicTestSuite struct {
	suite.Suite
}

func TestCollectorPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CollectorPublicTestSuite))
}

func (s *CollectorPublicTestSuite) TestProblems() {
	fields := []catalog.Field{{Name: "x", Type: "string", Doc: "The x of the host."}}
	none := collector.NoPrivilege()
	builtins, err := catalog.Specs()
	s.Require().NoError(err)
	tests := []struct {
		name         string
		specs        []catalog.Spec
		validateFunc func(rules []string)
	}{
		{
			name:  "when the built-in collectors break no rule",
			specs: builtins,
			validateFunc: func(rules []string) {
				s.Empty(rules)
			},
		},
		{
			name: "when a field has no doc tag",
			specs: []catalog.Spec{{
				Name:     "a",
				Category: "system",
				Fields: []catalog.Field{
					{Name: "x", Type: "string", Doc: "The x of the host."},
					{Name: "y", Type: "string"},
					{Name: "z", Type: "string", Doc: "  "},
				},
				Privilege: none,
			}},
			validateFunc: func(rules []string) {
				s.Equal([]string{spec.RuleDoc, spec.RuleDoc}, rules)
			},
		},
		{
			name: "when two collectors have one name",
			specs: []catalog.Spec{
				{Name: "a", Category: "system", Fields: fields, Privilege: none},
				{Name: "a", Category: "system", Fields: fields, Privilege: none},
			},
			validateFunc: func(rules []string) {
				s.Equal([]string{spec.RuleName}, rules)
			},
		},
		{
			name: "when a name is not lowercase letters, digits and underscores",
			specs: []catalog.Spec{
				{Name: "Upper", Category: "system", Fields: fields, Privilege: none},
				{Name: "9lives", Category: "system", Fields: fields, Privilege: none},
				{Name: "has-dash", Category: "system", Fields: fields, Privilege: none},
				{Name: "", Category: "system", Fields: fields, Privilege: none},
			},
			validateFunc: func(rules []string) {
				s.Equal([]string{spec.RuleName, spec.RuleName, spec.RuleName, spec.RuleName}, rules)
			},
		},
		{
			name: "when the category is not one of the categories",
			specs: []catalog.Spec{
				{Name: "a", Category: "kitchen", Fields: fields, Privilege: none},
			},
			validateFunc: func(rules []string) {
				s.Equal([]string{spec.RuleCategory}, rules)
			},
		},
		{
			name:  "when gohai.Facts has no field for it",
			specs: []catalog.Spec{{Name: "a", Category: "system", Privilege: none}},
			validateFunc: func(rules []string) {
				s.Equal([]string{spec.RuleFacts}, rules)
			},
		},
		{
			name: "when a dependency is itself or not registered",
			specs: []catalog.Spec{
				{
					Name:         "a",
					Category:     "system",
					Fields:       fields,
					Dependencies: []string{"a", "missing"},
					Privilege:    none,
				},
			},
			validateFunc: func(rules []string) {
				s.Equal([]string{spec.RuleDependency, spec.RuleDependency}, rules)
			},
		},
		{
			name: "when a collector does not say what it needs privilege for",
			specs: []catalog.Spec{
				{Name: "a", Category: "system", Fields: fields},
				{
					Name:      "b",
					Category:  "system",
					Fields:    fields,
					Privilege: collector.Privilege{None: true, Needs: "/etc/shadow"},
				},
				{
					Name:      "c",
					Category:  "system",
					Fields:    fields,
					Privilege: collector.Privilege{Without: "locked", Status: collector.StatusOK},
				},
				{
					Name:     "d",
					Category: "system",
					Fields:   fields,
					Privilege: collector.Privilege{
						Needs:  "/etc/shadow",
						Status: collector.StatusOK,
					},
				},
				{
					Name:     "e",
					Category: "system",
					Fields:   fields,
					Privilege: collector.NeedsPrivilege(
						"/etc/shadow",
						"locked",
						collector.StatusOK,
					),
				},
			},
			validateFunc: func(rules []string) {
				s.Equal([]string{
					spec.RulePrivilege, spec.RulePrivilege, spec.RulePrivilege, spec.RulePrivilege,
				}, rules)
			},
		},
	}

	seen := map[string]bool{}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			var rules []string
			for _, p := range spec.Problems(tc.specs) {
				rules = append(rules, p.Rule)
				seen[p.Rule] = true
				s.NotEmpty(p.Message)
				// Every rule has a fix.
				s.NotEmpty(p.Fix)
			}
			tc.validateFunc(rules)
		})
	}

	// Each check is a rule that Problems applies, and each rule has
	// a check: the cases above trigger every one.
	for _, c := range spec.CollectorChecks() {
		s.Run("a case triggers the rule "+c.Rule, func() {
			s.NotEmpty(c.Requires)
			s.True(seen[c.Rule])
		})
	}
}
