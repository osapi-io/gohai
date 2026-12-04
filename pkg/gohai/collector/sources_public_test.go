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

package collector_test

import (
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/platform"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type SourcesPublicTestSuite struct {
	suite.Suite
}

func (s *SourcesPublicTestSuite) TestFamily() {
	orig := platform.Detect
	defer func() { platform.Detect = orig }()
	platform.Detect = func() string { return family.Debian }
	fedora := memfs.New()
	s.Require().NoError(fedora.MkdirAll("/etc", 0o755))
	s.Require().NoError(fedora.WriteFile("/etc/os-release", []byte("ID=fedora\n"), 0o644))

	tests := []struct {
		name         string
		src          source.Sources
		validateFunc func(got string)
	}{
		{
			name: "when src names darwin",
			src:  source.Sources{Family: family.Darwin},
			validateFunc: func(got string) {
				s.Equal(family.Darwin, got)
			},
		},
		{
			name: "when src names a Linux family",
			src:  source.Sources{Family: family.RHEL},
			validateFunc: func(got string) {
				s.Equal(family.RHEL, got)
			},
		},
		{
			name: "when src names none, the host's",
			src:  source.Sources{},
			validateFunc: func(got string) {
				s.Equal(family.Debian, got)
			},
		},
		{
			name: "when src names none and gives a filesystem, its os-release's",
			src:  source.Sources{FS: fedora},
			validateFunc: func(got string) {
				s.Equal(family.Fedora, got)
			},
		},
		{
			name: "when the filesystem has no os-release, none and not the host's",
			src:  source.Sources{FS: memfs.New()},
			validateFunc: func(got string) {
				s.Empty(got)
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(collector.Family(tc.src))
		})
	}
}

func (s *SourcesPublicTestSuite) TestIsDarwin() {
	orig := platform.Detect
	defer func() { platform.Detect = orig }()
	tests := []struct {
		name         string
		src          source.Sources
		host         string
		validateFunc func(got bool)
	}{
		{
			name: "when src names darwin",
			src:  source.Sources{Family: family.Darwin},
			host: family.Debian,
			validateFunc: func(got bool) {
				s.True(got)
			},
		},
		{
			name: "when src names a Linux family on a macOS host",
			src:  source.Sources{Family: family.RHEL},
			host: family.Darwin,
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
		{
			name: "when src names none, the host's is darwin",
			src:  source.Sources{},
			host: family.Darwin,
			validateFunc: func(got bool) {
				s.True(got)
			},
		},
		{
			name: "when src names none, the host's is Linux",
			src:  source.Sources{},
			host: family.Debian,
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
		{
			name: "when the filesystem has no os-release, not the host's darwin",
			src:  source.Sources{FS: memfs.New()},
			host: family.Darwin,
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			platform.Detect = func() string { return tc.host }
			tc.validateFunc(collector.IsDarwin(tc.src))
		})
	}
}

func TestSourcesPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SourcesPublicTestSuite))
}
