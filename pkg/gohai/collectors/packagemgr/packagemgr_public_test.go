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

package packagemgr_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/packagemgr"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type PackageMgrPublicTestSuite struct {
	suite.Suite
}

func TestPackageMgrPublicTestSuite(t *testing.T) {
	suite.Run(t, new(PackageMgrPublicTestSuite))
}

func (s *PackageMgrPublicTestSuite) TestNew() {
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
				s.Equal("*packagemgr.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Debian",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*packagemgr.debian", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to RHEL",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*packagemgr.rhel", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*packagemgr.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*packagemgr.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				// New picks the variant for the host the test runs on.
				darwin := fmt.Sprintf("%T", c) == "*packagemgr.darwin"
				s.Equal(runtime.GOOS == "darwin", darwin)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := packagemgr.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = packagemgr.New()
			}
			s.Equal("package_mgr", c.Name())
			s.Equal("software", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

// exitStatusError is the error of a command that exited by itself with a
// status, as an *exec.ExitError of a finished process is.
type exitStatusError int

func (e exitStatusError) Error() string {
	return fmt.Sprintf("exit status %d", int(e))
}

// ExitCode is the status the command exited with.
func (e exitStatusError) ExitCode() int {
	return int(e)
}

func (s *PackageMgrPublicTestSuite) TestCollect() {
	found := func(paths map[string]string) sourcetest.Commands {
		out := map[string]string{}
		for name, p := range paths {
			out["sh -c command -v "+name] = p + "\n"
		}
		return sourcetest.Commands{Out: out}
	}
	is := func(
		name string,
		path string,
	) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			s.Equal(&packagemgr.Info{Name: name, Path: path}, got)
		}
	}
	fails := func(msg string) func(any, error) {
		return func(got any, err error) {
			s.Exactly(nil, got)
			s.EqualError(err, msg)
		}
	}
	tests := []struct {
		name         string
		c            func(source.Runner) collector.Collector
		runner       sourcetest.Commands
		nilExec      bool
		cancel       bool
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name: "debian: apt",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Debian, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: found(
				map[string]string{"apt": "/usr/bin/apt", "apt-get": "/usr/bin/apt-get"},
			),
			validateFunc: is("apt", "/usr/bin/apt"),
		},
		{
			name: "debian: apt-get when apt is missing",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Debian, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner:       found(map[string]string{"apt-get": "/usr/bin/apt-get"}),
			validateFunc: is("apt-get", "/usr/bin/apt-get"),
		},
		{
			name: "rhel: dnf",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.RHEL, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner:       found(map[string]string{"dnf": "/usr/bin/dnf"}),
			validateFunc: is("dnf", "/usr/bin/dnf"),
		},
		{
			name: "linux: apk",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Arch, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner:       found(map[string]string{"apk": "/sbin/apk"}),
			validateFunc: is("apk", "/sbin/apk"),
		},
		{
			name: "darwin: brew on the PATH",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Darwin, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner:       found(map[string]string{"brew": "/opt/homebrew/bin/brew"}),
			validateFunc: is("brew", "/opt/homebrew/bin/brew"),
		},
		{
			name: "darwin: an alias is not a path",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Darwin, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{Out: map[string]string{
				"sh -c command -v brew": "alias brew='echo'\n",
			}},
			validateFunc: is("", ""),
		},
		{
			name: "linux: none found",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Arch, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			validateFunc: is("", ""),
		},
		{
			name: "rhel: a command -v that exits 1 is not found, and the next is tried",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.RHEL, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Out: map[string]string{"sh -c command -v yum": "/usr/bin/yum\n"},
				Err: map[string]error{"sh -c command -v dnf": exitStatusError(1)},
			},
			validateFunc: is("yum", "/usr/bin/yum"),
		},
		{
			name: "debian: a command -v that exits 127, as dash does, is not found",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Debian, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Out: map[string]string{"sh -c command -v apt-get": "/usr/bin/apt-get\n"},
				Err: map[string]error{"sh -c command -v apt": exitStatusError(127)},
			},
			validateFunc: is("apt-get", "/usr/bin/apt-get"),
		},
		{
			name: "rhel: a command -v that exits 127 is not found, and the next is tried",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.RHEL, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Out: map[string]string{"sh -c command -v yum": "/usr/bin/yum\n"},
				Err: map[string]error{"sh -c command -v dnf": exitStatusError(127)},
			},
			validateFunc: is("yum", "/usr/bin/yum"),
		},
		{
			name: "linux: on Alpine, a zypper that exits 127 in busybox ash is not found, so apk is",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Arch, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Out: map[string]string{"sh -c command -v apk": "/sbin/apk\n"},
				Err: map[string]error{"sh -c command -v zypper": exitStatusError(127)},
			},
			validateFunc: is("apk", "/sbin/apk"),
		},
		{
			name: "darwin: a command -v brew that exits 127 is not found",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Darwin, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Err: map[string]error{"sh -c command -v brew": exitStatusError(127)},
			},
			validateFunc: is("", ""),
		},
		{
			name: "rhel: a command -v that fails another way is an error",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.RHEL, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Err: map[string]error{"sh -c command -v dnf": exitStatusError(2)},
			},
			validateFunc: fails("command -v dnf: exit status 2"),
		},
		{
			name: "debian: a cancelled context is an error",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Debian, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			cancel: true,
			runner: sourcetest.Commands{
				Err: map[string]error{"sh -c command -v apt": exitStatusError(1)},
			},
			validateFunc: fails("command -v apt: exit status 1"),
		},
		{
			name: "linux: a command -v that fails another way is an error",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Arch, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Err: map[string]error{"sh -c command -v zypper": exitStatusError(2)},
			},
			validateFunc: fails("command -v zypper: exit status 2"),
		},
		{
			name: "linux: a command -v that does not run is an error",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Arch, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Err: map[string]error{"sh -c command -v zypper": errors.New("permission denied")},
			},
			validateFunc: fails("command -v zypper: permission denied"),
		},
		{
			name: "darwin: a command -v that fails another way is an error",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Darwin, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			runner: sourcetest.Commands{
				Err: map[string]error{"sh -c command -v brew": exitStatusError(2)},
			},
			validateFunc: fails("command -v brew: exit status 2"),
		},
		{
			name: "linux: no commands",
			c: func(e source.Runner) collector.Collector {
				return packagemgr.NewWith(
					source.Sources{Family: family.Arch, Exec: e, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			nilExec:      true,
			validateFunc: is("", ""),
		},
		{
			name:         "ubuntu-24.04: the real command -v answers",
			host:         "testdata/ubuntu-24.04",
			validateFunc: is("apt", "/usr/bin/apt"),
		},
		{
			name:         "debian-13: the real command -v answers",
			host:         "testdata/debian-13",
			validateFunc: is("apt", "/usr/bin/apt"),
		},
		{
			name:         "fedora-42: the real command -v answers",
			host:         "testdata/fedora-42",
			validateFunc: is("dnf", "/usr/sbin/dnf"),
		},
		{
			name:         "opensuse-leap-16.0: the real command -v answers",
			host:         "testdata/opensuse-leap-16.0",
			validateFunc: is("zypper", "/usr/bin/zypper"),
		},
		{
			name:         "macos-26.5: the real command -v answers",
			host:         "testdata/macos-26.5",
			validateFunc: is("brew", "/home/user1/.homebrew/bin/brew"),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			exec := tt.runner.Runner(s.T())
			if tt.nilExec {
				exec = sourcetest.Commands{}.Runner(s.T())
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancel {
				cancel()
			}
			if tt.host != "" {
				tt.validateFunc(
					packagemgr.NewWith(sourcetest.Host(s.T(), tt.host)).Collect(ctx, nil),
				)

				return
			}
			tt.validateFunc(tt.c(exec).Collect(ctx, nil))
		})
	}
}
