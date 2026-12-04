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

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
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

// readFail is a file system whose ReadFile fails.
type readFail struct {
	avfs.VFS
}

func (readFail) ReadFile(
	string,
) ([]byte, error) {
	return nil, errors.New("bad sector")
}

// raidInfo is the fact of the test extensions.
type raidInfo struct {
	Disks int `json:"disks"`
}

// runInfo has a field that JSON cannot hold, so it has no schema.
type runInfo struct {
	Run func() `json:"run"`
}

// arrayInfo has the field types that have no type name.
type arrayInfo struct {
	Lines  []string          `json:"lines"`
	Labels map[string]string `json:"labels"`
	Raid   *raidInfo         `json:"raid"`
}

// raid is an extension called name, depending on deps.
func raid(
	name string,
	deps ...string,
) collector.Extension {
	return collector.New(
		name,
		collector.CategoryHardware,
		func(context.Context, source.Sources, collector.PriorResults) (*raidInfo, error) {
			return nil, nil
		},
		collector.DependsOn(deps...),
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
				func(context.Context, source.Sources, collector.PriorResults) (*arrayInfo, error) {
					return nil, nil
				},
			)},
		},
		{
			name: "a fact with no JSON Schema is an error, not a panic",
			exts: []collector.Extension{collector.New(
				"acme.run",
				collector.CategoryHardware,
				func(context.Context, source.Sources, collector.PriorResults) (*runInfo, error) {
					return nil, nil
				},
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
			r := &recorder{TB: s.T()}
			extensiontest.Check(r, tt.exts...)
			s.Equal(tt.want, r.errors)
		})
	}
}

func (s *ExtensiontestPublicTestSuite) TestCheckReadsTheCode() {
	tests := []struct {
		name  string
		files map[string]string
		wrap  func(avfs.VFS) avfs.VFS
		want  []string
	}{
		{
			name:  "a panic in the code of the package fails the test, with its place and fix",
			files: map[string]string{"raid.go": "package raid\n\nfunc f() {\n\tpanic(1)\n}\n"},
			want: []string{
				"raid.go:4:2 [panic]: it calls panic. Fix: Return an error from collect. " +
					"Handle the error of a Compile or a Parse, or compile a pattern in a test.",
			},
		},
		{
			name:  "code that cannot be read is an error of the test",
			files: map[string]string{"raid.go": "package raid\n"},
			wrap:  func(fs avfs.VFS) avfs.VFS { return readFail{VFS: fs} },
			want:  []string{"read the code of .: bad sector"},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var fs avfs.VFS = memfs.New()
			s.Require().NoError(fs.MkdirAll("/m", 0o755))
			s.Require().NoError(fs.Chdir("/m"))
			for p, body := range tt.files {
				s.Require().NoError(fs.WriteFile("/m/"+p, []byte(body), 0o644))
			}
			if tt.wrap != nil {
				fs = tt.wrap(fs)
			}
			defer extensiontest.SetSourceFS(fs)()
			r := &recorder{TB: s.T()}
			extensiontest.Check(r)
			s.Equal(tt.want, r.errors)
		})
	}
}
