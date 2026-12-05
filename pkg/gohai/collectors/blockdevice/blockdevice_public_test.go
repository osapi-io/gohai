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

package blockdevice_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/blockdevice"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type BlockDevicePublicTestSuite struct {
	suite.Suite
}

func TestBlockDevicePublicTestSuite(t *testing.T) {
	suite.Run(t, new(BlockDevicePublicTestSuite))
}

func (s *BlockDevicePublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*blockdevice.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*blockdevice.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*blockdevice.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*blockdevice.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*blockdevice.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(blockdevice.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := blockdevice.NewWith(source.Sources{Family: tt.detect})
			s.Equal("block_device", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *BlockDevicePublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		host         string            // a real host, as sourcetest.Host reads it
		files        map[string]string // device files, by path
		dirs         []string          // directories that hold no file
		failRead     []string          // paths whose read fails
		links        map[string]string // /sys/block links, to their target
		validateFunc func(any, error)
	}{
		{
			name:    "linux: single disk with full sysfs tree",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block/sda/size":                      "976773168\n",
				"/sys/devices/block/sda/removable":                 "0\n",
				"/sys/devices/block/sda/queue/rotational":          "1\n",
				"/sys/devices/block/sda/queue/physical_block_size": "512\n",
				"/sys/devices/block/sda/queue/logical_block_size":  "512\n",
				"/sys/devices/block/sda/device/model":              "WDC WD5000AAKX\n",
				"/sys/devices/block/sda/device/vendor":             "ATA     \n",
				"/sys/devices/block/sda/device/rev":                "1H15\n",
				"/sys/devices/block/sda/device/state":              "running\n",
				"/sys/devices/block/sda/device/timeout":            "30\n",
				"/sys/devices/block/sda/device/queue_depth":        "32\n",
			},
			links: map[string]string{
				"/sys/block/sda": "/sys/devices/block/sda",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{
					{
						Name:              "sda",
						Size:              "976773168",
						Removable:         "0",
						Rotational:        "1",
						PhysicalBlockSize: "512",
						LogicalBlockSize:  "512",
						Model:             "WDC WD5000AAKX",
						Vendor:            "ATA",
						Rev:               "1H15",
						State:             "running",
						Timeout:           "30",
						QueueDepth:        "32",
					},
				}, info.Devices)
			},
		},
		{
			name:    "linux: multiple devices sorted by readdir order",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block/nvme0n1/size":             "1000215216\n",
				"/sys/devices/block/nvme0n1/removable":        "0\n",
				"/sys/devices/block/nvme0n1/queue/rotational": "0\n",
				"/sys/devices/block/sda/size":                 "500107862\n",
			},
			dirs: []string{"/sys/devices/block/sda/queue"},
			links: map[string]string{
				"/sys/block/nvme0n1": "/sys/devices/block/nvme0n1",
				"/sys/block/sda":     "/sys/devices/block/sda",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{
					{
						Name:       "nvme0n1",
						Size:       "1000215216",
						Removable:  "0",
						Rotational: "0",
					},
					{
						Name: "sda",
						Size: "500107862",
					},
				}, info.Devices)
			},
		},
		{
			name:    "linux: /sys/block absent returns empty list",
			variant: "linux",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{}, info.Devices)
			},
		},
		{
			name:    "linux: device with no optional sysfs files",
			variant: "linux",
			dirs:    []string{"/sys/devices/block/vda"},
			links: map[string]string{
				"/sys/block/vda": "/sys/devices/block/vda",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{
					{Name: "vda"},
				}, info.Devices)
			},
		},
		{
			name:    "linux: firmware_rev populated",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block/sdb/device/firmware_rev": "GXA2\n",
			},
			links: map[string]string{
				"/sys/block/sdb": "/sys/devices/block/sdb",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{
					{Name: "sdb", FirmwareRev: "GXA2"},
				}, info.Devices)
			},
		},
		{
			name:    "linux: non-directory entries in /sys/block are skipped",
			variant: "linux",
			files: map[string]string{
				"/sys/block/not_a_device":     "x",
				"/sys/devices/block/sdc/size": "1024\n",
			},
			links: map[string]string{
				"/sys/block/sdc": "/sys/devices/block/sdc",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{
					{Name: "sdc", Size: "1024"},
				}, info.Devices)
			},
		},
		{
			name:    "linux: a link in /sys/block to a missing device is skipped",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block/sdc/size": "1024\n",
			},
			links: map[string]string{
				"/sys/block/sdc": "/sys/devices/block/sdc",
				"/sys/block/sdd": "/sys/devices/block/gone",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Equal([]blockdevice.BlockDevice{
					{Name: "sdc", Size: "1024"},
				}, info.Devices)
			},
		},
		{
			name:    "linux: a /sys/block that cannot be read is an error",
			variant: "linux",
			files: map[string]string{
				"/sys/block": "x",
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /sys/block: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a device that cannot be stat is an error",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block": "x",
			},
			links: map[string]string{
				"/sys/block/sde": "/sys/devices/block/sde",
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "stat /sys/block/sde: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: an attribute that cannot be read keeps the device and the others",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block/sdf/size": "1024\n",
				"/sys/devices/block/sdg/size": "2048\n",
			},
			dirs:     []string{"/sys/devices/block/sdf/device", "/sys/devices/block/sdg/device"},
			failRead: []string{"/sys/devices/block/sdf/removable"},
			links: map[string]string{
				"/sys/block/sdf": "/sys/devices/block/sdf",
				"/sys/block/sdg": "/sys/devices/block/sdg",
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /sys/block/sdf/removable: ")
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Require().Len(info.Devices, 2)
				s.Equal("1024", info.Devices[0].Size)
				s.Equal("2048", info.Devices[1].Size)
			},
		},
		{
			name:    "linux: a device that cannot be stat keeps the others",
			variant: "linux",
			files: map[string]string{
				"/sys/devices/block":         "x",
				"/sys/devices/disk/sdh/size": "4096\n",
			},
			dirs: []string{"/sys/devices/disk/sdh/device"},
			links: map[string]string{
				"/sys/block/sde": "/sys/devices/block/sde",
				"/sys/block/sdh": "/sys/devices/disk/sdh",
			},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "stat /sys/block/sde: ")
				info, ok := got.(*blockdevice.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Require().Len(info.Devices, 1)
				s.Equal("sdh", info.Devices[0].Name)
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
			name:    "ubuntu-24.04: the real /sys/block",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&blockdevice.Info{
					Devices: []blockdevice.BlockDevice{
						{
							Name:              "loop0",
							Size:              "0",
							Removable:         "0",
							Rotational:        "1",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop1",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop2",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop3",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop4",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop5",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop6",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "loop7",
							Size:              "0",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
						},
						{
							Name:              "vda",
							Size:              "39062500",
							Removable:         "0",
							Rotational:        "1",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
							Vendor:            "0x1af4",
						},
					},
				}, got)
			},
		},
		{
			name:    "debian-13: the real /sys/block",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&blockdevice.Info{
					Devices: []blockdevice.BlockDevice{
						{
							Name:              "vda",
							Size:              "39062500",
							Removable:         "0",
							Rotational:        "1",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
							Vendor:            "0x1af4",
						},
					},
				}, got)
			},
		},
		{
			name:    "fedora-42: the real /sys/block",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&blockdevice.Info{
					Devices: []blockdevice.BlockDevice{
						{
							Name:              "vda",
							Size:              "39062500",
							Removable:         "0",
							Rotational:        "1",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
							Vendor:            "0x1af4",
						},
						{
							Name:              "zram0",
							Size:              "3987456",
							Removable:         "0",
							Rotational:        "0",
							PhysicalBlockSize: "4096",
							LogicalBlockSize:  "4096",
						},
					},
				}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /sys/block",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&blockdevice.Info{
					Devices: []blockdevice.BlockDevice{
						{
							Name:              "vda",
							Size:              "39062500",
							Removable:         "0",
							Rotational:        "1",
							PhysicalBlockSize: "512",
							LogicalBlockSize:  "512",
							Vendor:            "0x1af4",
						},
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
				c = blockdevice.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				f := sourcetest.FS(s.T(), tt.files)
				for _, dir := range tt.dirs {
					s.Require().NoError(f.MkdirAll(dir, 0o755))
				}
				sourcetest.FailRead(s.T(), f, tt.failRead...)
				c = blockdevice.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     sourcetest.Links(s.T(), f, tt.links),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = blockdevice.NewWith(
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
