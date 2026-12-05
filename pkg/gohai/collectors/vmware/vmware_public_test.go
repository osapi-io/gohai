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

package vmware_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/vmware"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// vmwareToolboxPath is the command name the collector runs, duplicated to
// keep the const private.
const vmwareToolboxPath = "vmware-toolbox-cmd"

type VMwarePublicTestSuite struct {
	suite.Suite
}

func TestVMwarePublicTestSuite(t *testing.T) {
	suite.Run(t, new(VMwarePublicTestSuite))
}

// toolboxCommands is the output of each vmware-toolbox-cmd call of a VMware
// guest, as sourcetest.Commands. session is the answer of `stat raw json
// session`, which only vSphere gives. The call whose args are failing, if
// any, returns err and no output.
func toolboxCommands(
	session string,
	failing string,
	err error,
) sourcetest.Commands {
	answers := map[string]string{
		"-v":                    "12.3.0 build-21581411\n",
		"stat hosttime":         "01 Jan 2026 12:00:00\n",
		"stat speed":            "2600 MHz\n",
		"stat sessionid":        "1\n",
		"stat balloon":          "0 MB\n",
		"stat swap":             "0 MB\n",
		"stat memlimit":         "4096 MB\n",
		"stat memres":           "0 MB\n",
		"stat cpures":           "0 MHz\n",
		"stat cpulimit":         "unlimited\n",
		"upgrade status":        "VMware Tools are up-to-date\n",
		"timesync status":       "Timesync is disabled\n",
		"stat raw json session": session,
	}
	c := sourcetest.Commands{Out: map[string]string{}, Err: map[string]error{}}
	for args, out := range answers {
		line := vmwareToolboxPath + " " + args
		if args == failing {
			c.Err[line] = err
			continue
		}
		c.Out[line] = out
	}

	return c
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
var errKilled = fmt.Errorf("exec vmware-toolbox-cmd: stopped after 10s: %w", &exec.ExitError{})

func (s *VMwarePublicTestSuite) TestNew() {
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
				s.Equal("*vmware.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*vmware.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*vmware.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*vmware.linux", fmt.Sprintf("%T", c))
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
			c := vmware.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = vmware.New()
			}
			s.Equal("vmware", c.Name())
			s.Equal("virtualization", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *VMwarePublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		setupLinux   func() collector.Collector
		setupDarwin  func() collector.Collector
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		// ----- Linux -----
		{
			name:    "linux: vmware SCSI in /proc/scsi/scsi + tools cmd",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi", 0o755))
				s.Require().NoError(f.WriteFile(
					"/proc/scsi/scsi",
					[]byte(
						"Host: scsi0 Channel: 00 Id: 00 Lun: 00\n  Vendor: VMware   Model: Virtual disk\n",
					),
					fs.FileMode(0o444),
				))
				return vmware.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     f,
						Exec:   toolboxCommands("", "", nil).Runner(s.T()),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Equal("12.3.0 build-21581411", i.Version)
				s.Equal("vmware_desktop", i.HostType)
				s.Equal("01 Jan 2026 12:00:00", i.Hosttime)
			},
		},
		{
			name:    "linux: vSphere session JSON sets host_type and host_version",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi", 0o755))
				s.Require().NoError(f.WriteFile("/proc/scsi/scsi",
					[]byte("VMware SCSI\n"),
					fs.FileMode(0o444)))
				return vmware.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     f,
						Exec:   toolboxCommands(`{"version":"7.0.3"}`, "", nil).Runner(s.T()),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Equal("vmware_vsphere", i.HostType)
				s.Equal("7.0.3", i.HostVersion)
			},
		},
		{
			name:    "linux: /proc/scsi/scsi missing but toolbox-cmd responds",
			variant: "linux",
			setupLinux: func() collector.Collector {
				return vmware.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     memfs.New(),
						Exec:   toolboxCommands("", "", nil).Runner(s.T()),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Equal("12.3.0 build-21581411", i.Version)
				s.Equal("vmware_desktop", i.HostType)
			},
		},
		{
			name:    "linux: UpdateInfo failed filtered from stat output",
			variant: "linux",
			setupLinux: func() collector.Collector {
				c := toolboxCommands("", "", nil)
				c.Out[vmwareToolboxPath+" stat hosttime"] = "UpdateInfo failed\n"
				return vmware.NewWith(
					source.Sources{
						Family: family.Debian,
						FS: sourcetest.FS(
							s.T(),
							map[string]string{"/proc/scsi/scsi": "VMware\n"},
						),
						Exec: c.Runner(s.T()),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Empty(i.Hosttime)
				s.Equal("12.3.0 build-21581411", i.Version)
			},
		},
		{
			name:    "linux: invalid vSphere session JSON still sets host_type",
			variant: "linux",
			setupLinux: func() collector.Collector {
				return vmware.NewWith(
					source.Sources{
						Family: family.Debian,
						FS: sourcetest.FS(
							s.T(),
							map[string]string{"/proc/scsi/scsi": "VMware\n"},
						),
						Exec: toolboxCommands("not-json", "", nil).Runner(s.T()),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Equal("vmware_vsphere", i.HostType)
				s.Empty(i.HostVersion)
			},
		},
		{
			name:    "linux: no VMware signals returns nil",
			variant: "linux",
			setupLinux: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return(nil, fmt.Errorf("exec: %w", exec.ErrNotFound)).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: memfs.New(), Exec: m},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: /proc/scsi/scsi that cannot be read is an error",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi/scsi", 0o755))
				return vmware.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     f,
						Exec:   toolboxCommands("", "", nil).Runner(s.T()),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorContains(err, "read /proc/scsi/scsi")
			},
		},
		{
			name:    "linux: vmware-toolbox-cmd -v exits with an error, no fact",
			variant: "linux",
			setupLinux: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return(nil, exitStatusError(1)).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: memfs.New(), Exec: m},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: vmware-toolbox-cmd -v that does not finish is an error",
			variant: "linux",
			setupLinux: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return(nil, context.DeadlineExceeded).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: memfs.New(), Exec: m},
				)
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.EqualError(err, "vmware-toolbox-cmd -v: context deadline exceeded")
			},
		},
		{
			name:    "linux: a raw session query that does not finish keeps the stats, with the error",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/scsi/scsi", []byte("VMware SCSI\n"), fs.FileMode(0o444)))
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: f, Exec: toolboxCommands(
						`{"version":"7.0.3"}`,
						"stat raw json session",
						context.DeadlineExceeded,
					).Runner(s.T())},
				)
			},
			validateFunc: func(got any, err error) {
				s.EqualError(
					err,
					"vmware-toolbox-cmd stat raw json session: context deadline exceeded",
				)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Require().NotNil(i)
				s.Equal("2600 MHz", i.Speed)
				s.Empty(i.HostType)
			},
		},
		{
			name:    "linux: a raw session query that exits with an error is a desktop guest",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/scsi/scsi", []byte("VMware SCSI\n"), fs.FileMode(0o444)))
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: f, Exec: toolboxCommands(
						`{"version":"7.0.3"}`,
						"stat raw json session",
						exitStatusError(1),
					).Runner(s.T())},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Equal("vmware_desktop", i.HostType)
				s.Empty(i.HostVersion)
				s.Equal("2600 MHz", i.Speed)
			},
		},
		{
			name:    "linux: a killed raw session query keeps the stats, not a desktop guest",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/scsi/scsi", []byte("VMware SCSI\n"), fs.FileMode(0o444)))
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: f, Exec: toolboxCommands(
						`{"version":"7.0.3"}`,
						"stat raw json session",
						errKilled,
					).Runner(s.T())},
				)
			},
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, errKilled)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Require().NotNil(i)
				s.Equal("2600 MHz", i.Speed)
				s.Empty(i.HostType)
			},
		},
		{
			name:    "linux: a -v that its timeout killed is an error, not a host with no tools",
			variant: "linux",
			setupLinux: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return(nil, errKilled).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: memfs.New(), Exec: m},
				)
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorIs(err, errKilled)
			},
		},
		{
			name:    "linux: a stat that does not finish keeps the earlier stats",
			variant: "linux",
			setupLinux: func() collector.Collector {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/scsi", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/scsi/scsi", []byte("VMware SCSI\n"), fs.FileMode(0o444)))
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: f, Exec: toolboxCommands(
						`{"version":"7.0.3"}`,
						"stat speed",
						errors.New("signal: killed"),
					).Runner(s.T())},
				)
			},
			validateFunc: func(got any, err error) {
				s.EqualError(err, "vmware-toolbox-cmd stat speed: signal: killed")
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Require().NotNil(i)
				s.Equal("01 Jan 2026 12:00:00", i.Hosttime)
				s.Empty(i.Speed)
				s.Empty(i.HostType)
			},
		},
		{
			name:    "linux: no commands and no /proc/scsi/scsi returns nil",
			variant: "linux",
			setupLinux: func() collector.Collector {
				return vmware.NewWith(
					source.Sources{Family: family.Debian, FS: memfs.New(), Exec: nil},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		// ----- Darwin -----
		{
			name:    "darwin: toolbox-cmd present returns Info",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				return vmware.NewWith(
					source.Sources{
						Family: family.Darwin,
						Exec:   toolboxCommands("", "", nil).Runner(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Equal("12.3.0 build-21581411", i.Version)
				s.Equal("vmware_desktop", i.HostType)
			},
		},
		{
			name:    "darwin: stat command error leaves field empty",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				// speed exits with an error, as a stat the guest does not
				// offer does, so its field is empty.
				return vmware.NewWith(
					source.Sources{
						Family: family.Darwin,
						Exec:   toolboxCommands("", "stat speed", exitStatusError(1)).Runner(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Empty(i.Speed)
				s.Equal("01 Jan 2026 12:00:00", i.Hosttime)
				s.Equal("vmware_desktop", i.HostType)
			},
		},
		{
			name:    "darwin: toolbox-cmd absent returns nil",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return(nil, fmt.Errorf("exec: %w", exec.ErrNotFound)).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Darwin, Exec: m, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: when toolbox-cmd prints nothing returns nil",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return([]byte{}, nil).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Darwin, Exec: m, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: vmware-toolbox-cmd -v that does not finish is an error",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				ctrl := gomock.NewController(s.T())
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().Execute(gomock.Any(), vmwareToolboxPath, "-v").
					Return(nil, context.DeadlineExceeded).AnyTimes()
				return vmware.NewWith(
					source.Sources{Family: family.Darwin, Exec: m, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.EqualError(err, "vmware-toolbox-cmd -v: context deadline exceeded")
			},
		},
		{
			name:    "darwin: a stat that does not finish keeps the version",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				return vmware.NewWith(source.Sources{Family: family.Darwin, Exec: toolboxCommands(
					`{"version":"7.0.3"}`,
					"stat hosttime",
					context.DeadlineExceeded,
				).Runner(s.T()), FS: sourcetest.FS(s.T(), nil)})
			},
			validateFunc: func(got any, err error) {
				s.EqualError(err, "vmware-toolbox-cmd stat hosttime: context deadline exceeded")
				i, ok := got.(*vmware.Info)
				s.Require().True(ok)
				s.Require().NotNil(i)
				s.NotEmpty(i.Version)
				s.Empty(i.Hosttime)
			},
		},
		{
			name:    "darwin: no commands returns nil",
			variant: "darwin",
			setupDarwin: func() collector.Collector {
				return vmware.NewWith(
					source.Sources{Family: family.Darwin, Exec: nil, FS: sourcetest.FS(s.T(), nil)},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real empty /proc/scsi/scsi and a failed vmware-toolbox-cmd",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "fedora-42: the real empty /proc/scsi/scsi and no vmware-toolbox-cmd",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = vmware.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = tt.setupLinux()
			case "darwin":
				c = tt.setupDarwin()
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
