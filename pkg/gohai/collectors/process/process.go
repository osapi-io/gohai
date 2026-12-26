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

// Package process collects a snapshot of running processes.
package process

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds a snapshot of running processes.
type Info struct {
	Count     int       `json:"count"               doc:"The total number of processes."`
	Processes []Process `json:"processes,omitempty" doc:"Each process of the host."`
}

// Process is a single process snapshot entry. Fields that can't be
// read (permission-denied for another user's process, zombie parents,
// etc.) are left empty rather than erroring.
type Process struct {
	PID          int32  `json:"pid"`
	ParentPID    int32  `json:"parent_pid,omitempty"`
	Name         string `json:"name,omitempty"`
	Owner        string `json:"owner,omitempty"`
	CmdLine      string `json:"cmd_line,omitempty"`      // OCSF-style: process.cmd_line
	State        string `json:"state,omitempty"`         // R/S/D/Z/T/I (Linux proc/status)
	CreationTime int64  `json:"creation_time,omitempty"` // unix timestamp (seconds)

	// CPUPercent is the CPU time the process used since it started, as a
	// share of the time since it started. 100 is one full CPU.
	CPUPercent float64 `json:"cpu_percent,omitempty"`
	// MemPercent is RSS as a share of the host's physical memory.
	MemPercent float64 `json:"mem_percent,omitempty"`
	// RSS is the resident set size, in bytes.
	RSS int64 `json:"rss,omitempty"`
	// CPUSeconds is the user and system CPU time the process used. The
	// difference between two samples, over the time between them, is the
	// CPU share in that time.
	CPUSeconds float64 `json:"cpu_seconds,omitempty"`
	// TTY is the controlling terminal, such as "pts/0" or "ttys000". It is
	// empty for a process with no terminal.
	TTY string `json:"tty,omitempty"`
	// Threads is the thread count. Linux only.
	Threads int `json:"threads,omitempty"`
	// OpenFiles is the count of open file descriptors. Linux only, and
	// only for a process whose /proc/<pid>/fd the run may list.
	OpenFiles int `json:"open_files,omitempty"`
}

// reader is a variant of the collector, which also reads one process.
type reader interface {
	// Collect reads each process.
	Collect(ctx context.Context, prior collector.FactReader) (*Info, error)

	// Read is the one process pid, through the same sources as Collect,
	// without reading the others. It is an error when there is no such
	// process.
	Read(ctx context.Context, pid int32) (*Process, error)
}

// Key is the process collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"process",
	collector.CategoryMisc,
	collect,
	collector.ContentReads(contentReads),
	// It is opt-in: process enumeration scales with process count and isn't
	// useful on every invocation. Opt in via --collector.process or
	// WithEnabled("process").
	collector.OptIn(),
	collector.Privileged(
		"the fd directory of a process of another user",
		"open_files is empty for each process of another user",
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
	return variant(src).Collect(ctx, prior)
}

// Read is the one process pid on the host of src, read as the collector
// reads each process, without reading the others. It is an error when
// there is no such process. A zero field of src is the real host's.
func Read(
	ctx context.Context,
	src source.Sources,
	pid int32,
) (*Process, error) {
	return variant(src).Read(ctx, pid)
}

// variant is the variant for src's family, reading the host through src.
func variant(
	src source.Sources,
) reader {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src)
	}

	return wire.Wire(newLinux(), src)
}

// states are the words for a process state letter, as gopsutil names
// them: R is running, S is sleep, and so on. D (Linux) and U (macOS) are
// both an uninterruptible wait.
var states = map[byte]string{
	'R': "running", 'S': "sleep", 'I': "idle", 'D': "blocked", 'U': "blocked",
	'T': "stop", 't': "stop", 'W': "wait", 'Z': "zombie", 'L': "lock",
}

// state is the word for the first letter of s, which is not empty, or ""
// for a letter that has none.
func state(
	s string,
) string {
	return states[s[0]]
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
