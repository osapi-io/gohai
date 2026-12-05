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

package systemdpaths_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/systemdpaths"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The command lines that the rows answer, as sourcetest.Commands keys them.
const (
	systemdPathLine = "systemd-path"
)

type SystemdPathsPublicTestSuite struct {
	suite.Suite
}

func TestSystemdPathsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SystemdPathsPublicTestSuite))
}

func (s *SystemdPathsPublicTestSuite) TestNew() {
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
				s.Equal("*systemdpaths.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*systemdpaths.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*systemdpaths.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*systemdpaths.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*systemdpaths.linux", fmt.Sprintf("%T", c))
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
			c := systemdpaths.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = systemdpaths.New()
			}
			s.Equal("systemd_paths", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *SystemdPathsPublicTestSuite) TestCollect() {
	// realPaths checks a real host's systemd-path: 66 lines of "name:
	// path", run as root, with the distro's binary search path.
	realPaths := func(searchBinaries string) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			info := got.(*systemdpaths.Info)
			s.Len(info.Paths, 66)
			s.Equal("/usr/lib/systemd/system", info.Paths["systemd-system-unit"])
			s.Equal("/tmp", info.Paths["temporary"])
			s.Equal("/root", info.Paths["user"])
			s.Equal(searchBinaries, info.Paths["search-binaries"])
		}
	}
	fullOutput := []byte(`systemd: /usr/lib/systemd
systemd-search-system-unit: /etc/systemd/system.control
systemd-system-unit: /etc/systemd/system
user-configuration: /home/user/.config
user-runtime: /run/user/1000
`)

	tests := []struct {
		name         string
		variant      string
		exec         func(*testing.T) source.Runner
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: a line over 64 KiB keeps the paths after it",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{
						systemdPathLine: "long: /" + strings.Repeat(
							"x",
							70000,
						) + "\nsystemd: /usr/lib/systemd\n",
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal("/usr/lib/systemd", info.Paths["systemd"])
			},
		},
		{
			name:    "linux: full output parsed",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{systemdPathLine: string(fullOutput)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"systemd":                    "/usr/lib/systemd",
					"systemd-search-system-unit": "/etc/systemd/system.control",
					"systemd-system-unit":        "/etc/systemd/system",
					"user-configuration":         "/home/user/.config",
					"user-runtime":               "/run/user/1000",
				}, info.Paths)
			},
		},
		{
			name:    "linux: empty output yields empty paths",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{systemdPathLine: ""}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Paths)
			},
		},
		{
			name:    "linux: line without colon-space skipped",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{
						systemdPathLine: "no_separator\nsystemd: /usr/lib/systemd\n",
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"systemd": "/usr/lib/systemd"}, info.Paths)
			},
		},
		{
			name:    "linux: empty key skipped",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{
						systemdPathLine: ": /some/path\nsystemd: /usr/lib/systemd\n",
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"systemd": "/usr/lib/systemd"}, info.Paths)
			},
		},
		{
			name:    "linux: no systemd-path on the host gives empty paths",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{
						systemdPathLine: fmt.Errorf("exec: %w", exec.ErrNotFound),
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Paths)
			},
		},
		{
			name:    "linux: a failed run is an error",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{
						systemdPathLine: errors.New("exit status 1: permission denied"),
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().Error(err)
				s.Contains(err.Error(), "permission denied")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: no commands yields empty paths, no error",
			variant: "linux",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*systemdpaths.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Paths)
			},
		},
		{
			name:    "darwin: unsupported",
			variant: "darwin",
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real systemd-path",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: realPaths(
				"/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin",
			),
		},
		{
			name:         "debian-13: the real systemd-path",
			variant:      "host",
			host:         "testdata/debian-13",
			validateFunc: realPaths("/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"),
		},
		{
			name:    "fedora-42: the real systemd-path",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: realPaths(
				"/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/var/lib/snapd/snap/bin",
			),
		},
		{
			name:         "opensuse-leap-16.0: the real systemd-path",
			variant:      "host",
			host:         "testdata/opensuse-leap-16.0",
			validateFunc: realPaths("/usr/sbin:/usr/bin:/sbin:/bin"),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = systemdpaths.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = systemdpaths.NewWith(
					source.Sources{
						Family: family.Debian,
						Exec:   tt.exec(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "darwin":
				c = systemdpaths.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     sourcetest.FS(s.T(), nil),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
