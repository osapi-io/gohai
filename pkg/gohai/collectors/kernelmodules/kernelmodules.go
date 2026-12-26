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

// Package kernelmodules enumerates loaded kernel modules (Linux) / kexts
// (macOS). Split from the kernel collector so kernel identity stays
// cheap. Enumeration shells out to kextstat on macOS (~280ms) and
// walks /sys/module/<name>/version on Linux, neither of which most
// consumers need. Opt in via --collector.kernel_modules when you need
// the list for CVE correlation, EDR audit, or unsigned-module checks.
package kernelmodules

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the loaded-module map.
type Info struct {
	Modules map[string]Module `json:"modules,omitempty" doc:"The loaded kernel modules or kexts."` // loaded kernel modules (Linux: /proc/modules; macOS: kextstat)
}

// Module describes a single loaded kernel module.
type Module struct {
	Size     uint64 `json:"size,omitempty"`     // bytes
	RefCount int    `json:"refcount,omitempty"` // instances currently loaded
	Version  string `json:"version,omitempty"`  // linux: /sys/module/<m>/version; macOS: parens field from kextstat
	Index    int    `json:"index,omitempty"`    // macOS only: kextstat column 1, the load order of the kext
}

// Key is the kernel_modules collector. A collector that depends on it reads
// its fact with Key.From(prior).
var Key = collector.New(
	"kernel_modules",
	collector.CategorySystem,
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
