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

package filesystem

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// linux collects filesystem data on Linux. /proc/mounts, read through
// FS, is the mount table; df gives the capacity and
// inodes of each mount. When `lsblk` is
// on PATH we layer UUID / label / partition-UUID / partition-label per
// mount and surface block devices with a filesystem but no mountpoint
// as `Info.Unmounted`. For btrfs mounts we additionally read
// /sys/fs/btrfs/<uuid>/allocation/* via the injected avfs.VFS for
// allocation totals + RAID profile per Ohai parity.
type linux struct {
	base

	FS   avfs.VFS
	Exec source.Runner
}

// ContentReads are what l reads on a host with content, past what it reads
// on the empty host: the btrfs space in sysfs, df for the size and the
// inodes of each mount, lsblk for the block devices, and zfs for the
// datasets.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{
		Files: []string{
			"/sys/fs/btrfs",
		},
		Commands: []string{
			"df -aiP",
			"df -akP",
			"lsblk -J -p -o NAME,UUID,LABEL,FSTYPE,MOUNTPOINT,PARTUUID,PARTLABEL",
			"zfs get -p -H -t filesystem,volume all",
		},
	}
}

// newLinux returns a Linux variant wired to production dependencies:
// the real OS filesystem for sysfs reads (btrfs allocation), and a
// real `os/exec` wrapper for `df`, `lsblk` and `zfs`.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm(), Exec: source.Commands()}
}

// Collect returns filesystem Info. A df that fails or does not answer for
// a mount, such as one under a directory that the user of gohai cannot
// search, leaves that mount without sizes and inodes, and keeps the error,
// so the status is partial. The lsblk and zfs enrichments are best-effort:
// an lsblk that fails (as in a container without /sys/dev/block) and a zfs
// that refuses a caller who is not root leave those fields empty, and
// docs/collectors/filesystem.md says which. A cancelled or expired
// context is an error, so a stopped collection never looks complete.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	mounts, err := l.mounts()
	if err != nil {
		return nil, err
	}
	// -a: without it, df leaves out some real filesystems, such as udev
	// on /dev. A pseudo filesystem prints "-" and stays without sizes.
	sizeRows, sizeErr := df(ctx, l.Exec, mounts, 4, "-akP")
	inodeRows, inodeErr := df(ctx, l.Exec, mounts, 4, "-aiP")
	for i := range mounts {
		if r, ok := sizeRows[mounts[i].Mountpoint]; ok {
			usage(&mounts[i], r[0], r[1], r[2])
		}
		if r, ok := inodeRows[mounts[i].Mountpoint]; ok {
			inodes(&mounts[i], r[1], r[2])
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info := &Info{Mounts: mounts}
	errs := []error{sizeErr, inodeErr}
	// lsblk enrichment is best-effort, and a failure is not fatal.
	out, err := l.Exec.Execute(ctx,
		"lsblk", "-J", "-p", "-o", "NAME,UUID,LABEL,FSTYPE,MOUNTPOINT,PARTUUID,PARTLABEL")
	if err == nil {
		if entries, err := parseLsblk(out); err == nil {
			merged, unmounted := mergeLsblkIntoMounts(info.Mounts, entries)
			info.Mounts = merged
			info.Unmounted = unmounted
		}
	}

	// ZFS enumeration is independent of lsblk, and only runs when the
	// `zfs` binary is on PATH. Any exec failure (binary missing,
	// permission denied, module not loaded) silently skips this
	// section, so non-ZFS hosts return zero ZFS datasets with no error.
	if out, err := l.Exec.Execute(
		ctx,
		"zfs",
		"get",
		"-p",
		"-H",
		"-t",
		"filesystem,volume",
		"all",
	); err == nil {
		info.ZFSDatasets = parseZFSGetAll(out)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Btrfs allocation enrichment: only mounts identified as btrfs
	// AND carrying a UUID (lsblk-derived) are eligible. Pure sysfs
	// reads via FS; missing /sys/fs/btrfs paths skip cleanly.
	// A counter that cannot be read or parsed keeps the facts with the
	// error, so the status is partial.
	for i := range info.Mounts {
		m := &info.Mounts[i]
		if m.Type == "btrfs" && m.UUID != "" {
			btrfs, err := readBtrfsInfo(l.FS, m.UUID)
			if err != nil {
				errs = append(errs, fmt.Errorf("btrfs %s: %w", m.UUID, err))
			}
			m.Btrfs = btrfs
		}
	}
	return info, errors.Join(errs...)
}

// procMounts is the kernel's mount table.
const procMounts = "/proc/mounts"

// mounts is each mount of /proc/mounts, without its sizes.
func (l *linux) mounts() ([]Mount, error) {
	b, err := l.FS.ReadFile(procMounts)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", procMounts, err)
	}
	mounts := []Mount{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		m := Mount{
			Device: unescapeMount(f[0]), Mountpoint: unescapeMount(f[1]),
			Type: f[2], Opts: strings.Split(f[3], ","),
		}
		mounts = append(mounts, m)
	}

	return mounts, nil
}

// unescapeMount undoes the octal escapes of /proc/mounts: \040 for a
// space, \011 for a tab, \012 for a newline and \134 for a backslash.
func unescapeMount(
	s string,
) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}
