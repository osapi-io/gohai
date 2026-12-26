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

// Package ipc reports Linux IPC subsystem kernel parameters: semaphore
// limits, message queue limits, and shared memory limits, all read from
// the /proc/sys/kernel/ sysctl tree.
package ipc

import (
	"context"
	"fmt"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// SemLimits holds the kernel semaphore configuration from
// /proc/sys/kernel/sem. The file contains four whitespace-separated
// values on one line: SEMMSL SEMMNS SEMOPM SEMMNI.
type SemLimits struct {
	// SEMMSL is the maximum number of semaphores per semaphore set.
	SEMMSL string `json:"semmsl"`
	// SEMMNS is the maximum number of semaphores system-wide.
	SEMMNS string `json:"semmns"`
	// SEMOPM is the maximum number of operations per semop call.
	SEMOPM string `json:"semopm"`
	// SEMMNI is the maximum number of semaphore sets system-wide.
	SEMMNI string `json:"semmni"`
}

// MsgLimits holds the message queue kernel parameters.
type MsgLimits struct {
	// MSGMNB is the default maximum size in bytes for a message queue,
	// from /proc/sys/kernel/msgmnb.
	MSGMNB string `json:"msgmnb"`
	// MSGMNI is the maximum number of message queue identifiers,
	// from /proc/sys/kernel/msgmni.
	MSGMNI string `json:"msgmni"`
	// MSGMAX is the maximum message size in bytes,
	// from /proc/sys/kernel/msgmax.
	MSGMAX string `json:"msgmax"`
}

// ShmLimits holds the shared memory kernel parameters.
type ShmLimits struct {
	// SHMALL is the total amount of shared memory (in pages or bytes
	// depending on kernel version), from /proc/sys/kernel/shmall.
	SHMALL string `json:"shmall"`
	// SHMMAX is the maximum size of a shared memory segment in bytes,
	// from /proc/sys/kernel/shmmax.
	SHMMAX string `json:"shmmax"`
	// SHMMNI is the maximum number of shared memory segments,
	// from /proc/sys/kernel/shmmni.
	SHMMNI string `json:"shmmni"`
}

// Info holds all Linux IPC subsystem kernel parameters.
type Info struct {
	Sem SemLimits `json:"sem" doc:"The semaphore limits, from /proc/sys/kernel/sem."`
	Msg MsgLimits `json:"msg" doc:"The message queue limits."`
	Shm ShmLimits `json:"shm" doc:"The shared memory limits."`
}

// Key is the ipc collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"ipc",
	collector.CategoryLinux,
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

// sysctlReader reads sysfs/procfs files from fs and keeps the first
// failure of each read, so one Collect can report them all.
type sysctlReader struct {
	fs   avfs.VFS
	errs []error
}

// read returns the trimmed content of path. A missing file is an empty
// string, as not all kernels expose all parameters; any other failure is
// recorded in errs.
func (r *sysctlReader) read(
	path string,
) string {
	b, err := r.fs.ReadFile(path)
	if collector.Absent(err) {
		return ""
	}
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("read %s: %w", path, err))
		return ""
	}
	return strings.TrimSpace(string(b))
}

// parseSem parses the four-value /proc/sys/kernel/sem line into a
// SemLimits struct. Returns a zero-value struct if the content is
// missing or malformed.
func parseSem(
	content string,
) SemLimits {
	fields := strings.Fields(content)
	lim := SemLimits{}
	if len(fields) >= 1 {
		lim.SEMMSL = fields[0]
	}
	if len(fields) >= 2 {
		lim.SEMMNS = fields[1]
	}
	if len(fields) >= 3 {
		lim.SEMOPM = fields[2]
	}
	if len(fields) >= 4 {
		lim.SEMMNI = fields[3]
	}
	return lim
}
