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

package uptime

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

const (
	// procUptimePath has two fields: the seconds since boot, and the idle
	// seconds summed over the CPUs.
	procUptimePath = "/proc/uptime"
	// procStatPath has btime, the boot time as a unix timestamp.
	procStatPath = "/proc/stat"
)

// linux collects uptime and idle time from /proc/uptime, and the boot time
// from /proc/stat.
type linux struct {
	base

	FS avfs.VFS
}

// ContentReads are what l reads on a host with content, past what it reads
// on the empty host: /proc/stat for the time of the boot.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{
		Files: []string{
			"/proc/stat",
		},
	}
}

// newLinux returns a Linux variant that reads the host's filesystem.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm()}
}

// Collect returns uptime facts.
func (l *linux) Collect(
	_ context.Context,
	_ collector.PriorResults,
) (any, error) {
	b, err := l.FS.ReadFile(procUptimePath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", procUptimePath, err)
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return nil, fmt.Errorf("%s is empty", procUptimePath)
	}
	up, err := strconv.ParseFloat(fields[0], 64)
	// NaN and +Inf parse as floats, and their uint64 conversion is not
	// defined, so they are refused with a negative value.
	if err != nil || up < 0 || math.IsNaN(up) || math.IsInf(up, 0) {
		return nil, fmt.Errorf(
			"%s: uptime %q is not a number of seconds",
			procUptimePath,
			fields[0],
		)
	}
	out := &Info{Seconds: uint64(up), Human: HumanDuration(uint64(up))}
	if len(fields) > 1 {
		if idle, err := strconv.ParseFloat(fields[1], 64); err == nil && idle >= 0 &&
			!math.IsNaN(idle) && !math.IsInf(idle, 0) {
			out.IdleSeconds = uint64(idle)
			out.IdleHuman = HumanDuration(out.IdleSeconds)
		}
	}
	// The uptime is good, so a boot time that does not read leaves
	// boot_time out and the result is partial.
	out.BootTime, err = readBootTime(l.FS)

	return out, err
}

// readBootTime is the btime line of /proc/stat. It is 0 with no error
// when /proc/stat is not there or has no btime line, as in some
// containers, and 0 with the error when /proc/stat does not read or its
// btime is not a number.
func readBootTime(
	fs avfs.VFS,
) (uint64, error) {
	b, err := fs.ReadFile(procStatPath)
	if collector.Absent(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", procStatPath, err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "btime "); ok {
			n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%s: btime: %w", procStatPath, err)
			}

			return n, nil
		}
	}

	return 0, nil
}
