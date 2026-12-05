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

// Package shells reports the list of valid login shells installed on the
// host (contents of /etc/shells).
package shells

import (
	"fmt"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// etcShellsPath is the canonical location of the installed-shells list.
// Same path on Linux and macOS, because both follow POSIX convention.
const etcShellsPath = "/etc/shells"

// Info holds the list of valid login shells.
type Info struct {
	Paths []string `json:"paths"`
}

// base holds the fields every OS variant has in common.
type base struct{}

// Name returns "shells".
func (base) Name() string { return "shells" }

// Category returns "system".
func (base) Category() collector.Category { return collector.CategorySystem }

// DefaultEnabled returns true, because shells is on by default.
func (base) DefaultEnabled() bool { return true }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }

// Dependencies returns no dependencies.
func (base) Dependencies() []string { return nil }

// New returns the shells collector variant appropriate to the detected
// host OS.
func New() collector.Collector {
	return NewWith(source.Sources{})
}

// NewWith returns the variant for src's family, reading the host through
// src: its filesystem, its commands and its clock.
func NewWith(
	src source.Sources,
) collector.Collector {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src)
	}

	return wire.Wire(newLinux(), src)
}

// parseShells parses /etc/shells format: one path per line. Skips
// comments (`#...`), blank lines, and non-absolute entries. Format is
// POSIX and identical across Linux and macOS, so this helper is shared.
func parseShells(
	content []byte,
) *Info {
	info := &Info{Paths: []string{}}
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(string(content)) {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "/") {
			continue
		}
		info.Paths = append(info.Paths, line)
	}
	return info
}

// wrapReadError decides whether a read error should soft-miss to an
// empty Info (the file is absent, because distroless/scratch containers
// lack /etc/shells) or propagate as a real failure.
func wrapReadError(
	err error,
) (*Info, error) {
	if collector.Absent(err) {
		return &Info{Paths: []string{}}, nil
	}
	return nil, fmt.Errorf("read %s: %w", etcShellsPath, err)
}
