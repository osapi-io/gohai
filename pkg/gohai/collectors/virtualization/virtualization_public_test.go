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

package virtualization_test

import (
	"context"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cpu"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/virtualization"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type VirtualizationPublicTestSuite struct {
	suite.Suite
}

func TestVirtualizationPublicTestSuite(t *testing.T) {
	suite.Run(t, new(VirtualizationPublicTestSuite))
}

const sysProfilerVBox = `Hardware:

    Hardware Overview:

      Model Name: VirtualBox
      Boot ROM Version: VirtualBox-1.0.0
      Model Identifier: MacBookPro18,2
`

const sysProfilerVMware = `Hardware Overview:

      Boot ROM Version: VMW1.234
`

const sysProfilerAppleVM = `Hardware Overview:

      Boot ROM Version: 12345.67.89
      Model Identifier: VirtualMac2,1
`

func (s *VirtualizationPublicTestSuite) TestInContainer() {
	inContainer := func(got bool) { s.True(got) }
	notInContainer := func(got bool) { s.False(got) }
	tests := []struct {
		name         string
		info         *virtualization.Info
		validateFunc func(bool)
	}{
		{
			name: "when the host is a docker guest",
			info: &virtualization.Info{
				Systems: map[string]string{"docker": "guest"},
			},
			validateFunc: inContainer,
		},
		{
			name: "when the host is an nspawn guest in a kvm guest",
			info: &virtualization.Info{
				Systems: map[string]string{"kvm": "guest", "nspawn": "guest"},
			},
			validateFunc: inContainer,
		},
		{
			name: "when the host is a CRI-O container",
			info: &virtualization.Info{
				Systems: map[string]string{"crio": "guest"},
			},
			validateFunc: inContainer,
		},
		{
			name: "when the host is a pod that only its environment shows",
			info: &virtualization.Info{
				Systems: map[string]string{"kubernetes": "guest"},
			},
			validateFunc: inContainer,
		},
		{
			name: "when the host only runs docker",
			info: &virtualization.Info{
				Systems: map[string]string{"docker": "host"},
			},
			validateFunc: notInContainer,
		},
		{
			name: "when the host is a virtual machine",
			info: &virtualization.Info{
				Systems: map[string]string{"kvm": "guest"},
			},
			validateFunc: notInContainer,
		},
		{
			name:         "when nothing was detected",
			info:         &virtualization.Info{},
			validateFunc: notInContainer,
		},
		{name: "when there is no result", info: nil, validateFunc: notInContainer},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(tc.info.InContainer())
		})
	}
}

