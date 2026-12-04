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

package disk_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/disk"
	"github.com/osapi-io/gohai/pkg/gohai/internal/platform"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

var (
	_ collector.Collector = (*disk.Linux)(nil)
	_ collector.Collector = (*disk.Darwin)(nil)
)

type DiskPublicTestSuite struct {
	suite.Suite
}

func TestDiskPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DiskPublicTestSuite))
}

func (s *DiskPublicTestSuite) TestNew() {
	orig := platform.Detect
	defer func() { platform.Detect = orig }()

	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*disk.Darwin)
				s.True(ok)
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*disk.Linux)
				s.True(ok)
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*disk.Linux)
				s.True(ok)
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*disk.Linux)
				s.True(ok)
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*disk.Linux)
				s.True(ok)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			platform.Detect = func() string { return tt.detect }
			c := disk.New()
			s.Equal("disk", c.Name())
			s.Equal("hardware", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *DiskPublicTestSuite) TestCollect() {
	const ioregLine = "ioreg -r -c IOBlockStorageDriver -d 2 -l -w0"
	const ioreg = `+-o IOBlockStorageDriver  <class IOBlockStorageDriver, id 0x1>
      "Statistics" = {"Operations (Read)"=0,"Bytes (Read)"=0}
+-o IOBlockStorageDriver  <class IOBlockStorageDriver, id 0x2>
  |   "Statistics" = {"Operations (Write)"=20,"Bytes (Read)"=4096,"Total Time (Read)"=3000000,` +
		`"Total Time (Write)"=5000000,"Bytes (Write)"=8192,"Operations (Read)"=10}
  +-o APPLE SSD Media  <class IOMedia, id 0x3>
        "BSD Name" = "disk0"
        "BSD Name" = "disk0s1"
`
	tests := []struct {
		name         string
		variant      string
		files        map[string]string
		runner       sourcetest.Commands
		nilExec      bool
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: /proc/diskstats, in file order; a device with no reads or writes is left out",
			variant: "linux",
			files: map[string]string{"/proc/diskstats": "" +
				"   8       0 sda 100 5 2000 30 50 6 4000 70 0 90 100 0 0 0 0\n" +
				"   8       1 sda1 1 0 8 1 2 0 16 2 0 3 3\n" +
				"   7       1 loop1 0 0 0 0 0 0 0 0 0 0 0\n" +
				"short line\n"},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&disk.Info{Devices: []disk.Device{
					{
						Name: "sda", ReadCount: 100, ReadBytes: 2000 * 512, ReadTime: 30,
						WriteCount: 50, WriteBytes: 4000 * 512, WriteTime: 70, IOTime: 90,
					},
					{
						Name: "sda1", ReadCount: 1, ReadBytes: 8 * 512, ReadTime: 1,
						WriteCount: 2, WriteBytes: 16 * 512, WriteTime: 2, IOTime: 3,
					},
				}}, got)
			},
		},
		{
			name:    "linux: a line with a counter that is not a number is not a device",
			variant: "linux",
			files: map[string]string{"/proc/diskstats": "" +
				"   8       0 sda 100 5 2000 30 50 6 4000 70 0 90 100 0 0 0 0\n" +
				"   8      16 sdb 100 5 x 30 50 6 4000 70 0 90 100 0 0 0 0\n"},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&disk.Info{Devices: []disk.Device{{
					Name: "sda", ReadCount: 100, ReadBytes: 2000 * 512, ReadTime: 30,
					WriteCount: 50, WriteBytes: 4000 * 512, WriteTime: 70, IOTime: 90,
				}}}, got)
			},
		},
		{
			name:    "linux: no /proc/diskstats gives no devices",
			variant: "linux",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&disk.Info{Devices: []disk.Device{}}, got)
			},
		},
		{
			name:    "linux: a /proc/diskstats that cannot be read is an error",
			variant: "linux",
			files:   map[string]string{"/proc/diskstats/x": ""},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /proc/diskstats: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: drivers with media, times in ms",
			variant: "darwin",
			runner:  sourcetest.Commands{Out: map[string]string{ioregLine: ioreg}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&disk.Info{Devices: []disk.Device{{
					Name: "disk0", ReadCount: 10, WriteCount: 20, ReadBytes: 4096, WriteBytes: 8192,
					ReadTime: 3, WriteTime: 5, IOTime: 8,
				}}}, got)
			},
		},
		{
			name:    "darwin: a figure too large for 64 bits is left out",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{ioregLine: "" +
				"+-o IOBlockStorageDriver  <class IOBlockStorageDriver, id 0x2>\n" +
				`  |   "Statistics" = {"Operations (Read)"=99999999999999999999,` +
				`"Operations (Write)"=20}` + "\n" +
				`        "BSD Name" = "disk0"` + "\n"}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&disk.Info{Devices: []disk.Device{{
					Name: "disk0", WriteCount: 20,
				}}}, got)
			},
		},
		{
			name:    "darwin: no Exec gives no devices",
			variant: "darwin",
			nilExec: true,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&disk.Info{Devices: []disk.Device{}}, got)
			},
		},
		{
			name:    "darwin: ioreg fails",
			variant: "darwin",
			runner:  sourcetest.Commands{Err: map[string]error{ioregLine: errors.New("boom")}},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "ioreg IOBlockStorageDriver: boom")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real /proc/diskstats",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				devs := got.(*disk.Info).Devices
				names := make([]string, 0, len(devs))
				for _, d := range devs {
					names = append(names, d.Name)
				}
				s.Equal([]string{"loop0", "vda", "vda1", "vda15", "vda16"}, names)
				vda := devs[slices.IndexFunc(devs, func(d disk.Device) bool { return d.Name == "vda" })]
				s.Equal(uint64(8526), vda.ReadCount)
				s.Equal(uint64(544487), vda.WriteCount)
				s.Equal(uint64(1177584640), vda.ReadBytes)
				s.Equal(uint64(6650772480), vda.WriteBytes)
			},
		},
		{
			name:    "debian-13: the real /proc/diskstats",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				devs := got.(*disk.Info).Devices
				names := make([]string, 0, len(devs))
				for _, d := range devs {
					names = append(names, d.Name)
				}
				s.Equal([]string{"vda", "vda1", "vda15"}, names)
				vda := devs[slices.IndexFunc(devs, func(d disk.Device) bool { return d.Name == "vda" })]
				s.Equal(uint64(9849), vda.ReadCount)
				s.Equal(uint64(970560), vda.WriteCount)
				s.Equal(uint64(426021376), vda.ReadBytes)
				s.Equal(uint64(6228464128), vda.WriteBytes)
			},
		},
		{
			name:    "fedora-42: the real /proc/diskstats",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				devs := got.(*disk.Info).Devices
				names := make([]string, 0, len(devs))
				for _, d := range devs {
					names = append(names, d.Name)
				}
				s.Equal([]string{"vda", "vda1", "vda2", "vda3", "zram0"}, names)
				vda := devs[slices.IndexFunc(devs, func(d disk.Device) bool { return d.Name == "vda" })]
				s.Equal(uint64(3866), vda.ReadCount)
				s.Equal(uint64(954035), vda.WriteCount)
				s.Equal(uint64(388679168), vda.ReadBytes)
				s.Equal(uint64(11155927552), vda.WriteBytes)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/diskstats",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				devs := got.(*disk.Info).Devices
				names := make([]string, 0, len(devs))
				for _, d := range devs {
					names = append(names, d.Name)
				}
				s.Equal([]string{"vda", "vda1", "vda2"}, names)
				vda := devs[slices.IndexFunc(devs, func(d disk.Device) bool { return d.Name == "vda" })]
				s.Equal(uint64(4882), vda.ReadCount)
				s.Equal(uint64(531083), vda.WriteCount)
				s.Equal(uint64(457174528), vda.ReadBytes)
				s.Equal(uint64(48050680320), vda.WriteBytes)
			},
		},
		{
			name:    "macos-26.5: the real ioreg IOBlockStorageDriver",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				devs := got.(*disk.Info).Devices
				names := make([]string, 0, len(devs))
				for _, d := range devs {
					names = append(names, d.Name)
				}
				s.Equal([]string{"disk0", "disk4", "disk6"}, names)
				s.Equal(uint64(698790423), devs[0].ReadCount)
				s.Equal(uint64(408118376), devs[0].WriteCount)
				s.Equal(uint64(16983585792000), devs[0].ReadBytes)
				s.Equal(uint64(13477017743360), devs[0].WriteBytes)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = disk.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = &disk.Linux{FS: sourcetest.FS(s.T(), tt.files)}
			case "darwin":
				d := &disk.Darwin{Exec: tt.runner.Runner(s.T())}
				if tt.nilExec {
					d.Exec = nil
				}
				c = d
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
