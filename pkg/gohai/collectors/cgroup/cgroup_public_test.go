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

package cgroup_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cgroup"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// rhel8Cgroups is the /proc/cgroups of a RHEL 8 host, which mounts each
// controller on a v1 hierarchy.
const rhel8Cgroups = "#subsys_name\thierarchy\tnum_cgroups\tenabled\n" +
	"cpuset\t6\t1\t1\n" +
	"cpu\t2\t64\t1\n" +
	"cpuacct\t2\t64\t1\n" +
	"blkio\t9\t64\t1\n" +
	"memory\t3\t92\t1\n" +
	"devices\t7\t64\t1\n" +
	"pids\t8\t69\t1\n"

// rhel8Systemctl is the systemctl --version of a RHEL 8 host.
const rhel8Systemctl = "systemd 239 (239-74.el8_8)\n" +
	"+PAM +AUDIT +SELINUX +IMA -APPARMOR +SMACK +SYSVINIT +UTMP default-hierarchy=legacy\n"

type CgroupPublicTestSuite struct {
	suite.Suite
}

func TestCgroupPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CgroupPublicTestSuite))
}

func (s *CgroupPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the cgroup collector, in linux, opt-in",
			validateFunc: func(c collector.Collector) {
				s.Equal("cgroup", c.Name())
				s.Equal("linux", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Empty(c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(cgroup.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *CgroupPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux runs systemctl, which the empty host with no cgroups does not",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Equal([]string{"systemctl --version"}, r.Commands)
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
			c, ok := cgroup.Key.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}

func (s *CgroupPublicTestSuite) TestCollect() {
	v1 := map[string]string{"/proc/cgroups": rhel8Cgroups}
	systemd239 := sourcetest.Commands{Out: map[string]string{"systemctl --version": rhel8Systemctl}}
	tests := []struct {
		name         string
		variant      string
		host         string            // a real host, as sourcetest.Host reads it
		files        map[string]string // the files of a fake host, by path
		failRead     []string          // paths whose read fails
		commands     sourcetest.Commands
		validateFunc func(any, error)
	}{
		{
			name:    "ubuntu-24.04: v2, with the controllers of the root",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&cgroup.Info{
					Version: "v2",
					Controllers: []string{
						"cpuset", "cpu", "io", "memory", "hugetlb", "pids", "rdma", "misc", "dmem",
					},
					SystemdVersion: 255,
				}, got)
			},
		},
		{
			name:    "debian-13: v2, with the controllers of the root",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&cgroup.Info{
					Version: "v2",
					Controllers: []string{
						"cpuset",
						"cpu",
						"io",
						"memory",
						"hugetlb",
						"pids",
						"rdma",
						"misc",
					},
					SystemdVersion: 257,
				}, got)
			},
		},
		{
			name:    "fedora-42: v2, with the controllers of the root",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&cgroup.Info{
					Version: "v2",
					Controllers: []string{
						"cpuset",
						"cpu",
						"io",
						"memory",
						"pids",
						"rdma",
						"misc",
						"dmem",
					},
					SystemdVersion: 257,
				}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: v2, with the controllers of the root",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&cgroup.Info{
					Version: "v2",
					Controllers: []string{
						"cpuset",
						"cpu",
						"io",
						"memory",
						"hugetlb",
						"pids",
						"rdma",
						"misc",
					},
					SystemdVersion: 257,
				}, got)
			},
		},
		{
			name:     "linux: v1, with the controllers of /proc/cgroups, as on RHEL 8",
			variant:  "linux",
			files:    v1,
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&cgroup.Info{
					Version: "v1",
					Controllers: []string{
						"cpuset",
						"cpu",
						"cpuacct",
						"blkio",
						"memory",
						"devices",
						"pids",
					},
					SystemdVersion: 239,
				}, got)
			},
		},
		{
			name:    "linux: hybrid, a v2 hierarchy under unified and the v1 controllers",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups": rhel8Cgroups,
				"/sys/fs/cgroup/unified/cgroup.controllers": "",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&cgroup.Info{
					Version: "hybrid",
					Controllers: []string{
						"cpuset",
						"cpu",
						"cpuacct",
						"blkio",
						"memory",
						"devices",
						"pids",
					},
					SystemdVersion: 239,
				}, got)
			},
		},
		{
			name:    "linux: a controller that the kernel turned off, or that has no hierarchy, is left out",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups": "#subsys_name\thierarchy\tnum_cgroups\tenabled\n" +
					"cpu\t2\t64\t1\n" +
					"memory\t3\t1\t0\n" +
					"rdma\t0\t1\t1\n",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"cpu"}, got.(*cgroup.Info).Controllers)
			},
		},
		{
			name:     "linux: a host with no cgroups has no fact",
			variant:  "linux",
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "linux: a host with no systemctl has no systemd version",
			variant: "linux",
			files:   v1,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(0, got.(*cgroup.Info).SystemdVersion)
			},
		},
		{
			name:    "linux: a failed systemctl keeps the cgroup facts, with the error",
			variant: "linux",
			files:   v1,
			commands: sourcetest.Commands{
				Err: map[string]error{"systemctl --version": errors.New("exit status 1")},
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "systemctl --version: exit status 1")
				s.Equal("v1", got.(*cgroup.Info).Version)
			},
		},
		{
			name:    "linux: systemctl output with no version is an error",
			variant: "linux",
			files:   v1,
			commands: sourcetest.Commands{
				Out: map[string]string{"systemctl --version": "systemd\n"},
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "no version")
				s.Equal(0, got.(*cgroup.Info).SystemdVersion)
			},
		},
		{
			name:    "linux: a version that is not a number is an error",
			variant: "linux",
			files:   v1,
			commands: sourcetest.Commands{
				Out: map[string]string{"systemctl --version": "systemd two (2)\n"},
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "systemctl --version")
				s.Equal("v1", got.(*cgroup.Info).Version)
			},
		},
		{
			name:     "linux: a cgroup.controllers that cannot be read is an error",
			variant:  "linux",
			failRead: []string{"/sys/fs/cgroup/cgroup.controllers"},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /sys/fs/cgroup/cgroup.controllers")
				s.Nil(got)
			},
		},
		{
			name:     "linux: a unified/cgroup.controllers that cannot be read is an error",
			variant:  "linux",
			files:    v1,
			failRead: []string{"/sys/fs/cgroup/unified/cgroup.controllers"},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /sys/fs/cgroup/unified/cgroup.controllers")
				s.Nil(got)
			},
		},
		{
			name:     "linux: a /proc/cgroups that cannot be read is an error",
			variant:  "linux",
			failRead: []string{"/proc/cgroups"},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /proc/cgroups")
				s.Nil(got)
			},
		},
		{
			name:    "darwin: unsupported",
			variant: "darwin",
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Nil(got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = cgroup.Key.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				f := sourcetest.FS(s.T(), tt.files)
				sourcetest.FailRead(s.T(), f, tt.failRead...)
				c = cgroup.Key.NewWith(source.Sources{
					Family: family.Debian,
					FS:     f,
					Exec:   tt.commands.Runner(s.T()),
				})
			case "darwin":
				c = cgroup.Key.NewWith(source.Sources{
					Family: family.Darwin,
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
				})
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
