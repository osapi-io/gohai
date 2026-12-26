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

package extensiontest_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// extInfo is the fact of the test extensions of the rules.
type extInfo struct {
	Disks int     `json:"disks"           doc:"The number of disks."`
	Ratio float64 `json:"ratio,omitempty" doc:"The ratio of the disks that work."`
}

// newRaid is an extension called name whose fact is what read gives.
func newRaid(
	name string,
	read collector.CollectFunc[extInfo],
	opts ...collector.Option,
) *collector.Of[extInfo] {
	return collector.New(
		name,
		collector.CategoryMisc,
		read,
		append([]collector.Option{collector.Unprivileged()}, opts...)...,
	)
}

// named is a key that names the collector called name, for a dependency.
func named(
	name string,
) collector.Extension {
	return newRaid(name, nil)
}

// giving is a collect function that gives out and err.
func giving(
	out *extInfo,
	err error,
) collector.CollectFunc[extInfo] {
	return func(context.Context, source.Sources, collector.FactReader) (*extInfo, error) {
		return out, err
	}
}

type RulesPublicTestSuite struct {
	suite.Suite
}

func TestRulesPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RulesPublicTestSuite))
}

// untagged is a fact with fields that From cannot give back, and no doc
// tags.
type untagged struct {
	Disks  int
	Secret string  `json:"-"`
	Ratio  float64 `json:",omitempty"`
}

// Emb is a struct that a fact embeds, whose fields encoding/json puts in
// the fact itself.
type Emb struct {
	Slot int `json:"slot"`
	Bay  int
}

// disk is a struct that a fact holds in a slice.
type disk struct {
	Size   int    `json:"size"`
	Serial string `json:"-"`
}

// nested is a fact with an embedded struct, a nested struct, a time and a
// type that holds itself. The fields of the embedded struct have no doc tag.
type nested struct {
	Emb
	Disks   []disk           `json:"disks"   doc:"The disks of the array."`
	ByName  map[string]*disk `json:"by_name" doc:"The disks by their name."`
	Checked time.Time        `json:"checked" doc:"When the array was checked."`
	Next    *nested          `json:"next"    doc:"The next array."`
}

// private is a fact with a field that JSON does not hold, as a fact may.
type private struct {
	Disks int `json:"disks" doc:"The number of disks."`
	note  string
}

// undocumented is a fact with a field that has no doc tag, and a field whose
// doc tag is only white space.
type undocumented struct {
	Disks int    `json:"disks"`
	Level string `json:"level" doc:" "`
	Slot  int    `json:"slot"  doc:"The slot of the array."`
}

// refusedFiles are files that a policy cannot allow: not absolute, the
// root, a whole home, not clean, a pattern, a placeholder, white space,
// and the characters that the AppArmor profile of osapi refuses.
var refusedFiles = []string{
	"sys/block", "/", "~/", "/sys/block/", "/sys/../etc",
	"/dev/md*", "/sys/block/<device>", "/Library/Application Support",
	"/etc/acme,raid", "/etc/a^b", `/etc/a"b`, "/etc/a!b", `/etc/a\b`, "/etc/a\tb",
}

// refusedCommands are commands that do not start with the name of a
// program: empty, a space before it, a pattern, a path and a placeholder.
var refusedCommands = []string{
	"", " mdadm --detail", "* --any", "/usr/sbin/mdadm --detail <device>", "<tool> --scan",
}

// rules is the rule of each problem.
func rules(
	problems []extensiontest.Problem,
) []string {
	out := make([]string, 0, len(problems))
	for _, p := range problems {
		out = append(out, p.Rule)
	}

	return out
}

