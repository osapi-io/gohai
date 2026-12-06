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
	"fmt"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// mountLineRE is a line of macOS mount: "/dev/disk3s1s1 on / (apfs,
// sealed, local)". The device and the mountpoint can hold spaces.
var mountLineRE = pattern.New(`^(.*) on (.*) \(([^,)]+)(?:, ([^)]*))?\)$`)

// darwin collects mounted filesystems on macOS: the mount table from
// mount, and the sizes and inodes from df -ki.
type darwin struct {
	base

	Exec source.Runner
}

// newDarwin returns a Darwin variant that runs the host's mount and df.
func newDarwin() *darwin {
	return &darwin{Exec: source.Commands()}
}

// Collect returns filesystem Info. mount and df give every value. A df
// that fails or does not answer for a mount leaves that mount without
// sizes and inodes, and keeps the error, so the status is partial.
func (d *darwin) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	out, err := d.Exec.Execute(ctx, "mount")
	if err != nil {
		return nil, fmt.Errorf("mount: %w", err)
	}
	mounts := []Mount{}
	for _, line := range strings.Split(string(out), "\n") {
		m := mountLineRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		mount := Mount{Device: m[1], Mountpoint: m[2], Type: m[3]}
		if m[4] != "" {
			mount.Opts = strings.Split(m[4], ", ")
		}
		mounts = append(mounts, mount)
	}
	rows, err := df(ctx, d.Exec, mounts, 7, "-ki")
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	for i := range mounts {
		if r, ok := rows[mounts[i].Mountpoint]; ok {
			usage(&mounts[i], r[0], r[1], r[2])
			inodes(&mounts[i], r[4], r[5])
		}
	}

	return &Info{Mounts: mounts}, err
}
