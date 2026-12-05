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
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the loaded-module map.
type Info struct {
	Modules map[string]Module `json:"modules,omitempty"` // loaded kernel modules (Linux: /proc/modules; macOS: kextstat)
}

// Module describes a single loaded kernel module.
type Module struct {
	Size     uint64 `json:"size,omitempty"`     // bytes
	RefCount int    `json:"refcount,omitempty"` // instances currently loaded
	Version  string `json:"version,omitempty"`  // linux: /sys/module/<m>/version; macOS: parens field from kextstat
	Index    int    `json:"index,omitempty"`    // macOS only: kextstat column 1, the load order of the kext
}

type base struct{}

func (base) Name() string                 { return "kernel_modules" }
func (base) Category() collector.Category { return collector.CategorySystem }
func (base) DefaultEnabled() bool         { return false }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }
func (base) Dependencies() []string         { return nil }

// New returns the kernel_modules variant for the host OS.
func New() collector.Collector {
	return NewWith(source.Sources{})
}

// NewWith returns the variant for src's family, reading the host through
// src: its filesystem, its commands and its clock.
func NewWith(
	src source.Sources,
) collector.Collector {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src)
	}

	return wire.Wire(newLinux(), src)
}
