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
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/buildinfo"
)

type BuildPublicTestSuite struct {
	suite.Suite
}

func TestBuildPublicTestSuite(t *testing.T) {
	suite.Run(t, new(BuildPublicTestSuite))
}

// withBuild makes the program have the release version release and the
// build information info, and returns the restore.
func withBuild(
	release string,
	info *debug.BuildInfo,
) func() {
	oldVersion, oldRead := buildinfo.Version, buildinfo.Read
	buildinfo.Version = release
	buildinfo.Read = func() (*debug.BuildInfo, bool) { return info, info != nil }

	return func() { buildinfo.Version, buildinfo.Read = oldVersion, oldRead }
}

// gohaiDep is the build information of a program that has the gohai module
// at version, with replace.
func gohaiDep(
	version string,
	replace *debug.Module,
) *debug.BuildInfo {
	return &debug.BuildInfo{
		Main: debug.Module{Path: "example.com/program"},
		Deps: []*debug.Module{
			{Path: "github.com/osapi-io/gohai", Version: version, Replace: replace},
		},
	}
}

func (s *BuildPublicTestSuite) TestVersion() {
	tests := []struct {
		name    string
		release string
		info    *debug.BuildInfo
		want    string
	}{
		{
			name:    "a release has the version that goreleaser links in",
			release: "v1.21.0",
			info:    gohaiDep("v1.20.0", nil),
			want:    "v1.21.0",
		},
		{
			name: "go install of gohai has the version of the main module",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "v1.21.0"},
			},
			want: "v1.21.0",
		},
		{
			name: "a program that imports gohai has the version of its gohai module",
			info: gohaiDep("v1.21.0", nil),
			want: "v1.21.0",
		},
		{
			name: "a gohai that a replace points to a version has that version",
			info: gohaiDep("v1.21.0", &debug.Module{Path: "example.com/fork", Version: "v1.22.0"}),
			want: "v1.22.0",
		},
		{
			name: "go run in a checkout is devel",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "(devel)"},
			},
			want: "devel",
		},
		{
			name: "a gohai that a replace points to a directory is devel",
			info: gohaiDep("v0.0.0", &debug.Module{Path: "../gohai"}),
			want: "devel",
		},
		{
			name: "a program with no gohai module is devel",
			info: &debug.BuildInfo{Main: debug.Module{Path: "example.com/other"}},
			want: "devel",
		},
		{
			name: "no build information is devel",
			want: "devel",
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer withBuild(tt.release, tt.info)()
			s.Equal(tt.want, gohai.Version())
		})
	}
}

func (s *BuildPublicTestSuite) TestExtensionModules() {
	// The fact of raid is a type of this test package, which is in the
	// gohai module.
	raid := newRaid("acme.raid", giving(nil, nil))
	tests := []struct {
		name string
		exts []collector.Extension
		info *debug.BuildInfo
		want []gohai.ExtensionModule
	}{
		{
			name: "an extension has the module of its package, and its version",
			exts: []collector.Extension{raid},
			info: gohaiDep("v1.27.0", nil),
			want: []gohai.ExtensionModule{{
				Name:          "acme.raid",
				Kind:          "collector",
				Module:        "github.com/osapi-io/gohai",
				ModuleVersion: "v1.27.0",
			}},
		},
		{
			name: "a module that a replace points to a directory has the version (devel)",
			exts: []collector.Extension{raid},
			info: gohaiDep("v0.0.0", &debug.Module{Path: "../gohai"}),
			want: []gohai.ExtensionModule{{
				Name:          "acme.raid",
				Kind:          "collector",
				Module:        "github.com/osapi-io/gohai",
				ModuleVersion: "(devel)",
			}},
		},
		{
			name: "the module with the longest path that has the package is its module",
			exts: []collector.Extension{raid},
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "(devel)"},
				Deps: []*debug.Module{{Path: "github.com/osapi-io", Version: "v9.9.9"}},
			},
			want: []gohai.ExtensionModule{{
				Name:          "acme.raid",
				Kind:          "collector",
				Module:        "github.com/osapi-io/gohai",
				ModuleVersion: "(devel)",
			}},
		},
		{
			name: "a package that no module has has no module",
			exts: []collector.Extension{raid},
			info: &debug.BuildInfo{Main: debug.Module{Path: "example.com/other"}},
			want: []gohai.ExtensionModule{{Name: "acme.raid", Kind: "collector"}},
		},
		{
			name: "no build information gives no module",
			exts: []collector.Extension{raid},
			want: []gohai.ExtensionModule{{Name: "acme.raid", Kind: "collector"}},
		},
		{
			name: "no extension is an empty list, not nil",
			info: gohaiDep("v1.27.0", nil),
			want: []gohai.ExtensionModule{},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer withBuild("", tt.info)()
			s.Equal(tt.want, gohai.ExtensionModules(tt.exts))
		})
	}
}

