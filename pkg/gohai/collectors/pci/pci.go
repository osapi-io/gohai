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

// Package pci enumerates PCI devices attached to the host. On Linux
// the collector walks /sys/bus/pci/devices and resolves
// vendor/product/class names through pkg/gohai/internal/pcidev and its bundled
// pci.ids database, with no
// shell-out to `lspci` required. macOS has no sysfs PCI tree and
// returns an empty Info.
//
// Mirrors Ohai's linux/lspci.rb output shape (map keyed by PCI address)
// but sources the data from sysfs instead of shelling to `lspci`.
package pci

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the enumerated PCI devices keyed by address.
type Info struct {
	Devices map[string]Device `json:"devices" doc:"The PCI devices, with the address as the key."`
}

// Device is one PCI device entry. Matches the shape Ohai's
// linux/lspci.rb emits under node['pci'][<address>].
type Device struct {
	VendorID          string `json:"vendor_id,omitempty"`
	VendorName        string `json:"vendor_name,omitempty"`
	DeviceID          string `json:"device_id,omitempty"`
	DeviceName        string `json:"device_name,omitempty"`
	ClassID           string `json:"class_id,omitempty"`
	ClassName         string `json:"class_name,omitempty"`
	SubclassID        string `json:"subclass_id,omitempty"`
	SubclassName      string `json:"subclass_name,omitempty"`
	SubsystemVendorID string `json:"svendor_id,omitempty"`
	SubsystemID       string `json:"sdevice_id,omitempty"`
	SubsystemName     string `json:"sdevice_name,omitempty"`
	Revision          string `json:"revision,omitempty"`
	Driver            string `json:"driver,omitempty"`
	IOMMUGroup        string `json:"iommu_group,omitempty"`
	ParentAddress     string `json:"parent_address,omitempty"`
}

// Key is the pci collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"pci",
	collector.CategoryHardware,
	collect,
	collector.OptIn(),
	collector.Unprivileged(),
)

// collect reads the fact with the variant for the family of src, which reads
// the host through src: its filesystem, its commands and its clock.
func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src).Collect(ctx, prior)
	}

	return wire.Wire(newLinux(), src).Collect(ctx, prior)
}
