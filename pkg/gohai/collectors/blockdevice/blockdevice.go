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

// Package blockdevice reports block device sysfs attributes for each
// device found under /sys/block.
package blockdevice

import (
	"context"
	"fmt"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// BlockDevice holds the sysfs attributes for a single block device.
type BlockDevice struct {
	// Name is the kernel device name (e.g. sda, nvme0n1, vda).
	Name string `json:"name"`
	// Dev is the major:minor of the device, such as 253:0, from
	// /sys/block/<dev>/dev. The cgroup fact names a device by it.
	Dev string `json:"dev,omitempty"`
	// Size is the device capacity in 512-byte sectors as reported by
	// /sys/block/<dev>/size.
	Size string `json:"size,omitempty"`
	// Removable is "0" or "1" from /sys/block/<dev>/removable.
	Removable string `json:"removable,omitempty"`
	// Rotational is "0" or "1" from /sys/block/<dev>/queue/rotational.
	// "0" means SSD/NVMe; "1" means spinning disk.
	Rotational string `json:"rotational,omitempty"`
	// PhysicalBlockSize is the physical sector size in bytes from
	// /sys/block/<dev>/queue/physical_block_size.
	PhysicalBlockSize string `json:"physical_block_size,omitempty"`
	// LogicalBlockSize is the logical sector size in bytes from
	// /sys/block/<dev>/queue/logical_block_size.
	LogicalBlockSize string `json:"logical_block_size,omitempty"`
	// Scheduler is the IO scheduler of the device, the name in brackets
	// of /sys/block/<dev>/queue/scheduler, such as mq-deadline.
	Scheduler string `json:"scheduler,omitempty"`
	// Model is the device model string from /sys/block/<dev>/device/model.
	Model string `json:"model,omitempty"`
	// Vendor is the device vendor string from /sys/block/<dev>/device/vendor.
	Vendor string `json:"vendor,omitempty"`
	// Rev is the firmware revision from /sys/block/<dev>/device/rev.
	Rev string `json:"rev,omitempty"`
	// State is the device state from /sys/block/<dev>/device/state.
	State string `json:"state,omitempty"`
	// Timeout is the SCSI command timeout from /sys/block/<dev>/device/timeout.
	Timeout string `json:"timeout,omitempty"`
	// QueueDepth is the SCSI queue depth from /sys/block/<dev>/device/queue_depth.
	QueueDepth string `json:"queue_depth,omitempty"`
	// FirmwareRev is the alternate firmware revision field from
	// /sys/block/<dev>/device/firmware_rev.
	FirmwareRev string `json:"firmware_rev,omitempty"`
}

// Info holds the list of block devices discovered from /sys/block.
type Info struct {
	Devices []BlockDevice `json:"devices" doc:"The list of block devices under /sys/block."`
}

// Key is the block_device collector. A collector that depends on it reads
// its fact with Key.From(prior).
var Key = collector.New(
	"block_device",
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

// sysReader reads sysfs attribute files and keeps the first error that
// is not an absent file, so a device's attributes read in one place.
type sysReader struct {
	fs  avfs.VFS
	err error
}

// read returns the trimmed contents of the file at path. An absent file
// gives "", as many devices have no model or vendor. Any other failure
// is kept in r.err, and later reads return "".
func (r *sysReader) read(
	path string,
) string {
	if r.err != nil {
		return ""
	}
	b, err := r.fs.ReadFile(path)
	if collector.Absent(err) {
		return ""
	}
	if err != nil {
		r.err = fmt.Errorf("read %s: %w", path, err)
		return ""
	}
	return strings.TrimSpace(string(b))
}

// scheduler is the IO scheduler of a queue/scheduler file: the name in
// brackets of "none [mq-deadline] kyber", or the one name of a queue
// that has no choice of scheduler, "none".
func scheduler(
	s string,
) string {
	if _, rest, ok := strings.Cut(s, "["); ok {
		name, _, _ := strings.Cut(rest, "]")

		return name
	}

	return s
}
