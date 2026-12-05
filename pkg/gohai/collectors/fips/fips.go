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

// Package fips reports whether the kernel is running in FIPS mode
// (FIPS 140-2 / 140-3).
package fips

import (
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds FIPS mode state.
type Info struct {
	Kernel Kernel  `json:"kernel"`
	Policy *Policy `json:"policy,omitempty"`
}

// Kernel holds the kernel-level FIPS flag from
// /proc/sys/crypto/fips_enabled. True means the kernel booted with
// fips=1. This is the 140-2-era signal Ohai reads indirectly via
// OpenSSL.fips_mode.
type Kernel struct {
	Enabled bool `json:"enabled"`
}

// Policy holds the user-space crypto policy state, present on hosts
// with /etc/crypto-policies/config (RHEL 8+, Fedora 30+, CentOS Stream,
// Amazon Linux 2023). FIPS 140-3 systems can toggle this post-boot
// without flipping the kernel flag, so kernel.enabled alone can
// misreport the effective crypto posture.
type Policy struct {
	Name          string `json:"name"`           // e.g. "FIPS", "FIPS:OSPP", "DEFAULT"
	FIPSEffective bool   `json:"fips_effective"` // true if Name starts with "FIPS"
}

type base struct{}

func (base) Name() string                 { return "fips" }
func (base) Category() collector.Category { return collector.CategorySystem }
func (base) DefaultEnabled() bool         { return true }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }
func (base) Dependencies() []string         { return nil }

// New returns the fips variant for the host OS. Only Linux reports
// FIPS mode, as Ohai does: it only provides the plugin on :linux
// and :windows. macOS has no kernel-level FIPS toggle equivalent.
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
