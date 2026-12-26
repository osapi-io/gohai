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
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type ExtensiontestPublicTestSuite struct {
	suite.Suite
}

func TestExtensiontestPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensiontestPublicTestSuite))
}

// recorder is a testing.TB that keeps the errors of Check, so that a test
// reads them, not fails.
type recorder struct {
	testing.TB
	errors []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(
	format string,
	args ...any,
) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

// raidInfo is the fact of the test extensions.
type raidInfo struct {
	Disks int `json:"disks" doc:"The number of disks."`
}

// runInfo has a field that JSON cannot hold, so it has no schema.
type runInfo struct {
	Run func() `json:"run" doc:"The function that runs."`
}

// arrayInfo has the field types that have no type name.
type arrayInfo struct {
	Lines  []string          `json:"lines"  doc:"The lines of the array."`
	Labels map[string]string `json:"labels" doc:"The labels of the array."`
	Raid   *raidInfo         `json:"raid"   doc:"The RAID of the array."`
}

// raid is an extension called name, depending on deps.
func raid(
	name string,
	deps ...string,
) collector.Extension {
	keys := make([]collector.Extension, 0, len(deps))
	for _, d := range deps {
		keys = append(keys, named(d))
	}

	return collector.New(
		name,
		collector.CategoryHardware,
		func(context.Context, source.Sources, collector.FactReader) (*raidInfo, error) {
			return nil, nil
		},
		collector.DependsOn(keys...),
		collector.Unprivileged(),
	)
}

func (s *ExtensiontestPublicTestSuite) TestCheck() {
	tests := []struct {
		name string
		exts []collector.Extension
		want []string
	}{
		{
			name: "an extension that keeps each rule passes",
			exts: []collector.Extension{raid("acme.raid", "dmi")},
		},
		{
			name: "a fact with slice, map and pointer fields builds its schema and passes",
			exts: []collector.Extension{collector.New(
				"acme.array",
				collector.CategoryHardware,
				func(context.Context, source.Sources, collector.FactReader) (*arrayInfo, error) {
					return nil, nil
				},
				collector.Unprivileged(),
			)},
		},
		{
			name: "a fact with no JSON Schema is an error, not a panic",
			exts: []collector.Extension{collector.New(
				"acme.run",
				collector.CategoryHardware,
				func(context.Context, source.Sources, collector.FactReader) (*runInfo, error) {
					return nil, nil
				},
				collector.Unprivileged(),
			)},
			want: []string{
				"acme.run [fact]: the fact extensiontest_test.runInfo has no JSON Schema: " +
					"unsupported type func(). Fix: Give each exported field of the fact a tag " +
					"such as json:\"disks\", and keep a value that JSON cannot hold out of the fact.",
			},
		},
		{
			name: "a nil extension and a typed nil extension are errors, not panics",
			exts: []collector.Extension{nil, (*collector.Of[raidInfo])(nil)},
			want: []string{
				" [collect]: an extension is nil, not the result of collector.New. " +
					"Fix: Give collector.New the function that reads the fact.",
				" [collect]: an extension is nil, not the result of collector.New. " +
					"Fix: Give collector.New the function that reads the fact.",
			},
		},
		{
			name: "two extensions that depend on each other pass, when both are given",
			exts: []collector.Extension{raid("acme.raid", "acme.cache"), raid("acme.cache")},
		},
		{
			name: "each rule that an extension breaks is an error, with its fix",
			exts: []collector.Extension{raid("Raid", "nope")},
			want: []string{
				`Raid [name]: the name "Raid" is not <vendor>.<name> in lower case. ` +
					"Fix: Give collector.New a name of your organization, a dot and the fact, such as acme.raid.",
				`Raid [dependency]: the dependency "nope" is not a collector or an extension. ` +
					"Fix: Name a collector that gohai collector list or gohai extension list shows in " +
					"collector.DependsOn, or remove the dependency.",
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// The code of gohai is not the code of an extension, so the
			// rows read no code: TestCheckReadsTheCode checks that part.
			defer extensiontest.SetSource(
				func(string) ([]extensiontest.Problem, error) { return nil, nil },
			)()
			r := &recorder{TB: s.T()}
			extensiontest.Check(r, tt.exts...)
			s.Equal(tt.want, r.errors)
		})
	}
}

func (s *ExtensiontestPublicTestSuite) TestCheckReadsTheCode() {
	tests := []struct {
		name   string
		source func(string) ([]extensiontest.Problem, error)
		want   []string
	}{
		{
			name: "a problem of the code fails the test, with its place and fix",
			source: func(dir string) ([]extensiontest.Problem, error) {
				s.Equal(".", dir)

				return []extensiontest.Problem{{
					Rule:     extensiontest.RulePanic,
					Position: "raid.go:4:2",
					Message:  "it calls panic.",
					Fix:      "Return an error.",
				}}, nil
			},
			want: []string{"raid.go:4:2 [panic]: it calls panic. Fix: Return an error."},
		},
		{
			name: "code that cannot be read is an error of the test",
			source: func(string) ([]extensiontest.Problem, error) {
				return nil, errors.New("read the code of .: bad sector")
			},
			want: []string{"read the code of .: bad sector"},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer extensiontest.SetSource(tt.source)()
			r := &recorder{TB: s.T()}
			extensiontest.Check(r)
			s.Equal(tt.want, r.errors)
		})
	}
}
