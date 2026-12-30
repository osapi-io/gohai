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

package services

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// linux collects the systemd service, socket and timer units of Linux hosts by
// running `systemctl list-units --type=service,socket,timer --all --no-pager
// --plain` for each unit's state and description, `systemctl
// list-unit-files` for whether it is enabled, and `systemctl show` for the
// description of each unit that systemd has not loaded.
type linux struct {
	// FS tells a host with systemd from one without: systemd makes
	// /run/systemd/system when it boots.
	FS   avfs.VFS
	Exec source.Runner
}

// linuxContentReads are what l reads on a host with content, past what it reads
// on the empty host: systemctl, when systemd runs the host: the units, the
// unit files, and the description of each unit that is not loaded.
func linuxContentReads() collector.Reads {
	return collector.Reads{
		Commands: []string{
			"systemctl list-unit-files --type=service,socket,timer --no-legend --no-pager",
			"systemctl list-units --type=service,socket,timer --all --no-pager --plain",
			"systemctl show --property=Id,Description,Result --no-pager -- <unit>...",
		},
	}
}

// newLinux returns a Linux variant wired to the production Executor.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm(), Exec: source.Commands()}
}

// systemdRun is the directory systemd makes when it is the init system.
const systemdRun = "/run/systemd/system"

// Collect runs systemctl and parses its output. A host that systemd did not
// boot, such as a container, has no services and no error. On a host that
// systemd booted, a systemctl that fails is an error.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.FactReader,
) (*Info, error) {
	if _, err := l.FS.Stat(systemdRun); err != nil {
		return &Info{Services: []Service{}}, nil
	}
	out, err := l.Exec.Execute(
		ctx,
		"systemctl",
		"list-units",
		"--type=service,socket,timer",
		"--all",
		"--no-pager",
		"--plain",
	)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return &Info{Services: []Service{}}, nil
		}
		return nil, fmt.Errorf("systemctl list-units: %w", err)
	}
	// Enabled is the unit-file state, not whether the unit runs now.
	files, err := l.Exec.Execute(
		ctx,
		"systemctl",
		"list-unit-files",
		"--type=service,socket,timer",
		"--no-legend",
		"--no-pager",
	)
	if err != nil {
		// The loaded services are good. Without the unit-file states each
		// reads as not enabled, so the result is partial.
		return parseSystemctlOutput(string(out), nil),
			fmt.Errorf("systemctl list-unit-files: %w", err)
	}
	info := parseSystemctlOutput(string(out), parseUnitFiles(string(files)))

	return info, l.describe(ctx, info)
}

// describe sets the description of each unit of info that has none, a unit
// that only list-unit-files gave because systemd has not loaded it, and the
// result of each unit that failed. One systemctl show reads them all, because
// show loads a unit to read it. When show fails, the units keep no
// description and no result, and the error says so.
func (l *linux) describe(
	ctx context.Context,
	info *Info,
) error {
	var units []string
	for _, s := range info.Services {
		if s.Description == "" || s.State == stateFailed {
			units = append(units, s.Name+"."+s.Kind)
		}
	}
	if len(units) == 0 {
		return nil
	}
	out, err := l.Exec.Execute(
		ctx,
		"systemctl",
		// -- ends the options: a unit name can start with -.
		append(
			[]string{"show", "--property=Id,Description,Result", "--no-pager", "--"},
			units...,
		)...,
	)
	if err != nil {
		return fmt.Errorf("systemctl show: %w", err)
	}
	shows := parseShow(string(out))
	for i, s := range info.Services {
		u := shows[s.Name+"."+s.Kind]
		if s.Description == "" {
			info.Services[i].Description = u.description
		}
		if s.State == stateFailed {
			info.Services[i].Result = u.result
		}
	}

	return nil
}