func (s *VirtualizationPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the virtualization collector, in virtualization, on by default, after cpu",
			validateFunc: func(c collector.Collector) {
				s.Equal("virtualization", c.Name())
				s.Equal("virtualization", string(c.Category()))
				s.True(c.DefaultEnabled())
				s.False(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Equal([]string{"cpu"}, c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(virtualization.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *VirtualizationPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		fs           func() avfs.VFS
		exec         func(*testing.T) source.Runner
		prior        collector.FactReader
		cancel       bool
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "a cpu fact that is not a *cpu.Info is an error",
			prior:   priorOf(s.T(), map[string]any{"cpu": "not a fact"}),
			variant: "linux",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(out any, err error) {
				s.Nil(out)
				s.EqualError(err, "read the fact of cpu: a string, not a *cpu.Info")
			},
		},
		{
			name:    "linux: a cancelled collection is an error, not bare metal",
			variant: "linux",
			cancel:  true,
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: a cancelled collection is an error, not bare metal",
			variant: "darwin",
			cancel:  true,
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: bare metal empty Systems",
			variant: "linux",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Empty(i.Systems)
				s.Empty(i.System)
			},
		},
		{
			name:    "linux: systemd-detect-virt --vm reports kvm",
			variant: "linux",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"systemd-detect-virt --vm": "kvm\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
				s.Equal("kvm", i.System)
			},
		},
		{
			name:    "linux: docker CLI and its daemon socket: a docker host",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/var/run/docker.sock": ""})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh docker": "/usr/bin/docker\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["docker"])
			},
		},
		{
			name:    "linux: docker CLI and a rootless daemon socket: a docker host",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/run/user/1000/docker.sock": ""})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh docker": "/usr/bin/docker\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["docker"])
			},
		},
		{
			name:    "linux: docker CLI and a user dir with no socket: not a host",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/run/user/1000/bus": ""})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh docker": "/usr/bin/docker\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.NotContains(i.Systems, "docker")
			},
		},
		{
			name:    "linux: docker CLI with no daemon socket, as in a CI image: not a host",
			variant: "linux",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh docker": "/usr/bin/docker\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.NotContains(i.Systems, "docker")
			},
		},
		{
			name:    "linux: podman CLI inside a podman container: a guest, not a host",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/run/.containerenv": ""})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh podman": "/usr/bin/podman\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["podman"])
				s.Equal("guest", i.Role)
			},
		},
		{
			name:    "linux: a kvm host that is also a kvm guest keeps one role in Systems and Role",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/devices/virtual/misc/kvm": "",
					"/proc/cpuinfo":                 "model name : QEMU Virtual CPU\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("kvm", i.System)
				s.Equal(i.Systems["kvm"], i.Role)
			},
		},
		{
			name:    "linux: podman + nova hosts",
			variant: "linux",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh podman": "/usr/bin/podman\n",
					"sh -c command -v \"$1\" sh nova":   "/usr/bin/nova\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["podman"])
				s.Equal("host", i.Systems["openstack"])
			},
		},
		{
			name:    "linux: xen guest then host (control_d) overrides",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/xen/capabilities": "control_d\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["xen"])
			},
		},
		{
			name:    "linux: vbox host via /proc/modules",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/modules": "vboxdrv 524288 0 - Live 0x0\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["vbox"])
			},
		},
		{
			name:    "linux: vbox guest via /proc/modules",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/modules": "vboxguest 360448 1 - Live 0x0\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["vbox"])
			},
		},
		{
			name:    "linux: kvm guest via /proc/cpuinfo QEMU string",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/cpuinfo": "model name : QEMU Virtual CPU version 2.5+\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: kvm host via /sys/devices/virtual/misc/kvm without hypervisor flag",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/cpuinfo":                 "flags : vmx\n",
					"/sys/devices/virtual/misc/kvm": "",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: kvm guest via hypervisor flag",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/cpuinfo":                 "flags : vmx hypervisor lm\n",
					"/sys/devices/virtual/misc/kvm": "",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: DMI vmware",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "VMware, Inc.\n",
					"/sys/class/dmi/id/product_name": "VMware Virtual Platform\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["vmware"])
			},
		},
		{
			name:    "linux: DMI hyperv",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "Microsoft Corporation\n",
					"/sys/class/dmi/id/product_name": "Virtual Machine\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["hyperv"])
			},
		},
		{
			name:    "linux: DMI parallels",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "Parallels Software International Inc.\n",
					"/sys/class/dmi/id/product_name": "Parallels Virtual Platform\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["parallels"])
			},
		},
		{
			name:    "linux: DMI xen",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/product_name": "HVM domU\n",
					"/sys/class/dmi/id/sys_vendor":   "Xen\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["xen"])
			},
		},
		{
			name:    "linux: DMI qemu/kvm",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/product_name": "Standard PC (Q35 + ICH9, 2009)\n",
					"/sys/class/dmi/id/sys_vendor":   "QEMU\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: DMI openstack via sys_vendor",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "OpenStack Foundation\n",
					"/sys/class/dmi/id/product_name": "OpenStack Nova\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["openstack"])
			},
		},
		{
			name:    "linux: DMI openstack via product_name (Red Hat variant)",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "Red Hat\n",
					"/sys/class/dmi/id/product_name": "OpenStack Compute\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["openstack"])
			},
		},
		{
			name:    "linux: DMI amazonec2",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor": "Amazon EC2\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["amazonec2"])
			},
		},
		{
			name:    "linux: DMI veertu",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor": "Veertu, Inc.\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["veertu"])
			},
		},
		{
			name:    "linux: DMI virtualbox via product_name",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "innotek GmbH\n",
					"/sys/class/dmi/id/product_name": "VirtualBox\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["vbox"])
			},
		},
		{
			name:    "linux: DMI kvm via RHEV product",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/sys_vendor":   "Red Hat\n",
					"/sys/class/dmi/id/product_name": "RHEV Hypervisor\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: DMI bhyve via product_name",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/sys/class/dmi/id/product_name": "BHYVE\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["bhyve"])
			},
		},
		{
			name:    "linux: cpuinfo Common 32-bit KVM processor → kvm guest",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/cpuinfo": "model name : Common 32-bit KVM processor\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: cgroup v2 docker path with an empty controller list",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/docker/47341cd3bba14d17d3d67e6b4bd3b46f\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: cgroup nested docker (systemd /system.slice/docker-*.scope)",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/system.slice/docker-47341cd3bba14d17d3d67e6b4bd3b46f.scope\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: cgroup nested docker (docker-ce layout)",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/docker-ce/docker/b15b851234abcdef\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: kvm via cpu prior (nested VM without /sys/devices/virtual/misc/kvm)",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			prior: &gohai.Facts{
				CPU: &cpu.Info{HypervisorVendor: "KVM", VirtualizationType: "full"},
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
			},
		},
		{
			name:    "linux: lxc host missing cgroup file → no lxc",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh lxc-start": "/usr/bin/lxc-start\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Empty(i.Systems["lxc"])
			},
		},
		{
			name:    "linux: lxc host cgroup root not / → no lxc",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/some/subpath\n",
				})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh lxc-start": "/usr/bin/lxc-start\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Empty(i.Systems["lxc"])
			},
		},
		{
			name:    "linux: lxc host cgroup malformed line → no lxc",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "malformed\n",
				})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh lxc-start": "/usr/bin/lxc-start\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Empty(i.Systems["lxc"])
			},
		},
		{
			name:    "linux: lxc host via lxc-start on PATH + cgroup roots all /",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/\n",
				})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh lxc-start": "/usr/bin/lxc-start\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["lxc"])
			},
		},
		{
			name:    "linux: openvz host then guest precedence (host wins)",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/proc/bc/0": "", "/proc/vz": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["openvz"])
			},
		},
		{
			name:    "linux: openvz guest",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/proc/vz": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["openvz"])
			},
		},
		{
			name:    "linux: hyperv guest via kvp_pool_3 with hypervisor_host extraction",
			variant: "linux",
			fs: func() avfs.VFS {
				// A KVP pool blob. Ohai scans for printable bytes between
				// "HostName" and "HostingSystemEditionId". Embed NULs and
				// mixed case so printable-filter + lowercasing both run.
				blob := "junk\x00HostName\x00\x00HyperV-Host-01\x00\x00HostingSystemEditionId\x00more"
				return sourcetest.FS(s.T(), map[string]string{"/var/lib/hyperv/.kvp_pool_3": blob})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["hyperv"])
				s.Equal("hyperv-host-01", i.HypervisorHost)
			},
		},
		{
			name:    "linux: hyperv kvp_pool_3 without HostName leaves hypervisor_host empty",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(
					s.T(),
					map[string]string{"/var/lib/hyperv/.kvp_pool_3": "empty-pool"},
				)
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["hyperv"])
				s.Empty(i.HypervisorHost)
			},
		},
		{
			name:    "linux: linux-vserver host via s_context: 0",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/status": "Name: bash\ns_context: 0\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["linux-vserver"])
			},
		},
		{
			name:    "linux: linux-vserver guest via VxID",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/status": "Name: bash\nVxID: 42\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["linux-vserver"])
			},
		},
		{
			name:    "linux: cgroup docker container",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "12:devices:/docker/abc123\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: cgroup containerd remaps to docker",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "12:devices:/containerd/xyz\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: cgroup lxc",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "12:devices:/lxc/c1\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["lxc"])
			},
		},
		{
			name:    "linux: cgroup v2 Kubernetes pod with containerd",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod1a2b.slice/cri-containerd-0123abcd.scope\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("docker", i.System)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: cgroup v2 Kubernetes pod with CRI-O",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-pod9f.slice/crio-89abcdef.scope\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("crio", i.System)
				s.Equal("guest", i.Role)
			},
		},
		{
			name:    "linux: cgroup v2 Kubernetes pod with Docker",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup": "0::/kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-pod9f.slice/docker-89abcdef.scope\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("docker", i.System)
				s.Equal("guest", i.Role)
			},
		},
		{
			name:    "linux: a pod with a cgroup namespace is found by its environment",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup":  "0::/\n",
					"/proc/self/environ": "PATH=/usr/bin\x00KUBERNETES_SERVICE_HOST=10.96.0.1\x00",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("kubernetes", i.System)
				s.Equal("guest", i.Role)
			},
		},
		{
			name:    "linux: Kubernetes is a layer when the runtime is known",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/cgroup":  "0::/kubepods.slice/kubepods-pod1.slice/cri-containerd-0123.scope\n",
					"/proc/self/environ": "KUBERNETES_SERVICE_HOST=10.96.0.1\x00",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("docker", i.System)
				s.Equal("guest", i.Systems["kubernetes"])
			},
		},
		{
			name:    "linux: a non-root agent reads container= from its own environment",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/self/environ": "container=lxc-libvirt\x00",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("lxc", i.System)
			},
		},
		{
			name:    "linux: /run/.containerenv is a podman container",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/run/.containerenv": "engine=\"podman-5.2.0\"\n",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("podman", i.System)
				s.Equal("guest", i.Role)
			},
		},
		{
			name:    "linux: environ container=lxc",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/1/environ": "PATH=/usr/bin\x00container=lxc\x00",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["lxc"])
			},
		},
		{
			name:    "linux: environ container=systemd-nspawn",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/1/environ": "container=systemd-nspawn\x00",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["nspawn"])
			},
		},
		{
			name:    "linux: environ container=podman",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/1/environ": "container=podman\x00",
				})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["podman"])
			},
		},
		{
			name:    "linux: /.dockerenv override forces docker guest",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/.dockerenv": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: /.dockerinit alternate",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/.dockerinit": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: lxd guest via /dev/lxd/sock",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/dev/lxd/sock": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["lxd"])
			},
		},
		{
			name:    "linux: lxd host via /var/lib/lxd/devlxd",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/var/lib/lxd/devlxd": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["lxd"])
			},
		},
		{
			name:    "linux: lxd snap host path",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(
					s.T(),
					map[string]string{"/var/snap/lxd/common/lxd/devlxd": ""},
				)
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["lxd"])
			},
		},
		{
			name:    "linux: nested kvm guest + docker host",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/cpuinfo":        "model name : QEMU Virtual CPU\n",
					"/var/run/docker.sock": "",
				})
			},
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh docker": "/usr/bin/docker\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["kvm"])
				s.Equal("host", i.Systems["docker"])
				s.Len(i.Systems, 2)
			},
		},
		{
			name:    "linux: no commands, so only the file-based detections run",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/.dockerenv": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["docker"])
			},
		},
		{
			name:    "linux: xen guest only (no /proc/xen/capabilities)",
			variant: "linux",
			fs: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{"/proc/xen/other": ""})
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["xen"])
			},
		},
		{
			name:    "linux: systemd-detect-virt empty output skipped",
			variant: "linux",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"systemd-detect-virt --vm": "\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Empty(i.Systems)
			},
		},
		{
			name:    "darwin: bare metal Mac empty",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Empty(i.Systems)
			},
		},
		{
			name:    "darwin: docker host on PATH",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh docker": "/usr/local/bin/docker\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["docker"])
			},
		},
		{
			name:    "darwin: VBoxManage host on PATH",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh VBoxManage": "/usr/local/bin/VBoxManage\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["vbox"])
			},
		},
		{
			name:    "darwin: prlctl host on PATH",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sh -c command -v \"$1\" sh prlctl": "/usr/local/bin/prlctl\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["parallels"])
			},
		},
		{
			name:    "darwin: VMware Fusion app present",
			variant: "darwin",
			fs: func() avfs.VFS {
				return sourcetest.FS(
					s.T(),
					map[string]string{"/Applications/VMware Fusion.app": ""},
				)
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["vmware"])
			},
		},
		{
			name:    "darwin: QEMU/Virtualization.framework guest via sysctl",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sysctl -n kern.hv_vmm_present": "1\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["qemu"])
			},
		},
		{
			name:    "darwin: a VMware Fusion guest also has hv_vmm_present, and is vmware, not qemu",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sysctl -n kern.hv_vmm_present":      "1\n",
					"system_profiler SPHardwareDataType": sysProfilerVMware,
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("vmware", i.System)
				s.NotContains(i.Systems, "qemu")
			},
		},
		{
			name:    "darwin: sysctl returns 0, no qemu detection",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"sysctl -n kern.hv_vmm_present": "0\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.NotContains(i.Systems, "qemu")
			},
		},
		{
			name:    "darwin: Parallels guest via ioreg",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"ioreg -n pci1ab8,4000": "    | |   \"compatible\" = <\"pci1ab8,4000\">\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["parallels"])
			},
		},
		{
			name:    "darwin: VirtualBox guest via system_profiler Boot ROM",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"system_profiler SPHardwareDataType": sysProfilerVBox,
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["vbox"])
			},
		},
		{
			name:    "darwin: VMware guest via system_profiler Boot ROM",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"system_profiler SPHardwareDataType": sysProfilerVMware,
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["vmware"])
			},
		},
		{
			name:    "darwin: Apple VM via Model Identifier",
			variant: "darwin",
			fs:      func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					"system_profiler SPHardwareDataType": sysProfilerAppleVM,
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("guest", i.Systems["apple"])
			},
		},
		{
			name:    "darwin: no commands, so only the file-based detections run",
			variant: "darwin",
			fs: func() avfs.VFS {
				return sourcetest.FS(
					s.T(),
					map[string]string{"/Applications/VMware Fusion.app": ""},
				)
			},
			exec: func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*virtualization.Info)
				s.Require().True(ok)
				s.Equal("host", i.Systems["vmware"])
			},
		},
		{
			name:    "ubuntu-24.04: the real probes, a docker host in an Apple VM",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&virtualization.Info{
					System:  "docker",
					Role:    "host",
					Systems: map[string]string{"apple": "guest", "docker": "host"},
				}, got)
			},
		},
		{
			name:    "debian-13: the real probes, a docker host in an Apple VM",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&virtualization.Info{
					System:  "docker",
					Role:    "host",
					Systems: map[string]string{"apple": "guest", "docker": "host"},
				}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real probes, a docker host in an Apple VM",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&virtualization.Info{
					System:  "docker",
					Role:    "host",
					Systems: map[string]string{"apple": "guest", "docker": "host"},
				}, got)
			},
		},
		{
			name:    "fedora-42: the real probes, docker and podman hosts in an Apple VM",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&virtualization.Info{
					System: "podman",
					Role:   "host",
					Systems: map[string]string{
						"apple":  "guest",
						"docker": "host",
						"podman": "host",
					},
				}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = virtualization.Key.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = virtualization.Key.NewWith(
					source.Sources{Family: family.Debian, FS: tt.fs(), Exec: tt.exec(s.T())},
				)
			case "darwin":
				c = virtualization.Key.NewWith(
					source.Sources{Family: family.Darwin, FS: tt.fs(), Exec: tt.exec(s.T())},
				)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancel {
				cancel()
			}
			tt.validateFunc(c.Collect(ctx, tt.prior))
		})
	}
}

func (s *VirtualizationPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux reads the KVM device",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Files, "/sys/devices/virtual/misc/kvm")
			},
		},
		{
			name:   "macOS reads nothing more",
			detect: "darwin",
			validateFunc: func(r collector.Reads) {
				s.Empty(r)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := virtualization.Key.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}

// priorOf is a prior that gives the fact of each collector by its name,
// such as a value that is not the type of the collector.
func priorOf(
	t *testing.T,
	facts map[string]any,
) collector.FactReader {
	m := mocks.NewMockFactReader(gomock.NewController(t))
	m.EXPECT().
		Fact(gomock.Any()).
		DoAndReturn(func(k collector.Key) (any, bool) {
			v, ok := facts[k.Name()]

			return v, ok
		}).
		AnyTimes()

	return m
}
