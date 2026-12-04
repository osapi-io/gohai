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
	"net/http"
	"testing"
	"time"

	"github.com/avfs/avfs"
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

// variant is a collector variant with each source field.
type variant struct {
	FS     avfs.VFS
	Exec   source.Runner
	Now    func() time.Time
	HTTP   http.RoundTripper
	Family string
	Name   string
}

// bare is a variant with no source field.
type bare struct{ Name string }

// wrongType is a variant whose FS field is not an avfs.VFS.
type wrongType struct{ FS string }

// wrongHTTP is a variant whose HTTP field is not an http.RoundTripper.
type wrongHTTP struct{ HTTP string }

// wrongFamily is a variant whose Family field is not a string.
type wrongFamily struct{ Family int }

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

func (s *SourcesPublicTestSuite) TestWire() {
	fs := memfs.New()
	now := func() time.Time { return time.Unix(42, 0) }
	exec := source.Commands()
	rt := http.DefaultTransport
	mac := memfs.New()
	s.Require().NoError(mac.MkdirAll("/System/Library/CoreServices", 0o755))
	s.Require().NoError(mac.WriteFile(
		"/System/Library/CoreServices/SystemVersion.plist",
		[]byte("<plist/>"),
		0o644,
	))

	tests := []struct {
		name         string
		c            any
		src          source.Sources
		validateFunc func(any)
	}{
		{
			name: "when the variant has source fields, sets them and keeps the rest",
			c:    &variant{Name: "kept"},
			src:  source.Sources{FS: fs, Exec: exec, Now: now, HTTP: rt, Family: family.Debian},
			validateFunc: func(got any) {
				v := got.(*variant)
				s.Same(fs, v.FS)
				s.Equal(exec, v.Exec)
				s.Equal(rt, v.HTTP)
				s.Equal(time.Unix(42, 0), v.Now())
				s.Equal(family.Debian, v.Family)
				s.Equal("kept", v.Name)
			},
		},
		{
			name: "when a source is zero, sets the real host's, and HTTP stays nil",
			c:    &variant{},
			src:  source.Sources{Family: family.Debian},
			validateFunc: func(got any) {
				v := got.(*variant)
				s.NotNil(v.FS)
				s.NotNil(v.Exec)
				s.NotNil(v.Now)
				s.Nil(v.HTTP)
			},
		},
		{
			name: "when src names no family, sets the family that Family gives",
			c:    &variant{},
			src:  source.Sources{FS: mac},
			validateFunc: func(got any) {
				s.Equal(family.Darwin, got.(*variant).Family)
			},
		},
		{
			name: "when the variant has no source field, leaves it unchanged",
			c:    &bare{Name: "b"},
			src:  source.Sources{FS: fs},
			validateFunc: func(got any) {
				s.Equal("b", got.(*bare).Name)
			},
		},
		{
			name: "when c is not a pointer to a struct, returns it as it is",
			c:    bare{Name: "v"},
			validateFunc: func(got any) {
				s.Equal(bare{Name: "v"}, got)
			},
		},
		{
			name: "when a source field has another type, does not set it",
			c:    &wrongType{FS: "kept"},
			src:  source.Sources{Family: family.Debian},
			validateFunc: func(got any) {
				s.Equal("kept", got.(*wrongType).FS)
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(collector.Wire(tc.c, tc.src))
		})
	}
}

func (s *SourcesPublicTestSuite) TestHasHTTP() {
	tests := []struct {
		name         string
		c            any
		validateFunc func(got bool)
	}{
		{
			name: "when the variant has an HTTP transport",
			c:    &variant{},
			validateFunc: func(got bool) {
				s.True(got)
			},
		},
		{
			name: "when the variant has no HTTP field",
			c:    &bare{},
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
		{
			name: "when its HTTP field has another type",
			c:    &wrongHTTP{},
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
		{
			name: "when c is not a pointer to a struct",
			c:    variant{},
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(collector.HasHTTP(tc.c))
		})
	}
}

func (s *SourcesPublicTestSuite) TestCheckSources() {
	tests := []struct {
		name         string
		c            any
		validateFunc func(error)
	}{
		{
			name: "when the source fields have their types",
			c:    &variant{},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "when the variant has no source field",
			c:    &bare{},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "when c is not a pointer to a struct",
			c:    bare{},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "when the Family field is not a string",
			c:    &wrongFamily{},
			validateFunc: func(err error) {
				s.EqualError(err, "collector_test.wrongFamily.Family is int, not string")
			},
		},
		{
			name: "when a source field has another type",
			c:    &wrongType{},
			validateFunc: func(err error) {
				s.EqualError(err, "collector_test.wrongType.FS is string, not avfs.VFS")
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(collector.CheckSources(tc.c))
		})
	}
}

func TestSourcesPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SourcesPublicTestSuite))
}