// TestCollect checks the _gohai of the facts that Collect gives.
func (s *BuildPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		register     []collector.Extension
		opts         []gohai.Option
		validateFunc func(g *gohai.Gohai, f *gohai.Facts)
	}{
		{
			name: "the facts of a Gohai with no extension have the version and an empty list",
			validateFunc: func(_ *gohai.Gohai, f *gohai.Facts) {
				s.Equal(&gohai.Build{
					Version:    "v1.21.0",
					Extensions: []gohai.ExtensionModule{},
				}, f.Gohai)
				b, err := f.JSON()
				s.Require().NoError(err)
				s.Contains(string(b), `"_gohai":{"version":"v1.21.0","extensions":[]}`)
			},
		},
		{
			name: "the facts list each extension, the registered ones first",
			register: []collector.Extension{
				newRaid("acme.raid", giving(&raidInfo{Disks: 1}, nil)),
			},
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.cache", giving(nil, nil))),
			},
			validateFunc: func(_ *gohai.Gohai, f *gohai.Facts) {
				module := func(name string) gohai.ExtensionModule {
					return gohai.ExtensionModule{
						Name:          name,
						Kind:          "collector",
						Module:        "github.com/osapi-io/gohai",
						ModuleVersion: "v1.21.0",
					}
				}
				s.Equal(&gohai.Build{
					Version:    "v1.21.0",
					Extensions: []gohai.ExtensionModule{module("acme.raid"), module("acme.cache")},
				}, f.Gohai)
			},
		},
		{
			name:     "each Facts has its own list",
			register: []collector.Extension{newRaid("acme.raid", giving(nil, nil))},
			validateFunc: func(g *gohai.Gohai, f *gohai.Facts) {
				f.Gohai.Extensions[0].Name = "changed"
				again, err := g.Collect(context.Background())
				s.Require().NoError(err)
				s.Equal("acme.raid", again.Gohai.Extensions[0].Name)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer withBuild("", gohaiDep("v1.21.0", nil))()
			defer gohai.SetRegistered(tt.register...)()
			g, err := gohai.New(tt.opts...)
			s.Require().NoError(err)
			f, err := g.Collect(context.Background())
			s.Require().NoError(err)
			tt.validateFunc(g, f)
		})
	}
}

// TestJSON checks that the _gohai of facts reads back from their JSON.
func (s *BuildPublicTestSuite) TestJSON() {
	tests := []struct {
		name  string
		build *gohai.Build
	}{
		{
			name: "a _gohai with an extension reads back",
			build: &gohai.Build{
				Version: "v1.21.0",
				Extensions: []gohai.ExtensionModule{{
					Name:          "acme.raid",
					Kind:          "collector",
					Module:        "github.com/acme/gohai-raid",
					ModuleVersion: "v1.2.0",
				}},
			},
		},
		{
			name:  "a _gohai with no extension reads back with an empty list",
			build: &gohai.Build{Version: "devel", Extensions: []gohai.ExtensionModule{}},
		},
		{
			name: "facts with no _gohai read back with none",
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			b, err := json.Marshal(&gohai.Facts{Gohai: tt.build})
			s.Require().NoError(err)
			var got gohai.Facts
			s.Require().NoError(json.Unmarshal(b, &got))
			s.Equal(tt.build, got.Gohai)
		})
	}
}
