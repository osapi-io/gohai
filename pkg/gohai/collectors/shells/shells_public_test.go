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
	"io/fs"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/collector"
	"github.com/osapi-io/gohai/internal/sourcetest"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/shells"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

var (
	_ collector.Collector = (*shells.Linux)(nil)
	_ collector.Collector = (*shells.Darwin)(nil)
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
		validateFunc func(shells.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin + wires FS",
			detect: "darwin",
			validateFunc: func(c shells.Collector) {
				_, ok := c.(*shells.Darwin)
				s.True(ok)
				s.NotNil(func() avfs.VFS { return shells.NewDarwin().FS }())
			},
		},
		{
			name:   "debian dispatches to Linux + wires FS",
			detect: "debian",
			validateFunc: func(c shells.Collector) {
				_, ok := c.(*shells.Linux)
				s.True(ok)
				s.NotNil(func() avfs.VFS { return shells.NewLinux().FS }())
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c shells.Collector) {
				_, ok := c.(*shells.Linux)
				s.True(ok)
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c shells.Collector) {
				_, ok := c.(*shells.Linux)
				s.True(ok)
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c shells.Collector) {
				_, ok := c.(*shells.Linux)
				s.True(ok)
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c shells.Collector) {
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
		validateFunc func(any, error)
	}{
		{
			name:    "linux: canonical /etc/shells",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				_ = f.MkdirAll("/etc", 0o755)
				_ = f.WriteFile("/etc/shells",
					[]byte("# comment\n/bin/sh\n/bin/bash\n\n/usr/bin/zsh\n"),
					fs.FileMode(0o644))
				return f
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
				f := memfs.New()
				_ = f.MkdirAll("/etc", 0o755)
				_ = f.WriteFile("/etc/shells",
					[]byte("/bin/sh\n# "+strings.Repeat("x", 70000)+"\n/bin/bash\n/bin/zsh\n"),
					fs.FileMode(0o644))
				return f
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
				f := memfs.New()
				_ = f.MkdirAll("/etc", 0o755)
				_ = f.WriteFile("/etc/shells",
					[]byte("/bin/sh\nnologin\nbash\n/bin/zsh\n"),
					fs.FileMode(0o644))
				return f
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
				f := memfs.New()
				_ = f.MkdirAll("/etc", 0o755)
				_ = f.WriteFile("/etc/shells",
					[]byte("  /bin/bash  \n\t/bin/sh\t\n"),
					fs.FileMode(0o644))
				return f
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
				f := memfs.New()
				_ = f.MkdirAll("/etc", 0o755)
				_ = f.WriteFile("/etc/shells", []byte{}, fs.FileMode(0o644))
				return f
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
				f := memfs.New()
				_ = f.MkdirAll("/etc", 0o755)
				_ = f.WriteFile(
					"/etc/shells",
					[]byte(
						"/bin/bash\n/bin/csh\n/bin/dash\n/bin/ksh\n/bin/sh\n/bin/tcsh\n/bin/zsh\n",
					),
					fs.FileMode(0o644),
				)
				return f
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
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c shells.Collector
			switch tt.variant {
			case "linux":
				c = &shells.Linux{FS: tt.setupFS()}
			case "darwin":
				c = &shells.Darwin{FS: tt.setupFS()}
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
