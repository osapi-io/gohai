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

// Package cgroup reports the control groups of a Linux host: the cgroup
// version, the controllers that a limit can use, and the version of
// systemd, which manages the groups. On macOS the collector is
// unsupported, because macOS has no cgroups.
package cgroup

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the cgroup facts of the host.
type Info struct {
	Version        string           `json:"version"                   doc:"The cgroup version of the host: v1, v2 or hybrid. A hybrid host has the v1 controllers and an empty v2 hierarchy."`
	Controllers    []string         `json:"controllers"               doc:"The controllers that a limit can use: on v2 those of /sys/fs/cgroup/cgroup.controllers, on v1 and hybrid those that /proc/cgroups gives a v1 hierarchy."`
	SystemdVersion int              `json:"systemd_version,omitempty" doc:"The version of systemd, such as 255, from systemctl --version. It is absent on a host with no systemctl."`
	Pressure       *Pressure        `json:"pressure,omitempty"        doc:"The pressure stall information of the host, from /proc/pressure. It is absent when the kernel has no PSI."`
	Slices         map[string]Slice `json:"slices"                    doc:"The use of each top-level systemd slice, such as system.slice, by its name: its memory, its tasks, its CPU time and its IO on each device."`
	IOCost         []string         `json:"io_cost,omitempty"         doc:"Each device, by its major:minor such as 253:0, on which io.cost of the root is on, from /sys/fs/cgroup/io.cost.qos. With io.cost, the IO weight of a group has an effect with each scheduler. Absent on cgroup v1 and hybrid, and on a kernel with no io.cost."`
}

// Slice is the use of one systemd slice directly under the cgroup root,
// with each group under it. PidsCurrent is the count of its tasks. A value
// that the host does not give, such as the memory of a slice when the
// memory controller is not on, is nil.
type Slice struct {
	MemoryCurrent *uint64           `json:"memory_current,omitempty"`
	MemoryPeak    *uint64           `json:"memory_peak,omitempty"`
	PidsCurrent   *uint64           `json:"pids_current,omitempty"`
	CPUUsageUsec  *uint64           `json:"cpu_usage_usec,omitempty"`
	IO            map[string]IOStat `json:"io,omitempty"`
}

// IOStat is the IO of a slice on one device, by the major:minor of the
// device, such as 253:0: the bytes and the operations that it read,
// wrote and discarded. A kernel before 4.19 has no discard.
type IOStat struct {
	RBytes uint64  `json:"rbytes"`
	WBytes uint64  `json:"wbytes"`
	RIOs   uint64  `json:"rios"`
	WIOs   uint64  `json:"wios"`
	DBytes *uint64 `json:"dbytes,omitempty"`
	DIOs   *uint64 `json:"dios,omitempty"`
}

// Pressure is the pressure stall information (PSI) of the host, for each
// resource. A resource that the kernel does not report is nil.
type Pressure struct {
	CPU    *PressureResource `json:"cpu,omitempty"`
	Memory *PressureResource `json:"memory,omitempty"`
	IO     *PressureResource `json:"io,omitempty"`
}

// PressureResource is the pressure of one resource. Some is the time in
// which at least one task stalled on the resource, and full the time in
// which each task that is not idle stalled. A kernel before 5.13 has no
// full line for the CPU.
type PressureResource struct {
	Some *Stall `json:"some,omitempty"`
	Full *Stall `json:"full,omitempty"`
}

// Stall is one line of a pressure file: the percent of the time that
// tasks stalled in the last 10, 60 and 300 seconds, and the total time of
// the stalls in microseconds.
type Stall struct {
	Avg10  float64 `json:"avg10"`
	Avg60  float64 `json:"avg60"`
	Avg300 float64 `json:"avg300"`
	Total  uint64  `json:"total"`
}

// Key is the cgroup collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"cgroup",
	collector.CategoryLinux,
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
// content, past what it reads on the empty host, which has no cgroups:
// the pressure, the version of systemd, io.cost, and the files of each
// slice.
func contentReads(
	platform string,
) collector.Reads {
	if platform == family.Darwin {
		return collector.Reads{}
	}

	return collector.Reads{
		Files:    []string{"/proc/pressure", root},
		Commands: []string{"systemctl --version"},
	}
}
