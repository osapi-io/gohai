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
	"context"
	"fmt"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds uptime and boot time data.
type Info struct {
	Seconds     uint64 `json:"seconds"                doc:"The seconds since boot."`                                    // seconds since boot
	BootTime    uint64 `json:"boot_time,omitempty"    doc:"The Unix timestamp of boot. Left out when it is not known."` // unix timestamp of boot; left out when unknown
	Human       string `json:"human"                  doc:"The uptime as text for a person, for example 3d 4h 12m 5s."` // human-readable uptime (e.g., "3d 4h 12m 5s")
	IdleSeconds uint64 `json:"idle_seconds,omitempty" doc:"The total CPU idle seconds of all cores (Linux only)."`      // aggregate CPU idle seconds (Linux only)
	IdleHuman   string `json:"idle_human,omitempty"   doc:"The idle time as text for a person (Linux only)."`           // human-readable idle time (Linux only)
}

// Key is the uptime collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"uptime",
	collector.CategorySystem,
	collect,
	collector.ContentReads(contentReads),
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
