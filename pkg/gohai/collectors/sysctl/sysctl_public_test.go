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

package sysctl_test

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
	"github.com/osapi-io/gohai/pkg/gohai/collectors/sysctl"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The command lines that the rows answer, as sourcetest.Commands keys them.
const (
	sysctlLine = "sysctl -a"
)

type SysctlPublicTestSuite struct {
	suite.Suite
}

func TestSysctlPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SysctlPublicTestSuite))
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

// errKilled is the error that source.Commands returns for a command that its
// timeout killed: an *exec.ExitError with no exit status.
var errKilled = fmt.Errorf("exec sysctl: stopped after 10s: %w", &exec.ExitError{})

func (s *SysctlPublicTestSuite) TestNew() {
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
				s.Equal("*sysctl.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*sysctl.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*sysctl.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*sysctl.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				s.Equal("*sysctl.linux", fmt.Sprintf("%T", c))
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
			c := sysctl.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = sysctl.New()
			}
			s.Equal("sysctl", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.False(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *SysctlPublicTestSuite) TestCollect() {
	linuxOutput := []byte(`kernel.hostname = myhost
kernel.ostype = Linux
net.ipv4.ip_forward = 0
vm.swappiness = 60
`)
	darwinOutput := []byte(`kern.ostype: Darwin
kern.osrelease: 23.5.0
hw.ncpu: 10
vm.swapusage: total = 1024.00M  used = 512.00M  free = 512.00M  (encrypted)
`)

	tests := []struct {
		name         string
		variant      string
		exec         func(*testing.T) source.Runner
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: canonical key=value output parsed",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: string(linuxOutput)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"kernel.hostname":     "myhost",
					"kernel.ostype":       "Linux",
					"net.ipv4.ip_forward": "0",
					"vm.swappiness":       "60",
				}, info.Params)
			},
		},
		{
			name:    "linux: empty output yields empty params map",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{sysctlLine: ""}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Params)
			},
		},
		{
			name:    "linux: lines without separator skipped",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: "no_separator\nkernel.panic = 1\n"},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"kernel.panic": "1"}, info.Params)
			},
		},
		{
			name:    "linux: empty key skipped",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				// A line with a separator but no key: the key is empty, so it is skipped.
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: " = value\nkernel.panic = 2\n"},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"kernel.panic": "2"}, info.Params)
			},
		},
		{
			name:    "linux: no sysctl yields empty params, no error",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{sysctlLine: fmt.Errorf("sysctl: %w", exec.ErrNotFound)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Params)
			},
		},
		{
			name:    "linux: a value with \": \" keeps its text",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{
						sysctlLine: "dev.cdrom.info = CD-ROM information, Id: cdrom.c 3.20\n",
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"dev.cdrom.info": "CD-ROM information, Id: cdrom.c 3.20",
				}, info.Params)
			},
		},
		{
			name:    "linux: a failed run that printed part of the table gives that part",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: "kernel.panic = 1\n"},
					Err: map[string]error{sysctlLine: exitStatusError(255)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"kernel.panic": "1"}, info.Params)
			},
		},
		{
			name:    "linux: a run stopped by its timeout is an error, not a partial table",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: "kernel.panic = 1\n"},
					Err: map[string]error{sysctlLine: errKilled},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "sysctl -a: exec sysctl: stopped after")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a cancelled run is an error, not a partial table",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: "kernel.panic = 1\n"},
					Err: map[string]error{sysctlLine: context.Canceled},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: output over the size limit is an error, not a partial table",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: "kernel.panic = 1\n"},
					Err: map[string]error{
						sysctlLine: errors.New("exec sysctl: stdout is more than 1048576 bytes"),
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "stdout is more than")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a line over 1 MiB is an error, not a short table",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{
						sysctlLine: "a = 1\nbig = " + strings.Repeat("x", 1<<20) + "\nz = 2\n",
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "sysctl -a: parse:")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a failed run that printed nothing is an error",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{sysctlLine: errors.New("signal: killed")},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "sysctl -a: signal: killed")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: no commands yields empty params, no error",
			variant: "linux",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Params)
			},
		},
		{
			name:    "darwin: colon-separated output parsed",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{sysctlLine: string(darwinOutput)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"kern.ostype":    "Darwin",
					"kern.osrelease": "23.5.0",
					"hw.ncpu":        "10",
					"vm.swapusage":   "total = 1024.00M  used = 512.00M  free = 512.00M  (encrypted)",
				}, info.Params)
			},
		},
		{
			name:    "darwin: no sysctl yields empty params, no error",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{sysctlLine: fmt.Errorf("sysctl: %w", exec.ErrNotFound)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Params)
			},
		},
		{
			name:    "darwin: no commands yields empty params, no error",
			variant: "darwin",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*sysctl.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Params)
			},
		},
		{
			name:    "ubuntu-24.04: the real sysctl -a",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				params := got.(*sysctl.Info).Params
				// Each key of the capture, split at its first " = ".
				s.Len(params, 1336)
				s.Equal("Linux", params["kernel.ostype"])
				s.Equal("7.0.0-42-generic", params["kernel.osrelease"])
				s.Equal("4194304", params["kernel.pid_max"])
				s.Equal("10", params["vm.swappiness"])
			},
		},
		{
			name:    "debian-13: the real sysctl -a",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				params := got.(*sysctl.Info).Params
				// Each key of the capture, split at its first " = ".
				s.Len(params, 1165)
				s.Equal("Linux", params["kernel.ostype"])
				s.Equal("6.12.115+deb13.1-arm64", params["kernel.osrelease"])
				s.Equal("4194304", params["kernel.pid_max"])
				s.Equal("60", params["vm.swappiness"])
			},
		},
		{
			name:    "fedora-42: the real sysctl -a",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				params := got.(*sysctl.Info).Params
				// Each key of the capture, split at its first " = ".
				s.Len(params, 1188)
				s.Equal("Linux", params["kernel.ostype"])
				s.Equal("6.14.0-63.fc42.aarch64", params["kernel.osrelease"])
				s.Equal("4194304", params["kernel.pid_max"])
				s.Equal("60", params["vm.swappiness"])
			},
		},
		{
			name:    "opensuse-leap-16.0: the real sysctl -a",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				params := got.(*sysctl.Info).Params
				// Each key of the capture, split at its first " = ".
				s.Len(params, 1163)
				s.Equal("Linux", params["kernel.ostype"])
				s.Equal("6.12.0-160000.41-default", params["kernel.osrelease"])
				s.Equal("4194304", params["kernel.pid_max"])
				s.Equal("60", params["vm.swappiness"])
			},
		},
		{
			name:    "macos-26.5: the real sysctl -a",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				params := got.(*sysctl.Info).Params
				// Each key of the capture, split at its first ": ".
				s.Len(params, 1831)
				s.Equal("Darwin", params["kern.ostype"])
				s.Equal("25.5.0", params["kern.osrelease"])
				s.Equal("10", params["hw.ncpu"])
				s.Equal("8000", params["kern.maxproc"])
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = sysctl.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = sysctl.NewWith(
					source.Sources{
						Family: family.Debian,
						Exec:   tt.exec(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "darwin":
				c = sysctl.NewWith(
					source.Sources{
						Family: family.Darwin,
						Exec:   tt.exec(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