func (s *RulesPublicTestSuite) TestProblems() {
	none := giving(nil, nil)
	tests := []struct {
		name         string
		registered   []collector.Extension
		exts         func() []collector.Extension
		validateFunc func([]extensiontest.Problem)
	}{
		{
			name: "an extension that keeps each rule has no problem",
			exts: func() []collector.Extension {
				return []collector.Extension{
					newRaid("acme.raid", none, collector.DependsOn(dmi.Key)),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Nil(got)
			},
		},
		{
			name: "a name that is not <vendor>.<name> breaks the name rule, with its fix",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid("Raid", none)}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Require().Len(got, 1)
				s.Equal(extensiontest.Problem{
					Extension: "Raid",
					Rule:      extensiontest.RuleName,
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
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{extensiontest.RuleName}, rules(got))
				s.Equal("2 extensions have the name acme.raid.", got[0].Message)
			},
		},
		{
			name: "a category that is not a constant breaks the category rule",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New("acme.raid", "disks", none, collector.Unprivileged()),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{extensiontest.RuleCategory}, rules(got))
			},
		},
		{
			name: "no collect function breaks the collect rule",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid("acme.raid", nil)}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{extensiontest.RuleCollect}, rules(got))
			},
		},
		{
			name: "a nil extension breaks the collect rule",
			exts: func() []collector.Extension {
				var nilRaid *collector.Of[extInfo]

				return []collector.Extension{nil, nilRaid}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal(
					[]string{extensiontest.RuleCollect, extensiontest.RuleCollect},
					rules(got),
				)
				s.Contains(got[0].Message, "an extension is nil")
			},
		},
		{
			name: "a dependency on itself, and on nothing, break the dependency rule",
			exts: func() []collector.Extension {
				return []collector.Extension{
					newRaid(
						"acme.raid",
						none,
						collector.DependsOn(named("acme.raid"), named("nope")),
					),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal(
					[]string{extensiontest.RuleDependency, extensiontest.RuleDependency},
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
					newRaid("acme.raid", none, collector.DependsOn(named("acme.cache"))),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Nil(got)
			},
		},
		{
			name: "two extensions that depend on each other make a cycle",
			exts: func() []collector.Extension {
				return []collector.Extension{
					newRaid("acme.a", none, collector.DependsOn(named("acme.b"))),
					newRaid("acme.b", none, collector.DependsOn(named("acme.c"))),
					newRaid("acme.c", none, collector.DependsOn(named("acme.b"), named("acme.a"))),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{
					extensiontest.RuleDependency,
					extensiontest.RuleDependency,
					extensiontest.RuleDependency,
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
			name: "an extension that does not say what it needs privilege for breaks the privilege rule",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New("acme.raid", collector.CategoryMisc, giving(nil, nil)),
					newRaid(
						"acme.disk",
						giving(nil, nil),
						collector.Privileged("raw disks", "no fact", collector.Status("maybe")),
					),
					newRaid(
						"acme.smart",
						giving(nil, nil),
						collector.Privileged(
							"the SMART data of each disk",
							"no fact",
							collector.StatusAbsent,
						),
					),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal(
					[]string{extensiontest.RulePrivilege, extensiontest.RulePrivilege},
					rules(got),
				)
				s.Equal("it does not say what it needs privilege for.", got[0].Message)
				s.Equal(
					"the status of a run that is not root is not ok, partial, failed or absent.",
					got[1].Message,
				)
			},
		},
		{
			name: "reads of a host with content that a policy can allow keep the reads rule",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid(
					"acme.raid",
					none,
					collector.ContentReads(func(string) collector.Reads {
						return collector.Reads{
							Files:    []string{"/sys/block", "~/.config/raid", "/run/raid.sock"},
							Commands: []string{"mdadm --detail <device>"},
						}
					}),
				)}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Nil(got)
			},
		},
		{
			name: "a file that a policy cannot allow, and a command that does not start with a program name, break the reads rule",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid(
					"acme.raid",
					none,
					collector.ContentReads(func(platform string) collector.Reads {
						if platform != family.Darwin {
							return collector.Reads{}
						}

						return collector.Reads{Files: refusedFiles, Commands: refusedCommands}
					}),
				)}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Require().Len(got, len(refusedFiles)+len(refusedCommands))
				for i, f := range refusedFiles {
					s.Equal(extensiontest.RuleReads, got[i].Rule)
					s.Contains(got[i].Message, fmt.Sprintf("the file %q of darwin ", f))
				}
				for i, c := range refusedCommands {
					p := got[len(refusedFiles)+i]
					s.Equal(extensiontest.RuleReads, p.Rule)
					s.Contains(p.Message, fmt.Sprintf("the command %q of darwin ", c))
				}
				s.Equal(
					`the file "sys/block" of darwin is not a clean absolute path below /, `+
						"or a path that starts with ~/, with no white space and none of the characters "+
						`"*?[]{}<>^,!\.`,
					got[0].Message,
				)
				s.Equal(
					`the command "* --any" of darwin does not start with the name of its program, `+
						`with no / and none of the characters "*?[]{}<>^,!\.`,
					got[len(got)-3].Message,
				)
			},
		},
		{
			name: "a ContentReads that panics breaks the reads rule on each platform",
			exts: func() []collector.Extension {
				return []collector.Extension{newRaid(
					"acme.raid",
					none,
					collector.ContentReads(func(string) collector.Reads {
						var r *collector.Reads

						return *r
					}),
				)}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal(
					[]string{
						extensiontest.RuleReads,
						extensiontest.RuleReads,
						extensiontest.RuleReads,
					},
					rules(got),
				)
				s.Contains(
					got[0].Message,
					"collector.ContentReads panicked on debian: runtime error",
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
						func(context.Context, source.Sources, collector.FactReader) (*private, error) {
							return &private{note: "not in the fact"}, nil
						},
						collector.Unprivileged(),
					),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Nil(got)
			},
		},
		{
			name: "a fact that is not a struct breaks the fact rule",
			exts: func() []collector.Extension {
				return []collector.Extension{collector.New(
					"acme.count",
					collector.CategoryMisc,
					func(context.Context, source.Sources, collector.FactReader) (*int, error) {
						return nil, nil
					},
					collector.Unprivileged(),
				)}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{extensiontest.RuleFact}, rules(got))
				s.Equal("the fact int is a int, not a struct.", got[0].Message)
			},
		},
		{
			name: "an exported field with no json tag, or with json:\"-\", breaks the fact rule, " +
				"and the doc rule skips only the json:\"-\" field",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New(
						"acme.raid",
						collector.CategoryMisc,
						func(context.Context, source.Sources, collector.FactReader) (*untagged, error) {
							return nil, nil
						},
						collector.Unprivileged(),
					),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{
					extensiontest.RuleFact,
					extensiontest.RuleFact,
					extensiontest.RuleDoc,
					extensiontest.RuleDoc,
				}, rules(got))
				s.Equal(
					"the field Ratio of extensiontest_test.untagged has no doc tag.",
					got[3].Message,
				)
				s.Equal(
					"the field Disks of extensiontest_test.untagged has no json tag, "+
						"so its JSON name is the Go name Disks.",
					got[0].Message,
				)
				s.Equal(
					"the field Secret of extensiontest_test.untagged has the tag json:\"-\", "+
						"so From gives it empty.",
					got[1].Message,
				)
			},
		},
		{
			name: "the rules read an embedded struct as the fact, and the fact rule the structs that fields hold",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New(
						"acme.raid",
						collector.CategoryMisc,
						func(context.Context, source.Sources, collector.FactReader) (*nested, error) {
							return nil, nil
						},
						collector.Unprivileged(),
					),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{
					extensiontest.RuleFact,
					extensiontest.RuleFact,
					extensiontest.RuleDoc,
					extensiontest.RuleDoc,
				}, rules(got))
				s.Equal("the field Slot of extensiontest_test.Emb has no doc tag.", got[2].Message)
				s.Equal("the field Bay of extensiontest_test.Emb has no doc tag.", got[3].Message)
				s.Equal(
					"the field Bay of extensiontest_test.Emb has no json tag, "+
						"so its JSON name is the Go name Bay.",
					got[0].Message,
				)
				s.Equal(
					"the field Serial of extensiontest_test.disk has the tag json:\"-\", "+
						"so From gives it empty.",
					got[1].Message,
				)
			},
		},
		{
			name: "a field of the fact with no doc tag, or with only white space, breaks the doc rule",
			exts: func() []collector.Extension {
				return []collector.Extension{
					collector.New(
						"acme.raid",
						collector.CategoryMisc,
						func(context.Context, source.Sources, collector.FactReader) (*undocumented, error) {
							return nil, nil
						},
						collector.Unprivileged(),
					),
				}
			},
			validateFunc: func(got []extensiontest.Problem) {
				s.Equal([]string{extensiontest.RuleDoc, extensiontest.RuleDoc}, rules(got))
				s.Equal(
					"the field Disks of extensiontest_test.undocumented has no doc tag.",
					got[0].Message,
				)
				s.Equal(
					"the field Level of extensiontest_test.undocumented has no doc tag.",
					got[1].Message,
				)
				s.Contains(got[0].Fix, `doc:"The number of disks in the array."`)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer extensiontest.SetRegistered(tt.registered...)()
			tt.validateFunc(extensiontest.Problems(tt.exts()...))
		})
	}
}

func (s *RulesPublicTestSuite) TestRules() {
	got := extensiontest.Rules()
	names := make([]string, 0, len(got))
	for _, r := range got {
		s.NotEmpty(r.Requires)
		s.NotEmpty(r.Fix)
		names = append(names, r.Rule)
	}
	s.Equal([]string{
		extensiontest.RuleName,
		extensiontest.RuleCategory,
		extensiontest.RuleCollect,
		extensiontest.RuleDependency,
		extensiontest.RulePrivilege,
		extensiontest.RuleReads,
		extensiontest.RulePanic,
		extensiontest.RuleHost,
		extensiontest.RuleFact,
		extensiontest.RuleDoc,
	}, names)
}
