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

package shells_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/shells"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type ShellsPublicTestSuite struct {
	suite.Suite
}

func TestShellsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ShellsPublicTestSuite))
}

func (s *ShellsPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		real         bool // New, on the real host
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin + wires FS",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*shells.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux + wires FS",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*shells.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*shells.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*shells.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				s.Equal("*shells.linux", fmt.Sprintf("%T", c))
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
			c := shells.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = shells.New()
			}
			s.Equal("shells", c.Name())
			s.Equal("system", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *ShellsPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		setupFS      func() avfs.VFS
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: canonical /etc/shells",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/shells": "# comment\n/bin/sh\n/bin/bash\n\n/usr/bin/zsh\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{"/bin/sh", "/bin/bash", "/usr/bin/zsh"}, info.Paths)
			},
		},
		{
			name:    "linux: a line over 64 KiB keeps the shells after it",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/shells": "/bin/sh\n# " + strings.Repeat(
						"x",
						70000,
					) + "\n/bin/bash\n/bin/zsh\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{"/bin/sh", "/bin/bash", "/bin/zsh"}, info.Paths)
			},
		},
		{
			name:    "linux: non-absolute entries skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/shells": "/bin/sh\nnologin\nbash\n/bin/zsh\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{"/bin/sh", "/bin/zsh"}, info.Paths)
			},
		},
		{
			name:    "linux: whitespace trimmed",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/shells": "  /bin/bash  \n\t/bin/sh\t\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{"/bin/bash", "/bin/sh"}, info.Paths)
			},
		},
		{
			name:    "linux: empty file",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/shells": "",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{}, info.Paths)
			},
		},
		{
			name:    "linux: missing file soft-misses",
			variant: "linux",
			setupFS: func() avfs.VFS { return memfs.New() },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{}, info.Paths)
			},
		},
		{
			name:    "linux: an /etc/shells that does not read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS { return sourcetest.FailRead(s.T(), memfs.New(), "/etc/shells") },
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /etc/shells")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: an /etc/shells that does not read is an error",
			variant: "darwin",
			setupFS: func() avfs.VFS { return sourcetest.FailRead(s.T(), memfs.New(), "/etc/shells") },
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /etc/shells")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: canonical macOS /etc/shells",
			variant: "darwin",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/shells": "/bin/bash\n/bin/csh\n/bin/dash\n/bin/ksh\n/bin/sh\n/bin/tcsh\n/bin/zsh\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{
					"/bin/bash",
					"/bin/csh",
					"/bin/dash",
					"/bin/ksh",
					"/bin/sh",
					"/bin/tcsh",
					"/bin/zsh",
				}, info.Paths)
			},
		},
		{
			name:    "darwin: missing file soft-misses",
			variant: "darwin",
			setupFS: func() avfs.VFS { return memfs.New() },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*shells.Info)
				s.Require().True(ok)
				s.Equal([]string{}, info.Paths)
			},
		},
		{
			name:    "ubuntu-24.04: the real /etc/shells",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&shells.Info{Paths: []string{
					"/bin/sh",
					"/usr/bin/sh",
					"/bin/bash",
					"/usr/bin/bash",
					"/bin/rbash",
					"/usr/bin/rbash",
					"/usr/bin/dash",
					"/usr/bin/screen",
					"/usr/bin/tmux",
				}}, got)
			},
		},
		{
			name:    "debian-13: the real /etc/shells",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&shells.Info{Paths: []string{
					"/bin/sh",
					"/usr/bin/sh",
					"/bin/bash",
					"/usr/bin/bash",
					"/bin/rbash",
					"/usr/bin/rbash",
					"/usr/bin/dash",
					"/usr/bin/screen",
				}}, got)
			},
		},
		{
			name:    "fedora-42: the real /etc/shells",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&shells.Info{Paths: []string{
					"/bin/sh",
					"/bin/bash",
					"/usr/bin/sh",
					"/usr/bin/bash",
				}}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /etc/shells",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&shells.Info{Paths: []string{
					"/bin/ash",
					"/bin/bash",
					"/bin/csh",
					"/bin/dash",
					"/bin/false",
					"/bin/ksh",
					"/bin/ksh93",
					"/bin/mksh",
					"/bin/pdksh",
					"/bin/sh",
					"/bin/tcsh",
					"/bin/true",
					"/bin/zsh",
					"/usr/bin/csh",
					"/usr/bin/dash",
					"/usr/bin/ksh",
					"/usr/bin/ksh93",
					"/usr/bin/mksh",
					"/usr/bin/passwd",
					"/usr/bin/pdksh",
					"/usr/bin/bash",
					"/usr/bin/tcsh",
					"/usr/bin/zsh",
					"/usr/bin/fish",
					"/usr/bin/scsh",
					"/usr/bin/rash",
					"/usr/bin/nu",
				}}, got)
			},
		},
		{
			name:    "macos-26.5: the real /etc/shells",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&shells.Info{Paths: []string{
					"/bin/bash",
					"/bin/csh",
					"/bin/dash",
					"/bin/ksh",
					"/bin/sh",
					"/bin/tcsh",
					"/bin/zsh",
					"/home/user1/.homebrew/bin/zsh",
				}}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = shells.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = shells.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = shells.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
