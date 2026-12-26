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

// Package dmi reports SMBIOS / DMI data: BIOS, baseboard, chassis,
// and product identity. Consumers use this to detect virtualization
// vendors (cloud collectors check product.name for "Google Compute
// Engine", "Amazon EC2", etc.), inventory hardware, and drive
// compliance tooling. On Linux the data comes from
// /sys/class/dmi/id/* through the collector's FS (no root needed). macOS has no SMBIOS
// equivalent, so the collector returns no fact there and its status is
// absent. The macOS `hardware` collector covers that ground.
package dmi

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info is the DMI view consumers want. On Linux each section is always
// set, and a field that the host does not expose reads "unknown". Only
// macOS, which has no SMBIOS equivalent, gives nil sections.
type Info struct {
	BIOS      *BIOS      `json:"bios,omitempty"      doc:"The firmware identity."`
	Baseboard *Baseboard `json:"baseboard,omitempty" doc:"The motherboard identity."`
	Chassis   *Chassis   `json:"chassis,omitempty"   doc:"The enclosure identity."`
	Product   *Product   `json:"product,omitempty"   doc:"The system identity."`
}

// BIOS is the firmware identity (DMI type 0).
type BIOS struct {
	Manufacturer string `json:"manufacturer,omitempty"`
	Ver          string `json:"ver,omitempty"`
	Date         string `json:"date,omitempty"`
}

// Baseboard is the motherboard identity (DMI type 2).
type Baseboard struct {
	Vendor       string `json:"vendor,omitempty"`
	Product      string `json:"product,omitempty"`
	Version      string `json:"version,omitempty"`
	SerialNumber string `json:"serial_number,omitempty"`
	AssetTag     string `json:"asset_tag,omitempty"`
}

// Chassis is the enclosure identity (DMI type 3).
type Chassis struct {
	Vendor          string `json:"vendor,omitempty"`
	Type            string `json:"type,omitempty"`
	TypeDescription string `json:"type_description,omitempty"`
	Version         string `json:"version,omitempty"`
	SerialNumber    string `json:"serial_number,omitempty"`
	AssetTag        string `json:"asset_tag,omitempty"`
}

// Product is the system identity (DMI type 1). Product.Name is the
// primary signal that cloud collectors key off: "Google Compute Engine",
// "Amazon EC2", "DigitalOcean Droplet", etc.
type Product struct {
	VendorName   string `json:"vendor_name,omitempty"`
	Name         string `json:"name,omitempty"`
	Family       string `json:"family,omitempty"`
	Version      string `json:"version,omitempty"`
	SerialNumber string `json:"serial_number,omitempty"`
	UUID         string `json:"uuid,omitempty"`
	SKU          string `json:"sku,omitempty"`
}

// Key is the dmi collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"dmi",
	collector.CategoryHardware,
	collect,
	// It is opt-in. Cloud collectors declare it as a dependency, so a cloud
	// collector pulls dmi in; a caller who wants the hardware identity
	// enables it directly.
	collector.OptIn(),
	collector.Privileged(
		"the serial numbers and the product UUID under /sys/class/dmi/id, which only root can read on Linux",
		"those fields read \"unknown\"",
		collector.StatusOK,
	),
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
