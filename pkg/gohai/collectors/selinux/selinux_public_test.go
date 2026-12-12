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

package selinux_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/selinux"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// sestatusEnforcing is a minimal sestatus output for an enforcing host.
const sestatusEnforcing = `SELinux status:                 enabled
SELinuxfs mount:                /sys/fs/selinux
SELinux mount point:            /sys/fs/selinux
Loaded policy name:             targeted
Current mode:                   enforcing
Mode from config file:          enforcing
Policy MLS status:              enabled
Policy deny_unknown status:     allowed
Memory protection checking:     actual (secure)
Max kernel policy version:      33
Policy version:                 33
`

// sestatusPermissive is a minimal sestatus output for a permissive host.
const sestatusPermissive = `SELinux status:                 enabled
Loaded policy name:             minimum
Current mode:                   permissive
Max kernel policy version:      30
`

// sestatusDisabled is sestatus output when SELinux is disabled at
// runtime but the config file still exists.
const sestatusDisabled = `SELinux status:                 disabled
`

// deniedDir is a host where a run that is not root cannot list path, as
// the store of the SELinux policy.
type deniedDir struct {
	avfs.VFS
	path string
}

// ReadDir refuses path with a permission error, and lists any other
// directory.
func (d deniedDir) ReadDir(
	name string,
) ([]fs.DirEntry, error) {
	if name == d.path {
		return nil, fs.ErrPermission
	}

	return d.VFS.ReadDir(name)
}

type SelinuxPublicTestSuite struct {
	suite.Suite
}

func TestSelinuxPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SelinuxPublicTestSuite))
}

