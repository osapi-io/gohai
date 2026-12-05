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

package dmi_test

import (
	"context"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type DMIPublicTestSuite struct {
	suite.Suite
}

func TestDMIPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DMIPublicTestSuite))
}

func (s *DMIPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*dmi.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*dmi.darwin", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(dmi.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := dmi.NewWith(source.Sources{Family: tt.detect})
			s.Equal("dmi", c.Name())
			s.Equal("hardware", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.False(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Nil(c.Dependencies())

			tt.validateFunc(c)
		})
	}
}

func (s *DMIPublicTestSuite) TestCollect() {
	dmiFiles := map[string]string{
		"/sys/class/dmi/id/bios_vendor":       "LENOVO\n",
		"/sys/class/dmi/id/bios_version":      "N2VET36W\n",
		"/sys/class/dmi/id/bios_date":         "01/01/2024\n",
		"/sys/class/dmi/id/board_vendor":      "LENOVO\n",
		"/sys/class/dmi/id/board_name":        "21DC\n",
		"/sys/class/dmi/id/board_version":     "SDK0\n",
		"/sys/class/dmi/id/board_serial":      "L1HF\n",
		"/sys/class/dmi/id/board_asset_tag":   "Not Available\n",
		"/sys/class/dmi/id/chassis_vendor":    "LENOVO\n",
		"/sys/class/dmi/id/chassis_type":      "10\n",
		"/sys/class/dmi/id/chassis_version":   "None\n",
		"/sys/class/dmi/id/chassis_serial":    "PF3X\n",
		"/sys/class/dmi/id/chassis_asset_tag": "No Asset\n",
		"/sys/class/dmi/id/sys_vendor":        "LENOVO\n",
		"/sys/class/dmi/id/product_name":      "21DC0040US\n",
		"/sys/class/dmi/id/product_family":    "ThinkPad X1\n",
		"/sys/class/dmi/id/product_version":   "ThinkPad X1 Carbon Gen 10\n",
		"/sys/class/dmi/id/product_uuid":      "4c4c4544-0042\n",
		"/sys/class/dmi/id/product_sku":       "LENOVO_MT_21DC\n",
	}
	// The four lab VMs are the same Apple Virtualization guest, so their
	// sysfs DMI strings are the same. The guest has no board_* file, so
	// each Baseboard field is unknown, and an empty file stays empty.
	appleVM := &dmi.Info{
		BIOS: &dmi.BIOS{
			Manufacturer: "Apple Inc.",
			Ver:          "2094.80.5.0.0",
			Date:         "01/16/2026",
		},
		Baseboard: &dmi.Baseboard{
			Vendor:       "unknown",
			Product:      "unknown",
			Version:      "unknown",
			SerialNumber: "unknown",
			AssetTag:     "unknown",
		},
		Chassis: &dmi.Chassis{
			Vendor:          "Apple Inc.",
			Type:            "3",
			TypeDescription: "Desktop",
			Version:         "1",
			SerialNumber:    "redacted1",
			AssetTag:        "",
		},
		Product: &dmi.Product{
			VendorName:   "Apple Inc.",
			Name:         "Apple Virtualization Generic Platform",
			Family:       "",
			Version:      "1",
			SerialNumber: "redacted1",
			UUID:         "00000000-0000-4000-8000-000000000001",
			SKU:          "",
		},
	}
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		files        map[string]string
		fail         []string // paths whose read fails, as for a file the host cannot read
		denied       []string // paths whose read is refused, as for a root-only file
		validateFunc func(any, error)
	}{
		{
			name:    "linux: each DMI string; a root-only one is unknown",
			variant: "linux",
			files:   dmiFiles,
			denied:  []string{"/sys/class/dmi/id/product_serial"},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dmi.Info{
					BIOS: &dmi.BIOS{Manufacturer: "LENOVO", Ver: "N2VET36W", Date: "01/01/2024"},
					Baseboard: &dmi.Baseboard{
						Vendor: "LENOVO", Product: "21DC", Version: "SDK0",
						SerialNumber: "L1HF", AssetTag: "Not Available",
					},
					Chassis: &dmi.Chassis{
						Vendor: "LENOVO", Type: "10", TypeDescription: "Notebook",
						Version: "None", SerialNumber: "PF3X", AssetTag: "No Asset",
					},
					Product: &dmi.Product{
						VendorName: "LENOVO", Name: "21DC0040US", Family: "ThinkPad X1",
						Version: "ThinkPad X1 Carbon Gen 10", SerialNumber: "unknown",
						UUID: "4c4c4544-0042", SKU: "LENOVO_MT_21DC",
					},
				}, got)
			},
		},
		{
			name:    "linux: a device tree board with U-Boot",
			variant: "linux",
			files: map[string]string{
				"/sys/firmware/devicetree/base/model":                 "Raspberry Pi 4 Model B Rev 1.4\x00",
				"/sys/firmware/devicetree/base/serial-number":         "10000000abcd\x00",
				"/sys/firmware/devicetree/base/compatible":            "raspberrypi,4-model-b\x00brcm,bcm2711\x00",
				"/sys/firmware/devicetree/base/chassis-type":          "embedded\x00",
				"/sys/firmware/devicetree/base/chosen/u-boot,version": "U-Boot 2024.01\x00",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dmi.Info{
					BIOS: &dmi.BIOS{Manufacturer: "U-Boot", Ver: "U-Boot 2024.01", Date: "unknown"},
					Baseboard: &dmi.Baseboard{
						Vendor: "raspberrypi", Product: "Raspberry Pi 4 Model B Rev 1.4",
						Version: "unknown", SerialNumber: "10000000abcd", AssetTag: "unknown",
					},
					Chassis: &dmi.Chassis{
						Vendor: "raspberrypi", Type: "34", TypeDescription: "Embedded PC",
						Version: "Raspberry Pi 4 Model B Rev 1.4", SerialNumber: "10000000abcd",
						AssetTag: "unknown",
					},
					Product: &dmi.Product{
						VendorName: "raspberrypi", Name: "Raspberry Pi 4 Model B Rev 1.4",
						Family: "unknown", Version: "unknown", SerialNumber: "10000000abcd",
						UUID: "unknown", SKU: "unknown",
					},
				}, got)
			},
		},
		{
			name:    "linux: a device tree with nothing but its directory",
			variant: "linux",
			files:   map[string]string{"/sys/firmware/devicetree/base/.keep": ""},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dmi.Info{
					BIOS: &dmi.BIOS{Manufacturer: "unknown", Ver: "unknown", Date: "unknown"},
					Baseboard: &dmi.Baseboard{
						Vendor: "unknown", Product: "unknown", Version: "unknown",
						SerialNumber: "unknown", AssetTag: "unknown",
					},
					Chassis: &dmi.Chassis{
						Vendor: "unknown", Type: "unknown", TypeDescription: "unknown",
						Version: "unknown", SerialNumber: "unknown", AssetTag: "unknown",
					},
					Product: &dmi.Product{
						VendorName:   "unknown",
						Name:         "unknown",
						Family:       "unknown",
						Version:      "unknown",
						SerialNumber: "unknown",
						UUID:         "unknown",
						SKU:          "unknown",
					},
				}, got)
			},
		},
		{
			name:    "linux: a DMI string that cannot be read is an error",
			variant: "linux",
			files:   dmiFiles,
			fail:    []string{"/sys/class/dmi/id/product_serial"},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /sys/class/dmi/id/product_serial: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a device tree property that cannot be read is an error",
			variant: "linux",
			files:   map[string]string{"/sys/firmware/devicetree/base/serial-number": "1\x00"},
			fail:    []string{"/sys/firmware/devicetree/base/model"},
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read /sys/firmware/devicetree/base/model: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: no DMI source gives no fact",
			variant: "darwin",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real sysfs DMI strings",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(appleVM, got)
			},
		},
		{
			name:    "debian-13: the real sysfs DMI strings",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(appleVM, got)
			},
		},
		{
			name:    "fedora-42: the real sysfs DMI strings",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(appleVM, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real sysfs DMI strings",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(appleVM, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := dmi.NewWith(
				source.Sources{
					Family: family.Darwin,
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
				},
			)
			switch tt.variant {
			case "host":
				c = dmi.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				vfs := sourcetest.FailRead(s.T(), sourcetest.FS(s.T(), tt.files), tt.fail...)
				c = dmi.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     sourcetest.ReadError(vfs, fs.ErrPermission, tt.denied...),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
