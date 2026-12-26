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

package gpu_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/gpu"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pcidev"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// On Linux the source of gpu is the PCI device of each card, as
// internal/pcidev reads it from sysfs and names it from pci.ids. On macOS
// it is the JSON of system_profiler SPDisplaysDataType. The fixtures come
// from ubuntu-1 and the Mac hub of the lab, through
// scripts/fixtures/capture.sh. The capture has no pci.ids, so the test gives
// one with example names for the card's IDs.
const pciIDs = "1af4  Example Vendor\n" +
	"\t1050  Example GPU\n" +
	"\t\t1af4 0050  Example Subsystem\n" +
	"C 03  Display controller\n" +
	"\t80  Display controller\n"

// The reasons that more than one key of the source shares.
const (
	pciHasIt   = "the pci collector has it, by the card's address"
	display    = "a display that is attached now, not a part of the card"
	ndrvs      = "SPDisplaysDataType[].spdisplays_ndrvs[]."
	spDisplays = "SPDisplaysDataType[]."
)

// linuxMapped is the field of the fact that maps each key of the PCI
// record of a card.
var linuxMapped = map[string]string{
	"cards[].Address":     "cards[].address",
	"cards[].ProductID":   "cards[].device_id",
	"cards[].ProductName": "cards[].model",
	"cards[].VendorID":    "cards[].vendor_id",
	"cards[].VendorName":  "cards[].vendor",
}

// linuxDropped is each key of the PCI record that the fact drops, and why.
var linuxDropped = map[string]string{
	"cards[].ClassID":           pciHasIt,
	"cards[].ClassName":         pciHasIt,
	"cards[].Driver":            pciHasIt,
	"cards[].IOMMUGroup":        pciHasIt,
	"cards[].ParentAddress":     pciHasIt,
	"cards[].Revision":          pciHasIt,
	"cards[].SubclassID":        pciHasIt,
	"cards[].SubclassName":      pciHasIt,
	"cards[].SubsystemID":       pciHasIt,
	"cards[].SubsystemName":     pciHasIt,
	"cards[].SubsystemVendorID": pciHasIt,
}

// darwinMapped is the field of the fact that maps each key of
// SPDisplaysDataType.
var darwinMapped = map[string]string{
	spDisplays + "_name":                          "cards[].model",
	spDisplays + "spdisplays_vendor":              "cards[].vendor",
	spDisplays + "sppci_bus":                      "cards[].bus",
	spDisplays + "sppci_cores":                    "cards[].cores",
	spDisplays + "sppci_model":                    "cards[].model",
	spDisplays + "spdisplays_mtlgpufamilysupport": "cards[].metal_family",
}

// darwinDropped is each key of SPDisplaysDataType that the fact drops, and
// why.
var darwinDropped = map[string]string{
	spDisplays + "sppci_device_type":            "the kind of the item, spdisplays_gpu for each card",
	ndrvs + "_name":                             display,
	ndrvs + "_spdisplays_display-product-id":    display,
	ndrvs + "_spdisplays_display-serial-number": "the serial of a display: private, and not a part of the card",
	ndrvs + "_spdisplays_display-vendor-id":     display,
	ndrvs + "_spdisplays_display-week":          display,
	ndrvs + "_spdisplays_display-year":          display,
	ndrvs + "_spdisplays_displayID":             display,
	ndrvs + "_spdisplays_pixels":                display,
	ndrvs + "_spdisplays_resolution":            display,
	ndrvs + "spdisplays_main":                   display,
	ndrvs + "spdisplays_mirror":                 display,
	ndrvs + "spdisplays_online":                 display,
	ndrvs + "spdisplays_pixelresolution":        display,
	ndrvs + "spdisplays_resolution":             display,
	ndrvs + "spdisplays_rotation":               display,
}

type UnmappedPublicTestSuite struct {
	suite.Suite
}

func TestUnmappedPublicTestSuite(t *testing.T) {
	suite.Run(t, new(UnmappedPublicTestSuite))
}

func (s *UnmappedPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		host         string
		source       func(fs avfs.VFS) any
		validateFunc func(source []string, got any, err error)
	}{
		{
			name: "ubuntu-24.04 decides each key of the card's PCI device",
			host: "testdata/ubuntu-24.04",
			source: func(fs avfs.VFS) any {
				d, ok := pcidev.Read(fs, pcidev.LoadDB(fs), "0000:00:07.0")
				s.Require().True(ok)

				return map[string]any{"cards": []pcidev.Device{d}}
			},
			validateFunc: func(source []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(source, fact, linuxMapped, linuxDropped))
			},
		},
		{
			name: "macos-26.3 decides each key of SPDisplaysDataType",
			host: "testdata/macos-26.3",
			source: func(avfs.VFS) any {
				out, err := os.ReadFile(
					"testdata/macos-26.3/exec/system_profiler%20SPDisplaysDataType%20-json",
				)
				s.Require().NoError(err)

				return json.RawMessage(out)
			},
			validateFunc: func(source []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(source, fact, darwinMapped, darwinDropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			src := sourcetest.Host(s.T(), tt.host)
			s.Require().NoError(src.FS.MkdirAll("/usr/share/misc", 0o755))
			s.Require().NoError(src.FS.WriteFile("/usr/share/misc/pci.ids", []byte(pciIDs), 0o644))
			source, err := unmapped.Keys(tt.source(src.FS))
			s.Require().NoError(err)
			got, err := gpu.Key.NewWith(src).Collect(context.Background(), nil)
			tt.validateFunc(source, got, err)
		})
	}
}
