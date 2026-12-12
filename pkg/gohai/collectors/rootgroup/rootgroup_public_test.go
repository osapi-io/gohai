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

package rootgroup_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/rootgroup"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type RootGroupPublicTestSuite struct {
	suite.Suite
}

func TestRootGroupPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RootGroupPublicTestSuite))
}

func (s *RootGroupPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		real         bool // New, on the real host
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rootgroup.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rootgroup.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rootgroup.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rootgroup.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rootgroup.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				s.NotNil(c)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := rootgroup.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = rootgroup.New()
			}
			s.Equal("root_group", c.Name())
			s.Equal("system", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *RootGroupPublicTestSuite) TestCollect() {
	is := func(want string) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			s.Equal(&rootgroup.Info{Name: want}, got)
		}
	}
	fails := func(msg string) func(any, error) {
		return func(got any, err error) {
			s.ErrorContains(err, msg)
			s.Exactly(nil, got)
		}
	}
	tests := []struct {
		name    string
		variant string
		files   map[string]string
		host    string // a real host, as sourcetest.Host reads it

		validateFunc func(any, error)
	}{
		{
			name:    "linux: root's gid 0 is root",
			variant: "linux",
			files: map[string]string{
				"/etc/passwd": "# users\nroot:x:0:0:root:/root:/bin/bash\n",
				"/etc/group":  "bad\nroot:x:0:\n",
			},
			validateFunc: is("root"),
		},
		{
			name:    "darwin: root's gid 0 is wheel",
			variant: "darwin",
			files: map[string]string{
				"/etc/passwd": "root:*:0:0:System Administrator:/var/root:/bin/sh\n",
				"/etc/group":  "wheel:*:0:root\n",
			},
			validateFunc: is("wheel"),
		},
		{
			name:         "darwin: no /etc/passwd",
			variant:      "darwin",
			files:        map[string]string{"/etc/group": "wheel:*:0:root\n"},
			validateFunc: fails("lookup user root"),
		},
		{
			name:         "linux: no /etc/passwd",
			variant:      "linux",
			files:        map[string]string{"/etc/group": "root:x:0:\n"},
			validateFunc: fails("lookup user root"),
		},
		{
			name:         "linux: no root in /etc/passwd",
			variant:      "linux",
			files:        map[string]string{"/etc/passwd": "nobody:x:65534:65534::/:/bin/false\n"},
			validateFunc: fails("lookup user root"),
		},
		{
			name:    "linux: no group with root's gid",
			variant: "linux",
			files: map[string]string{
				"/etc/passwd": "root:x:0:0:root:/root:/bin/bash\n",
				"/etc/group":  "users:x:100:\n",
			},
			validateFunc: fails("lookup gid 0"),
		},
		{
			name:         "ubuntu-24.04: the real /etc/passwd and /etc/group",
			variant:      "host",
			host:         "testdata/ubuntu-24.04",
			validateFunc: is("root"),
		},
		{
			name:         "debian-13: the real /etc/passwd and /etc/group",
			variant:      "host",
			host:         "testdata/debian-13",
			validateFunc: is("root"),
		},
		{
			name:         "fedora-42: the real /etc/passwd and /etc/group",
			variant:      "host",
			host:         "testdata/fedora-42",
			validateFunc: is("root"),
		},
		{
			name:         "opensuse-leap-16.0: the real /etc/passwd and /etc/group",
			variant:      "host",
			host:         "testdata/opensuse-leap-16.0",
			validateFunc: is("root"),
		},
		{
			name:         "macos-26.5: the real /etc/passwd and /etc/group",
			variant:      "host",
			host:         "testdata/macos-26.5",
			validateFunc: is("wheel"),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = rootgroup.NewWith(sourcetest.Host(s.T(), tt.host))
			case "darwin":
				c = rootgroup.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     sourcetest.FS(s.T(), tt.files),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			default:
				c = rootgroup.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     sourcetest.FS(s.T(), tt.files),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}

func (s *RootGroupPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux reads /etc/group",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Files, "/etc/group")
			},
		},
		{
			name:   "macOS reads /etc/group",
			detect: "darwin",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Files, "/etc/group")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := rootgroup.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