func (s *SelinuxPublicTestSuite) TestNew() {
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
				s.Equal("*selinux.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*selinux.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*selinux.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*selinux.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*selinux.linux", fmt.Sprintf("%T", c))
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
			c := selinux.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = selinux.New()
			}
			s.Equal("selinux", c.Name())
			s.Equal("security", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.Equal(collector.StatusOK, c.Privilege().Status)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *SelinuxPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		setupFS      func() avfs.VFS
		setupExec    func(ctrl *gomock.Controller) *mocks.MockRunner
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "darwin: unsupported",
			variant: "darwin",
			setupFS: func() avfs.VFS { return memfs.New() },
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: with no /etc/selinux/config SELinux is disabled",
			variant: "linux",
			setupFS: func() avfs.VFS { return memfs.New() },
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				return mocks.NewMockRunner(ctrl)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("disabled", info.Status)
				s.Equal("", info.CurrentMode)
				s.Equal("", info.LoadedPolicyName)
				s.Equal("", info.MaxKernelPolicyVersion)
				s.Equal("", info.PolicyVersion)
			},
		},
		{
			name:    "linux: SELINUX=disabled in the config with an enforcing kernel is enforcing, as the kernel gives the status",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "# comment\nSELINUX=disabled\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return(nil, fmt.Errorf("exec sestatus: %w", exec.ErrNotFound))
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("disabled", info.ConfigMode)
				s.Equal("targeted", info.LoadedPolicyName)
			},
		},
		{
			name:    "linux: a config line over 64 KiB keeps the config lines after it",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config": "# " + strings.Repeat(
						"x",
						70000,
					) + "\nSELINUX=permissive\nSELINUXTYPE=mls\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return(nil, fmt.Errorf("exec sestatus: %w", exec.ErrNotFound))
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("permissive", info.ConfigMode)
				s.Equal("mls", info.LoadedPolicyName)
			},
		},
		{
			name:    "linux: a line over 64 KiB keeps the config and sestatus lines after it",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config": "# " + strings.Repeat(
						"x",
						70000,
					) + "\nSELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte("Note: "+strings.Repeat("x", 70000)+"\n"+sestatusEnforcing), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("33", info.PolicyVersion)
			},
		},
		{
			name:    "linux: the modules in the store of the loaded policy",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce":                                     "1\n",
					"/etc/selinux/config":                                         "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
					"/var/lib/selinux/targeted/active/modules/100/zebra/cil":      "x",
					"/var/lib/selinux/targeted/active/modules/100/apache/cil":     "x",
					"/var/lib/selinux/targeted/active/modules/400/apache/cil":     "x",
					"/var/lib/selinux/targeted/active/modules/400/osapi/cil":      "x",
					"/var/lib/selinux/targeted/active/modules/disabled/ghost/cil": "x",
					"/var/lib/selinux/targeted/active/modules/200":                "a file, not a priority",
					"/var/lib/selinux/mls/active/modules/400/other/cil":           "x",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(sestatusEnforcing), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal([]string{"apache", "osapi", "zebra"}, info.Modules)
			},
		},
		{
			name:    "linux: a run that is not root has no modules and no error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return deniedDir{
					VFS: sourcetest.FS(s.T(), map[string]string{
						"/sys/fs/selinux/enforce":                                "1\n",
						"/var/lib/selinux/targeted/active/modules/400/osapi/cil": "x",
					}),
					path: "/var/lib/selinux/targeted/active/modules",
				}
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Empty(info.Modules)
			},
		},
		{
			name:    "linux: a store that cannot be read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce":                  "1\n",
					"/var/lib/selinux/targeted/active/modules": "a file, not a store",
				})
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /var/lib/selinux/targeted/active/modules")
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
			},
		},
		{
			name:    "linux: a config with no type reads the store of the targeted policy",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce":                                "1\n",
					"/var/lib/selinux/targeted/active/modules/400/osapi/cil": "x",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal([]string{"osapi"}, info.Modules)
			},
		},
		{
			name:    "linux: enforcing with sestatus",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(sestatusEnforcing), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("33", info.MaxKernelPolicyVersion)
				s.Equal("33", info.PolicyVersion)
			},
		},
		{
			name:    "linux: permissive with sestatus",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "0\n",
					"/etc/selinux/config":     "SELINUX=permissive\nSELINUXTYPE=minimum\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(sestatusPermissive), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("permissive", info.CurrentMode)
				s.Equal("minimum", info.LoadedPolicyName)
				s.Equal("30", info.MaxKernelPolicyVersion)
				s.Equal("", info.PolicyVersion)
			},
		},
		{
			name:    "linux: no sestatus: the kernel gives the status and the mode",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return(nil, fmt.Errorf("sestatus: %w", exec.ErrNotFound))
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("", info.MaxKernelPolicyVersion)
				s.Equal("", info.PolicyVersion)
			},
		},
		{
			name:    "linux: the kernel decides over a sestatus that says disabled",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "0\n",
					"/etc/selinux/config":     "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(sestatusDisabled), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("permissive", info.CurrentMode)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("", info.MaxKernelPolicyVersion)
				s.Equal("", info.PolicyVersion)
			},
		},
		{
			name:    "linux: with no commands only the config is read",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: nil,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("", info.MaxKernelPolicyVersion)
				s.Equal("", info.PolicyVersion)
			},
		},
		{
			name:    "linux: config says enforcing, the kernel has no selinuxfs: disabled",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/etc/selinux/config": "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				return mocks.NewMockRunner(ctrl)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("disabled", info.Status)
				s.Equal("enforcing", info.ConfigMode)
				s.Equal("", info.CurrentMode)
			},
		},
		{
			name:    "linux: no config file, the kernel has SELinux on: enabled",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/sys/fs/selinux/enforce": "1\n"})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(sestatusEnforcing), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("", info.ConfigMode)
			},
		},
		{
			name:    "linux: a sestatus that fails keeps the kernel and config facts",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "SELINUX=permissive\nSELINUXTYPE=mls\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return(nil, errors.New("signal: killed"))
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "sestatus: signal: killed")
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("permissive", info.ConfigMode)
				s.Equal("mls", info.LoadedPolicyName)
			},
		},
		{
			name:    "linux: an enforce file that cannot be read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/sys/fs/selinux/enforce", 0o755))
				return f
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				return mocks.NewMockRunner(ctrl)
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /sys/fs/selinux/enforce")
				s.Exactly(nil, got)
			},
		},
		{
			// config line with no '=' separator exercises the !ok branch
			// in parseConfigFile.
			name:    "linux: config line without equals sign skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "SELINUX=enforcing\nthis line has no equals\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(sestatusEnforcing), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("33", info.MaxKernelPolicyVersion)
				s.Equal("33", info.PolicyVersion)
			},
		},
		{
			// sestatus output line with no ':' exercises the !ok branch
			// in parseSestatus.
			name:    "linux: sestatus line without colon skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/fs/selinux/enforce": "1\n",
					"/etc/selinux/config":     "SELINUX=enforcing\nSELINUXTYPE=targeted\n",
				})
			},
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				// Include a line with no colon to exercise the !ok branch.
				out := "SELinux status: enabled\nno colon here\nCurrent mode: enforcing\n"
				m.EXPECT().
					Execute(gomock.Any(), "sestatus").
					Return([]byte(out), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*selinux.Info)
				s.Require().True(ok)
				s.Equal("enabled", info.Status)
				s.Equal("enforcing", info.CurrentMode)
				s.Equal("targeted", info.LoadedPolicyName)
				s.Equal("", info.MaxKernelPolicyVersion)
				s.Equal("", info.PolicyVersion)
			},
		},
		{
			name:    "ubuntu-24.04: the real host has no selinuxfs, so it is disabled",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&selinux.Info{Status: "disabled"}, got)
			},
		},
		{
			name:    "debian-13: the real host has no selinuxfs, so it is disabled",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&selinux.Info{Status: "disabled"}, got)
			},
		},
		{
			name:    "fedora-42: the real config, enforce and sestatus",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&selinux.Info{
					Status:                 "enabled",
					CurrentMode:            "enforcing",
					ConfigMode:             "enforcing",
					MaxKernelPolicyVersion: "34",
					LoadedPolicyName:       "targeted",
				}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real config, enforce and sestatus",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&selinux.Info{
					Status:                 "enabled",
					CurrentMode:            "enforcing",
					ConfigMode:             "enforcing",
					MaxKernelPolicyVersion: "33",
					LoadedPolicyName:       "targeted",
				}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			ctrl := gomock.NewController(s.T())

			var c collector.Collector
			switch tt.variant {
			case "host":
				c = selinux.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				src := source.Sources{
					Family: family.Debian,
					FS:     tt.setupFS(),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
				}
				if tt.setupExec != nil {
					src.Exec = tt.setupExec(ctrl)
				}
				c = selinux.NewWith(src)
			case "darwin":
				c = selinux.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     sourcetest.FS(s.T(), nil),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}

			got, err := c.Collect(context.Background(), nil)

			tt.validateFunc(got, err)
		})
	}
}

func (s *SelinuxPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux reads the modules of the policy and runs sestatus",
			detect: "rhel",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Files, "/var/lib/selinux")
				s.Contains(r.Commands, "sestatus")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := selinux.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
