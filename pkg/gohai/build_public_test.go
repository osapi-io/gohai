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
		name         string
		release      string
		info         *debug.BuildInfo
		validateFunc func(string)
	}{
		{
			name:    "a release has the version that goreleaser links in",
			release: "v1.21.0",
			info:    gohaiDep("v1.20.0", nil),
			validateFunc: func(got string) {
				s.Equal("v1.21.0", got)
			},
		},
		{
			name: "go install of gohai has the version of the main module",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "v1.21.0"},
			},
			validateFunc: func(got string) {
				s.Equal("v1.21.0", got)
			},
		},
		{
			name: "a program that imports gohai has the version of its gohai module",
			info: gohaiDep("v1.21.0", nil),
			validateFunc: func(got string) {
				s.Equal("v1.21.0", got)
			},
		},
		{
			name: "a gohai that a replace points to a version has that version",
			info: gohaiDep("v1.21.0", &debug.Module{Path: "example.com/fork", Version: "v1.22.0"}),
			validateFunc: func(got string) {
				s.Equal("v1.22.0", got)
			},
		},
		{
			name: "go run in a checkout is devel",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "(devel)"},
			},
			validateFunc: func(got string) {
				s.Equal("devel", got)
			},
		},
		{
			name: "a gohai that a replace points to a directory is devel",
			info: gohaiDep("v0.0.0", &debug.Module{Path: "../gohai"}),
			validateFunc: func(got string) {
				s.Equal("devel", got)
			},
		},
		{
			name: "a program with no gohai module is devel",
			info: &debug.BuildInfo{Main: debug.Module{Path: "example.com/other"}},
			validateFunc: func(got string) {
				s.Equal("devel", got)
			},
		},
		{
			name: "no build information is devel",
			validateFunc: func(got string) {
				s.Equal("devel", got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer withBuild(tt.release, tt.info)()
			tt.validateFunc(gohai.Version())
		})
	}
}

func (s *BuildPublicTestSuite) TestExtensionModules() {
	// The fact of raid is a type of this test package, which is in the
	// gohai module.
	raid := newRaid("acme.raid", giving(nil, nil))
	// in is the item of raid in module at version.
	in := func(module, version string) []gohai.ExtensionModule {
		return []gohai.ExtensionModule{{
			Name:          "acme.raid",
			Kind:          "collector",
			Module:        module,
			ModuleVersion: version,
		}}
	}
	tests := []struct {
		name         string
		exts         []collector.Extension
		info         *debug.BuildInfo
		validateFunc func([]gohai.ExtensionModule)
	}{
		{
			name: "an extension has the module of its package, and its version",
			exts: []collector.Extension{raid},
			info: gohaiDep("v1.27.0", nil),
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("github.com/osapi-io/gohai", "v1.27.0"), got)
			},
		},
		{
			name: "a module that a replace points to a directory has the version (devel)",
			exts: []collector.Extension{raid},
			info: gohaiDep("v0.0.0", &debug.Module{Path: "../gohai"}),
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("github.com/osapi-io/gohai", "(devel)"), got)
			},
		},
		{
			name: "a module that a replace gives a version has that version",
			exts: []collector.Extension{raid},
			info: gohaiDep(
				"v1.27.0",
				&debug.Module{Path: "github.com/fork/gohai", Version: "v1.27.1"},
			),
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("github.com/osapi-io/gohai", "v1.27.1"), got)
			},
		},
		{
			name: "the main module has the package when it is the longest that has it",
			exts: []collector.Extension{raid},
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "(devel)"},
				Deps: []*debug.Module{{Path: "github.com/osapi-io", Version: "v9.9.9"}},
			},
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("github.com/osapi-io/gohai", "(devel)"), got)
			},
		},
		{
			name: "the module is the longest that has the package, also after a shorter one",
			exts: []collector.Extension{raid},
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "example.com/program"},
				Deps: []*debug.Module{
					{Path: "github.com/osapi-io", Version: "v9.9.9"},
					{Path: "github.com/osapi-io/gohai", Version: "v1.27.0"},
				},
			},
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("github.com/osapi-io/gohai", "v1.27.0"), got)
			},
		},
		{
			name: "a package that no module has has no module",
			exts: []collector.Extension{raid},
			info: &debug.BuildInfo{Main: debug.Module{Path: "example.com/other"}},
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("", ""), got)
			},
		},
		{
			name: "no build information gives no module",
			exts: []collector.Extension{raid},
			validateFunc: func(got []gohai.ExtensionModule) {
				s.Equal(in("", ""), got)
			},
		},
		{
			name: "no extension is an empty list, not nil",
			info: gohaiDep("v1.27.0", nil),
			validateFunc: func(got []gohai.ExtensionModule) {
				s.NotNil(got)
				s.Empty(got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer withBuild("", tt.info)()
			tt.validateFunc(gohai.ExtensionModules(tt.exts))
		})
	}
}
