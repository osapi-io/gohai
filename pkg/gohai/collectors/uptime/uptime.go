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

// Package uptime collects system uptime, boot time, and (on Linux)
// aggregate CPU idle time.
package uptime

import (
	"fmt"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds uptime and boot time data.
type Info struct {
	Seconds     uint64 `json:"seconds"`                // seconds since boot
	BootTime    uint64 `json:"boot_time,omitempty"`    // unix timestamp of boot; left out when unknown
	Human       string `json:"human"`                  // human-readable uptime (e.g., "3d 4h 12m 5s")
	IdleSeconds uint64 `json:"idle_seconds,omitempty"` // aggregate CPU idle seconds (Linux only)
	IdleHuman   string `json:"idle_human,omitempty"`   // human-readable idle time (Linux only)
}

type base struct{}

func (base) Name() string                 { return "uptime" }
func (base) Category() collector.Category { return collector.CategorySystem }
func (base) DefaultEnabled() bool         { return true }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }
func (base) Dependencies() []string         { return nil }

// New returns the uptime collector variant for the host OS.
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

// HumanDuration formats a second count as "Xd Yh Zm Ws" (omitting zero
// leading units). Exported for consumers that want to render durations
// consistently with uptime's own output.
func HumanDuration(
	seconds uint64,
) string {
	const (
		minute = 60
		hour   = 60 * minute
		day    = 24 * hour
	)
	d := seconds / day
	h := (seconds % day) / hour
	m := (seconds % hour) / minute
	s := seconds % minute
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh %dm %ds", d, h, m, s)
	case h > 0:
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}
