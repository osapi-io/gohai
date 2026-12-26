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

// Package gpu reports graphics / compute cards present on the host.
// On Linux the collector walks /sys/class/drm and resolves
// vendor/product names through pkg/gohai/internal/pcidev and its bundled pci.ids
// database. macOS has no
// DRM equivalent so the darwin variant parses
// `system_profiler SPDisplaysDataType -json`, which covers integrated
// Apple Silicon GPUs (reporting `cores`) and any discrete card.
//
// Ohai has no corresponding plugin. This collector is native to gohai
// and maps its data directly onto the typed Info below. Since there's
// no OCSF or OpenTelemetry schema for GPU devices either, field names
// follow Go-idiomatic snake_case with fields chosen to cover both
// linux PCI data and darwin's system_profiler shape.
package gpu

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info is the top-level GPU view. Empty `cards` is the normal result
// on headless servers, VMs without a virtual display, or containers
// that don't expose /sys/class/drm.
type Info struct {
	Cards []Card `json:"cards,omitempty" doc:"Each GPU of the host."`
}

// Card is a single GPU / graphics device. Fields are populated
// when the platform has them: Linux fills PCI metadata; macOS fills Model /
// Vendor / Cores / Bus from system_profiler. A field left empty
// simply means that signal isn't available for that backend.
type Card struct {
	Vendor      string `json:"vendor,omitempty"`       // "Apple", "NVIDIA Corporation", "Advanced Micro Devices, Inc."
	Model       string `json:"model,omitempty"`        // "Apple M1 Pro", "GP107 [GeForce GTX 1050 Ti]"
	Address     string `json:"address,omitempty"`      // linux: PCI address "0000:03:00.0". Darwin: sppci_bus descriptor.
	VendorID    string `json:"vendor_id,omitempty"`    // linux PCI vendor hex ("10de"). Darwin: not populated.
	DeviceID    string `json:"device_id,omitempty"`    // linux PCI device hex ("1c82"). Darwin: not populated.
	Cores       int    `json:"cores,omitempty"`        // darwin sppci_cores (integrated Apple GPUs). Linux: 0.
	Bus         string `json:"bus,omitempty"`          // darwin: "builtin" / "pcie". Linux: not populated.
	MetalFamily string `json:"metal_family,omitempty"` // darwin: the Metal family it supports ("metal4"). Linux: not populated.
}

// Key is the gpu collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"gpu",
	collector.CategoryHardware,
	collect,
	collector.ContentReads(contentReads),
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

// contentReads are the reads of the variant for platform on a host with
// content, past what it reads on the empty host.
func contentReads(
	platform string,
) collector.Reads {
	if platform == family.Darwin {
		return collector.Reads{}
	}

	return linuxContentReads()
}
