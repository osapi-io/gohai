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
	"syscall"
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
			name:   "Linux runs systemctl, and reads the pressure and the slices, which the empty host with no cgroups does not",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Equal([]string{"/proc/pressure", "/sys/fs/cgroup"}, r.Files)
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
	u := func(v uint64) *uint64 { return &v }
	stall := func(avg10, avg60, avg300 float64, total uint64) *cgroup.Stall {
		return &cgroup.Stall{Avg10: avg10, Avg60: avg60, Avg300: avg300, Total: total}
	}
	v1 := map[string]string{"/proc/cgroups": rhel8Cgroups}
	psi := "some avg10=1.50 avg60=0.75 avg300=0.25 total=1200\n" +
		"full avg10=0.50 avg60=0.25 avg300=0.10 total=400\n"
	systemd239 := sourcetest.Commands{Out: map[string]string{"systemctl --version": rhel8Systemctl}}
	tests := []struct {
		name         string
		variant      string
		host         string            // a real host, as sourcetest.Host reads it
		files        map[string]string // the files of a fake host, by path
		failRead     []string          // paths whose read fails
		notSupported []string          // paths whose read fails with EOPNOTSUPP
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
					Pressure: &cgroup.Pressure{
						CPU: &cgroup.PressureResource{
							Some: stall(0.34, 0.28, 0.29, 23383106),
							Full: stall(0, 0, 0, 0),
						},
						Memory: &cgroup.PressureResource{
							Some: stall(0, 0, 0, 1),
							Full: stall(0, 0, 0, 1),
						},
						IO: &cgroup.PressureResource{
							Some: stall(0, 0, 0, 2140678),
							Full: stall(0, 0, 0, 1642135),
						},
					},
					Slices: map[string]cgroup.Slice{
						"system.slice": {
							MemoryCurrent: u(865480704),
							MemoryPeak:    u(1160081408),
							CPUUsageUsec:  u(92118203),
							IO: map[string]cgroup.IOStat{
								"7:0": {
									RBytes: 10240,
									WBytes: 0,
									RIOs:   10,
									WIOs:   0,
									DBytes: u(0),
									DIOs:   u(0),
								},
								"253:0": {
									RBytes: 622656512,
									WBytes: 41793536,
									RIOs:   5445,
									WIOs:   3706,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
						"user.slice": {
							MemoryCurrent: u(19939328),
							MemoryPeak:    u(264101888),
							CPUUsageUsec:  u(4268555),
							IO: map[string]cgroup.IOStat{
								"253:0": {
									RBytes: 11747328,
									WBytes: 57344,
									RIOs:   661,
									WIOs:   12,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
					},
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
					Pressure: &cgroup.Pressure{
						CPU: &cgroup.PressureResource{
							Some: stall(0.11, 0.16, 0.20, 30230915),
							Full: stall(0, 0, 0, 0),
						},
						Memory: &cgroup.PressureResource{
							Some: stall(0, 0, 0, 6),
							Full: stall(0, 0, 0, 6),
						},
						IO: &cgroup.PressureResource{
							Some: stall(0, 0, 0, 7691448),
							Full: stall(0, 0, 0, 7247630),
						},
					},
					Slices: map[string]cgroup.Slice{
						"system.slice": {
							MemoryCurrent: u(509767680),
							MemoryPeak:    u(827068416),
							CPUUsageUsec:  u(122469319),
							IO: map[string]cgroup.IOStat{
								"254:0": {
									RBytes: 407075840,
									WBytes: 59650560,
									RIOs:   6588,
									WIOs:   11579,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
						"user.slice": {
							MemoryCurrent: u(88047616),
							MemoryPeak:    u(338235392),
							CPUUsageUsec:  u(6749827),
							IO: map[string]cgroup.IOStat{
								"254:0": {
									RBytes: 4165632,
									WBytes: 70733824,
									RIOs:   149,
									WIOs:   93,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
					},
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
					Pressure: &cgroup.Pressure{
						CPU: &cgroup.PressureResource{
							Some: stall(0.13, 0.20, 0.25, 17717339),
							Full: stall(0, 0, 0, 0),
						},
						Memory: &cgroup.PressureResource{
							Some: stall(0, 0, 0, 230),
							Full: stall(0, 0, 0, 1),
						},
						IO: &cgroup.PressureResource{
							Some: stall(0, 0, 0, 2054972),
							Full: stall(0, 0, 0, 1783414),
						},
					},
					Slices: map[string]cgroup.Slice{
						"system.slice": {
							MemoryCurrent: u(778158080),
							MemoryPeak:    u(1079316480),
							CPUUsageUsec:  u(62765885),
							IO: map[string]cgroup.IOStat{
								"251:0": {
									RBytes: 2277376,
									WBytes: 4096,
									RIOs:   105,
									WIOs:   1,
									DBytes: u(2041573376),
									DIOs:   u(1),
								},
								"253:0": {
									RBytes: 345781760,
									WBytes: 64586240,
									RIOs:   4857,
									WIOs:   9089,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
						"user.slice": {
							MemoryCurrent: u(104275968),
							MemoryPeak:    u(349519872),
							CPUUsageUsec:  u(4578152),
							IO: map[string]cgroup.IOStat{
								"253:0": {
									RBytes: 33558528,
									WBytes: 925696,
									RIOs:   2500,
									WIOs:   64,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
					},
				}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: v2, and no pressure, because its kernel turns PSI off",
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
					Slices: map[string]cgroup.Slice{
						"system.slice": {
							MemoryCurrent: u(516349952),
							MemoryPeak:    u(997818368),
							CPUUsageUsec:  u(118421616),
							IO: map[string]cgroup.IOStat{
								"253:0": {
									RBytes: 381119488,
									WBytes: 252491776,
									RIOs:   2383,
									WIOs:   2810,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
						"user.slice": {
							MemoryCurrent: u(164323328),
							MemoryPeak:    u(682541056),
							CPUUsageUsec:  u(12510196),
							IO: map[string]cgroup.IOStat{
								"253:0": {
									RBytes: 48961536,
									WBytes: 110192128,
									RIOs:   2876,
									WIOs:   1467,
									DBytes: u(0),
									DIOs:   u(0),
								},
							},
						},
					},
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
					Slices:         map[string]cgroup.Slice{},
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
					Slices:         map[string]cgroup.Slice{},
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
			name:    "linux: a cancelled systemctl gives no fact",
			variant: "linux",
			files:   v1,
			commands: sourcetest.Commands{
				Err: map[string]error{"systemctl --version": context.Canceled},
			},
			validateFunc: func(got any, err error) {
				s.ErrorIs(err, context.Canceled)
				s.Nil(got)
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
			name:    "linux: the pressure of each resource, and no full line for the CPU before 5.13",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups":         rhel8Cgroups,
				"/proc/pressure/cpu":    "some avg10=2.00 avg60=1.00 avg300=0.50 total=900\n",
				"/proc/pressure/memory": psi,
				"/proc/pressure/io":     psi,
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				resource := &cgroup.PressureResource{
					Some: stall(1.5, 0.75, 0.25, 1200),
					Full: stall(0.5, 0.25, 0.1, 400),
				}
				s.Equal(&cgroup.Pressure{
					CPU:    &cgroup.PressureResource{Some: stall(2, 1, 0.5, 900)},
					Memory: resource,
					IO:     resource,
				}, got.(*cgroup.Info).Pressure)
			},
		},
		{
			name:    "linux: a kernel with psi=0 fails each read with EOPNOTSUPP, and has no pressure",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups":      rhel8Cgroups,
				"/proc/pressure/cpu": psi,
			},
			notSupported: []string{"/proc/pressure/cpu"},
			commands:     systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got.(*cgroup.Info).Pressure)
			},
		},
		{
			name:     "linux: a pressure file that cannot be read keeps the others, with the error",
			variant:  "linux",
			files:    map[string]string{"/proc/cgroups": rhel8Cgroups, "/proc/pressure/io": psi},
			failRead: []string{"/proc/pressure/cpu"},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /proc/pressure/cpu")
				p := got.(*cgroup.Info).Pressure
				s.Nil(p.CPU)
				s.Equal(stall(1.5, 0.75, 0.25, 1200), p.IO.Some)
			},
		},
		{
			name:    "linux: a pressure file that does not parse is an error, and gives no pressure",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups":      rhel8Cgroups,
				"/proc/pressure/cpu": "some avg10=x avg60=0.00 avg300=0.00 total=0\n",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "parse /proc/pressure/cpu: avg10=x")
				s.Nil(got.(*cgroup.Info).Pressure)
			},
		},
		{
			name:    "linux: a total that is not a number is an error",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups":      rhel8Cgroups,
				"/proc/pressure/cpu": "some avg10=0.00 avg60=0.00 avg300=0.00 total=-1\n\n",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "total=-1")
				s.Nil(got.(*cgroup.Info).Pressure)
			},
		},
		{
			name:    "linux: v2, the use of each slice directly under the root, and nil for what the host does not give",
			variant: "linux",
			files: map[string]string{
				"/sys/fs/cgroup/cgroup.controllers":         "cpu io memory pids\n",
				"/sys/fs/cgroup/cgroup.procs":               "",
				"/sys/fs/cgroup/init.scope/cpu.stat":        "usage_usec 1\n",
				"/sys/fs/cgroup/osapi.slice/cpu.stat":       "user_usec 40\nusage_usec 42\n",
				"/sys/fs/cgroup/osapi.slice/memory.current": "4096\n",
				"/sys/fs/cgroup/osapi.slice/pids.current":   "37\n",
				"/sys/fs/cgroup/osapi.slice/io.stat":        "8:0 rbytes=1 wbytes=2 rios=3 wios=4 cost.usage=5\n\n",
				"/sys/fs/cgroup/system.slice/cpu.stat":      "user_usec 1\n",
				"/sys/fs/cgroup/user.slice/memory.current":  "1\n",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]cgroup.Slice{
					"osapi.slice": {
						MemoryCurrent: u(4096),
						PidsCurrent:   u(37),
						CPUUsageUsec:  u(42),
						IO: map[string]cgroup.IOStat{
							"8:0": {RBytes: 1, WBytes: 2, RIOs: 3, WIOs: 4},
						},
					},
					"system.slice": {},
					"user.slice":   {MemoryCurrent: u(1)},
				}, got.(*cgroup.Info).Slices)
			},
		},
		{
			name:    "linux: v2, each device on which io.cost is on, and not one with io.cost off",
			variant: "linux",
			files: map[string]string{
				"/sys/fs/cgroup/cgroup.controllers": "cpu io memory\n",
				"/sys/fs/cgroup/io.cost.qos": "253:0 enable=1 ctrl=auto rpct=0.00 rlat=250000\n" +
					"8:0 enable=0 ctrl=auto rpct=0.00 rlat=250000\n\n",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"253:0"}, got.(*cgroup.Info).IOCost)
			},
		},
		{
			name:     "linux: v2, an io.cost.qos that cannot be read keeps the facts, with the error",
			variant:  "linux",
			files:    map[string]string{"/sys/fs/cgroup/cgroup.controllers": "cpu io memory\n"},
			failRead: []string{"/sys/fs/cgroup/io.cost.qos"},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /sys/fs/cgroup/io.cost.qos")
				s.Equal("v2", got.(*cgroup.Info).Version)
				s.Nil(got.(*cgroup.Info).IOCost)
			},
		},
		{
			name:    "linux: v2, a file of a slice that cannot be read or parsed keeps the rest, with the error",
			variant: "linux",
			files: map[string]string{
				"/sys/fs/cgroup/cgroup.controllers":          "cpu io memory\n",
				"/sys/fs/cgroup/system.slice/memory.current": "many\n",
				"/sys/fs/cgroup/system.slice/io.stat":        "8:0 rbytes=x wbytes=2\n",
				"/sys/fs/cgroup/system.slice/cpu.stat":       "usage_usec 7\n",
			},
			failRead: []string{"/sys/fs/cgroup/system.slice/memory.peak"},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "parse /sys/fs/cgroup/system.slice/memory.current")
				s.Require().ErrorContains(err, "read /sys/fs/cgroup/system.slice/memory.peak")
				s.Require().ErrorContains(err, "parse /sys/fs/cgroup/system.slice/io.stat")
				s.Equal(map[string]cgroup.Slice{
					"system.slice": {
						CPUUsageUsec: u(7),
						IO:           map[string]cgroup.IOStat{"8:0": {WBytes: 2}},
					},
				}, got.(*cgroup.Info).Slices)
			},
		},
		{
			name:    "linux: v1, the slices of the systemd hierarchy, with the memory, cpuacct and blkio of each",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups":                                                          rhel8Cgroups,
				"/sys/fs/cgroup/systemd/release_agent":                                   "",
				"/sys/fs/cgroup/systemd/init.scope/cgroup.procs":                         "1\n",
				"/sys/fs/cgroup/systemd/system.slice/cgroup.procs":                       "",
				"/sys/fs/cgroup/systemd/user.slice/cgroup.procs":                         "",
				"/sys/fs/cgroup/systemd/machine.slice/cgroup.procs":                      "",
				"/sys/fs/cgroup/memory/system.slice/memory.usage_in_bytes":               "1048576\n",
				"/sys/fs/cgroup/memory/system.slice/memory.max_usage_in_bytes":           "2097152\n",
				"/sys/fs/cgroup/pids/system.slice/pids.current":                          "120\n",
				"/sys/fs/cgroup/cpuacct/system.slice/cpuacct.usage":                      "5000000\n",
				"/sys/fs/cgroup/cpuacct/user.slice/cpuacct.usage":                        "1999\n",
				"/sys/fs/cgroup/blkio/system.slice/blkio.throttle.io_serviced_recursive": "8:0 Read 1\n8:0 Write 2\n8:0 Sync 3\n8:0 Async 0\n8:0 Discard 0\n8:0 Total 3\nTotal 3\n",
				"/sys/fs/cgroup/blkio/system.slice/blkio.throttle.io_service_bytes_recursive": "8:0 Read 4096\n8:0 Write 8192\n" +
					"8:0 Sync 12288\n8:0 Async 0\n8:0 Discard 0\n8:0 Total 12288\nTotal 12288\n",
				"/sys/fs/cgroup/blkio/user.slice/blkio.throttle.io_service_bytes_recursive": "8:0 Read 0\n8:0 Write 0\nTotal 0\n",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]cgroup.Slice{
					"machine.slice": {},
					"system.slice": {
						MemoryCurrent: u(1048576),
						MemoryPeak:    u(2097152),
						PidsCurrent:   u(120),
						CPUUsageUsec:  u(5000),
						IO: map[string]cgroup.IOStat{
							"8:0": {
								RBytes: 4096,
								WBytes: 8192,
								RIOs:   1,
								WIOs:   2,
								DBytes: u(0),
								DIOs:   u(0),
							},
						},
					},
					"user.slice": {
						CPUUsageUsec: u(1),
						IO:           map[string]cgroup.IOStat{"8:0": {}},
					},
				}, got.(*cgroup.Info).Slices)
			},
		},
		{
			name:    "linux: v1, a systemd hierarchy that cannot be read is an error, with no slices",
			variant: "linux",
			files: map[string]string{
				"/proc/cgroups":          rhel8Cgroups,
				"/sys/fs/cgroup/systemd": "",
			},
			commands: systemd239,
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /sys/fs/cgroup/systemd")
				s.Empty(got.(*cgroup.Info).Slices)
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
					FS:     sourcetest.ReadError(f, syscall.EOPNOTSUPP, tt.notSupported...),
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
