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

// Package systemdpaths reports standard systemd directory paths by
// running `systemd-path` and parsing its "name: /path" output. Matches
// Ohai's linux/systemd_paths plugin. On Darwin the collector is
// unsupported, because systemd is Linux-only. DefaultEnabled is false.
package systemdpaths

import (
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the systemd path map. Keys are the path names reported
// by `systemd-path` (e.g. "systemd", "systemd-search-system-unit",
// "user-configuration"), values are the absolute directory paths.
type Info struct {
	Paths map[string]string `json:"paths" doc:"A map of systemd path names to absolute directory paths, as systemd-path reports them."`
}

// Key is the systemd_paths collector. A collector that depends on it reads
// its fact with Key.From(prior).
var Key = collector.New(
	"systemd_paths",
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

// parseSystemdPath parses `systemd-path` output. Each line is
// "name: /absolute/path". Matches Ohai's split-on-":" approach.
func parseSystemdPath(
	output string,
) *Info {
	info := &Info{Paths: make(map[string]string)}
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(output) {
		line := strings.TrimRight(rawLine, "\r\n")
		idx := strings.Index(line, ": ")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+2:])
		if key == "" {
			continue
		}
		info.Paths[key] = val
	}
	return info
}
