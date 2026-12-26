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

// Package rootgroup reports the primary group name for the root user.
package rootgroup

import (
	"context"
	"fmt"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the root group data.
type Info struct {
	Name string `json:"name" doc:"The name of the primary group of root, for example root or wheel."` // name of root's primary group: usually "root" on Linux and "wheel" on macOS/BSD
}

// Key is the root_group collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"root_group",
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

// resolveRootGroup is the name of root's primary group: the gid of root
// in /etc/passwd, and the name of that gid in /etc/group. Ohai asks
// Etc.getgrgid(Etc.getpwnam("root").gid), which reads the same files on
// linux, and on macOS finds root and wheel there too.
func resolveRootGroup(
	fs avfs.VFS,
) (*Info, error) {
	gid, err := field(fs, "/etc/passwd", 0, "root", 3)
	if err != nil {
		return nil, fmt.Errorf("lookup user root: %w", err)
	}
	name, err := field(fs, "/etc/group", 2, gid, 0)
	if err != nil {
		return nil, fmt.Errorf("lookup gid %s: %w", gid, err)
	}

	return &Info{Name: name}, nil
}

// field is field want of the first line of the colon-separated file path
// whose field key is value.
func field(
	fs avfs.VFS,
	path string,
	key int,
	value string,
	want int,
) (string, error) {
	b, err := fs.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(line, ":")
		if len(f) > max(key, want) && f[key] == value {
			return f[want], nil
		}
	}

	return "", fmt.Errorf("%s has no %q", path, value)
}

// contentReads are what the collector reads on a host with content, past
// what it reads on the empty host, on Linux and on macOS: /etc/group for
// the name of the group with GID 0.
func contentReads(
	string,
) collector.Reads {
	return collector.Reads{Files: []string{"/etc/group"}}
}
