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
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type CheckPublicTestSuite struct {
	suite.Suite
}

func TestCheckPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CheckPublicTestSuite))
}

// untagged is a fact with fields that From cannot give back.
type untagged struct {
	Disks  int
	Secret string  `json:"-"`
	Ratio  float64 `json:",omitempty"`
}

// private is a fact with a field that JSON does not hold, as a fact may.
type private struct {
	Disks int `json:"disks"`
	note  string
}

// rules is the rule of each problem.
func rules(
	problems []gohai.ExtensionProblem,
) []string {
	out := make([]string, 0, len(problems))
	for _, p := range problems {
		out = append(out, p.Rule)
	}

	return out
}

func (s *CheckPublicTestSuite) TestCheckExtensions() {
	none := giving(nil, nil)
	tests := []struct {
		name         string
		registered   []collector.Extension
		exts         func() []collector.Extension
		validateFunc func([]gohai.ExtensionProblem)
	}{
		{
			name: "an extension that keeps each rule has no problem",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid("acme.raid", none, collector.DependsOn("dmi"))}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Nil(got)
			},
		},
		{
			name: "a name that is not <vendor>.<name> breaks the name rule, with its fix",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid("Raid", none)}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Require().Len(got, 1)
				s.Equal(gohai.ExtensionProblem{
					Extension: "Raid",
					Rule:      gohai.RuleExtensionName,
					Message:   `the name "Raid" is not <vendor>.<name> in lower case.`,
					Fix:       "Give collector.New a name of your organization, a dot and the fact, such as acme.raid.",
				}, got[0])
			},
		},
		{
			name: "two extensions with one name are one problem",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid("acme.raid", none), newRaid("acme.raid", none)}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal([]string{gohai.RuleExtensionName}, rules(got))
				s.Equal("2 extensions have the name acme.raid.", got[0].Message)
			},
		},
		{
			name: "a category that is not a constant breaks the category rule",
			exts: func() []collector.Extension {
				return []collector.Extension{collector.New("acme.raid", "disks", none)}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal([]string{gohai.RuleExtensionCategory}, rules(got))
			},
		},
		{
			name: "no collect function breaks the collect rule",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid("acme.raid", nil)}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal([]string{gohai.RuleExtensionCollect}, rules(got))
			},
		},
		{
			name: "a nil extension breaks the collect rule",
			exts: func() []collector.Extension {
				var nilRaid *collector.Of[raidInfo]

				return []collector.Extension{nil, nilRaid}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal(
					[]string{gohai.RuleExtensionCollect, gohai.RuleExtensionCollect},
					rules(got),
				)
				s.Contains(got[0].Message, "an extension is nil")
			},
		},
		{
			name: "a dependency on itself, and on nothing, break the dependency rule",
			exts: func() []collector.Extension {
				return []collector.Extension{
					newRaid("acme.raid", none, collector.DependsOn("acme.raid", "nope")),
				}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal(
					[]string{gohai.RuleExtensionDependency, gohai.RuleExtensionDependency},
					rules(got),
				)
				s.Equal("the extension depends on itself.", got[0].Message)
				s.Equal(`the dependency "nope" is not a collector or an extension.`, got[1].Message)
			},
		},
		{
			name:       "a dependency on a registered extension keeps the rule",
			registered: []collector.Extension{newRaid("acme.cache", none)},
			exts: func() []collector.Extension {
				return []collector.Extension{
					newRaid("acme.raid", none, collector.DependsOn("acme.cache")),
				}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Nil(got)
			},
		},
		{
			name: "two extensions that depend on each other make a cycle",
			exts: func() []collector.Extension {
				return []collector.Extension{
					newRaid("acme.a", none, collector.DependsOn("acme.b")),
					newRaid("acme.b", none, collector.DependsOn("acme.c")),
					newRaid("acme.c", none, collector.DependsOn("acme.b", "acme.a")),
				}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal([]string{
					gohai.RuleExtensionDependency,
					gohai.RuleExtensionDependency,
					gohai.RuleExtensionDependency,
				}, rules(got))
				s.Equal(
					"the dependencies make a cycle: acme.a -> acme.b -> acme.c -> acme.a.",
					got[0].Message,
				)
				s.Equal(
					"the dependencies make a cycle: acme.b -> acme.c -> acme.b.",
					got[1].Message,
				)
			},
		},
		{
			name: "an unexported field is not part of the fact",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New(
						"acme.raid",
						collector.CategoryMisc,
						func(context.Context, source.Sources, collector.PriorResults) (*private, error) {
							return &private{note: "not in the fact"}, nil
						},
					),
				}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Nil(got)
			},
		},
		{
			name: "a fact that is not a struct breaks the fact rule",
			exts: func() []collector.Extension {
				return []collector.Extension{collector.New(
					"acme.count",
					collector.CategoryMisc,
					func(context.Context, source.Sources, collector.PriorResults) (*int, error) {
						return nil, nil
					},
				)}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal([]string{gohai.RuleExtensionFact}, rules(got))
				s.Equal("the fact int is a int, not a struct.", got[0].Message)
			},
		},
		{
			name: "an exported field with no JSON name, or with json:\"-\", breaks the fact rule",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New(
						"acme.raid",
						collector.CategoryMisc,
						func(context.Context, source.Sources, collector.PriorResults) (*untagged, error) {
							return nil, nil
						},
					),
				}
			},
			validateFunc: func(got []gohai.ExtensionProblem) {
				s.Equal([]string{
					gohai.RuleExtensionFact,
					gohai.RuleExtensionFact,
					gohai.RuleExtensionFact,
				}, rules(got))
				s.Contains(
					got[0].Message,
					"the field Disks of gohai_test.untagged has no JSON name",
				)
				s.Contains(
					got[1].Message,
					"the field Secret of gohai_test.untagged has the tag json:\"-\"",
				)
				s.Contains(got[2].Message, "the field Ratio")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer gohai.SetRegistered(tt.registered...)()
			tt.validateFunc(gohai.CheckExtensions(tt.exts()...))
		})
	}
}

func (s *CheckPublicTestSuite) TestExtensionRules() {
	got := gohai.ExtensionRules()
	names := make([]string, 0, len(got))
	for _, r := range got {
		s.NotEmpty(r.Requires)
		s.NotEmpty(r.Fix)
		names = append(names, r.Rule)
	}
	s.Equal([]string{
		gohai.RuleExtensionName,
		gohai.RuleExtensionCategory,
		gohai.RuleExtensionCollect,
		gohai.RuleExtensionDependency,
		gohai.RuleExtensionFact,
	}, names)
}
