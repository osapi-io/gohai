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

package wire_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type WirePublicTestSuite struct {
	suite.Suite
}

func TestWirePublicTestSuite(t *testing.T) {
	suite.Run(t, new(WirePublicTestSuite))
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

func (s *WirePublicTestSuite) TestWire() {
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

	// wired is each variant that Wire gave to wire.Wired, in a row that
	// sets it.
	var wired []any
	hooked := &variant{}
	tests := []struct {
		name         string
		c            any
		src          source.Sources
		hook         bool // set wire.Wired for the row
		validateFunc func(any)
	}{
		{
			name: "when wire.Wired is set, gives it the variant",
			c:    hooked,
			src:  source.Sources{Family: family.Debian},
			hook: true,
			validateFunc: func(any) {
				s.Equal([]any{hooked}, wired)
			},
		},
		{
			name: "when c is not a pointer to a struct, does not give it to wire.Wired",
			c:    bare{Name: "not a pointer"},
			src:  source.Sources{Family: family.Debian},
			hook: true,
			validateFunc: func(any) {
				s.Empty(wired)
			},
		},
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
			name: "when a source field has another type, gives it its zero value",
			c:    &wrongType{FS: "the real host"},
			src:  source.Sources{Family: family.Debian},
			validateFunc: func(got any) {
				s.Empty(got.(*wrongType).FS)
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			wired = nil
			if tc.hook {
				wire.Wired = func(c any) { wired = append(wired, c) }
				defer func() { wire.Wired = nil }()
			}
			tc.validateFunc(wire.Wire(tc.c, tc.src))
		})
	}
}
