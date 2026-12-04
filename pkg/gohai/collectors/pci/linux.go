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

package pci

import (
	"context"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pcidev"
)

// linux lists the PCI devices of /sys/bus/pci/devices through FS, and
// names them from the host's pci.ids, which it also reads through FS.
type linux struct {
	base

	FS avfs.VFS
}

// newLinux returns a Linux variant that reads the host's sysfs.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm()}
}

// Collect returns the PCI Info, keyed by address. A host with no
// /sys/bus/pci/devices, such as a container or a machine with no PCI
// bus, gives no fact.
func (l *linux) Collect(
	_ context.Context,
	_ collector.PriorResults,
) (any, error) {
	devices, err := pcidev.List(l.FS, pcidev.LoadDB(l.FS))
	if collector.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	info := &Info{Devices: map[string]Device{}}
	for _, d := range devices {
		entry := Device{
			VendorID:          d.VendorID,
			VendorName:        d.VendorName,
			DeviceID:          d.ProductID,
			DeviceName:        d.ProductName,
			ClassID:           d.ClassID,
			ClassName:         d.ClassName,
			SubclassID:        d.SubclassID,
			SubclassName:      d.SubclassName,
			SubsystemVendorID: d.SubsystemVendorID,
			SubsystemID:       d.SubsystemID,
			SubsystemName:     d.SubsystemName,
			Revision:          d.Revision,
			Driver:            d.Driver,
			IOMMUGroup:        d.IOMMUGroup,
			ParentAddress:     d.ParentAddress,
		}
		if strings.EqualFold(entry.Driver, "unknown") {
			entry.Driver = ""
		}
		info.Devices[d.Address] = entry
	}

	return info, nil
}
