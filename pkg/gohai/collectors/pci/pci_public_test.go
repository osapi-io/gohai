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

package pci_test

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/pci"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type PCIPublicTestSuite struct {
	suite.Suite
}

func TestPCIPublicTestSuite(t *testing.T) {
	suite.Run(t, new(PCIPublicTestSuite))
}

func (s *PCIPublicTestSuite) TestNew() {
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
				s.Equal("*pci.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*pci.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				s.Equal("*pci.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				// New picks the variant for the host the test runs on.
				darwin := fmt.Sprintf("%T", c) == "*pci.darwin"
				s.Equal(runtime.GOOS == "darwin", darwin)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := pci.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = pci.New()
			}
			s.Equal("pci", c.Name())
			s.Equal("hardware", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *PCIPublicTestSuite) TestCollect() {
	const ids = "10de  NVIDIA Corporation\n\t1c82  GP107\nC 03  Display controller\n\t00  VGA compatible controller\n"
	dev := "/sys/bus/pci/devices/"
	tests := []struct {
		name         string
		variant      string
		files        map[string]string
		links        map[string]string
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: each device by address; a driver named unknown is empty",
			variant: "linux",
			files: map[string]string{
				"/usr/share/hwdata/pci.ids":   ids,
				dev + "0000:01:00.0/modalias": "pci:v000010DEd00001C82sv00001458sd00003764bc03sc00i00\n",
				dev + "0000:01:00.0/revision": "0xa1\n",
				dev + "0000:02:00.0/modalias": "pci:v000010DEd00001C82sv00001458sd00003764bc03sc00i00\n",
			},
			links: map[string]string{
				dev + "0000:01:00.0/driver": "../../../bus/pci/drivers/nvidia",
				dev + "0000:02:00.0/driver": "../../../bus/pci/drivers/unknown",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&pci.Info{Devices: map[string]pci.Device{
					"0000:01:00.0": {
						VendorID: "10de", VendorName: "NVIDIA Corporation",
						DeviceID: "1c82", DeviceName: "GP107",
						ClassID: "03", ClassName: "Display controller",
						SubclassID: "00", SubclassName: "VGA compatible controller",
						SubsystemVendorID: "1458", SubsystemID: "3764", SubsystemName: "unknown",
						Revision: "0xa1", Driver: "nvidia",
					},
					"0000:02:00.0": {
						VendorID: "10de", VendorName: "NVIDIA Corporation",
						DeviceID: "1c82", DeviceName: "GP107",
						ClassID: "03", ClassName: "Display controller",
						SubclassID: "00", SubclassName: "VGA compatible controller",
						SubsystemVendorID: "1458", SubsystemID: "3764", SubsystemName: "unknown",
					},
				}}, got)
			},
		},
		{
			name:    "linux: a device's IOMMU group and the bridge it is behind",
			variant: "linux",
			files: map[string]string{
				"/usr/share/hwdata/pci.ids": ids,
				"/sys/devices/pci0000:00/0000:00:01.0/0000:01:00.0/modalias": "pci:v000010DEd00001C82" +
					"sv00001458sd00003764bc03sc00i00\n",
			},
			links: map[string]string{
				dev + "0000:01:00.0": "../../../devices/pci0000:00/0000:00:01.0/0000:01:00.0",
				"/sys/devices/pci0000:00/0000:00:01.0/0000:01:00.0/iommu_group": "../../../../kernel/iommu_groups/7",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*pci.Info)
				s.Require().True(ok)
				s.Require().Contains(info.Devices, "0000:01:00.0")
				d := info.Devices["0000:01:00.0"]
				s.Equal("7", d.IOMMUGroup)
				s.Equal("0000:00:01.0", d.ParentAddress)
			},
		},
		{
			name:    "linux: no /sys/bus/pci gives no fact",
			variant: "linux",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a /sys/bus/pci/devices that can't be read is an error",
			variant: "linux",
			// A file at /sys/bus/pci makes the devices path unreadable.
			files: map[string]string{"/sys/bus/pci": "x"},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /sys/bus/pci/devices: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: an empty /sys/bus/pci/devices gives no devices",
			variant: "linux",
			files:   map[string]string{"/sys/bus/pci/devices/.keep": ""},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&pci.Info{Devices: map[string]pci.Device{}}, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real modalias, revision and driver of each device",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*pci.Info)
				s.Len(info.Devices, 10)
				// No pci.ids is captured, so each name is "unknown".
				s.Equal(pci.Device{
					VendorID:          "1af4",
					VendorName:        "unknown",
					DeviceID:          "1042",
					DeviceName:        "unknown",
					ClassID:           "01",
					ClassName:         "unknown",
					SubclassID:        "80",
					SubclassName:      "unknown",
					SubsystemVendorID: "1af4",
					SubsystemID:       "0042",
					SubsystemName:     "unknown",
					Revision:          "0x01",
					Driver:            "virtio-pci",
				}, info.Devices["0000:00:05.0"])
			},
		},
		{
			name:    "debian-13: the real modalias, revision and driver of each device",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*pci.Info)
				s.Len(info.Devices, 10)
				// No pci.ids is captured, so each name is "unknown".
				s.Equal(pci.Device{
					VendorID:          "1af4",
					VendorName:        "unknown",
					DeviceID:          "1042",
					DeviceName:        "unknown",
					ClassID:           "01",
					ClassName:         "unknown",
					SubclassID:        "80",
					SubclassName:      "unknown",
					SubsystemVendorID: "1af4",
					SubsystemID:       "0042",
					SubsystemName:     "unknown",
					Revision:          "0x01",
					Driver:            "virtio-pci",
				}, info.Devices["0000:00:05.0"])
			},
		},
		{
			name:    "fedora-42: the real modalias, revision and driver of each device",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*pci.Info)
				s.Len(info.Devices, 10)
				// No pci.ids is captured, so each name is "unknown".
				s.Equal(pci.Device{
					VendorID:          "1af4",
					VendorName:        "unknown",
					DeviceID:          "1042",
					DeviceName:        "unknown",
					ClassID:           "01",
					ClassName:         "unknown",
					SubclassID:        "80",
					SubclassName:      "unknown",
					SubsystemVendorID: "1af4",
					SubsystemID:       "0042",
					SubsystemName:     "unknown",
					Revision:          "0x01",
					Driver:            "virtio-pci",
				}, info.Devices["0000:00:05.0"])
			},
		},
		{
			name:    "opensuse-leap-16.0: the real modalias, revision and driver of each device",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*pci.Info)
				s.Len(info.Devices, 10)
				// No pci.ids is captured, so each name is "unknown".
				s.Equal(pci.Device{
					VendorID:          "1af4",
					VendorName:        "unknown",
					DeviceID:          "1042",
					DeviceName:        "unknown",
					ClassID:           "01",
					ClassName:         "unknown",
					SubclassID:        "80",
					SubclassName:      "unknown",
					SubsystemVendorID: "1af4",
					SubsystemID:       "0042",
					SubsystemName:     "unknown",
					Revision:          "0x01",
					Driver:            "virtio-pci",
				}, info.Devices["0000:00:05.0"])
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
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := pci.NewWith(
				source.Sources{
					Family: family.Darwin,
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
				},
			)
			switch tt.variant {
			case "linux":
				c = pci.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     sourcetest.Links(s.T(), sourcetest.FS(s.T(), tt.files), tt.links),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "host":
				c = pci.NewWith(sourcetest.Host(s.T(), tt.host))
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
