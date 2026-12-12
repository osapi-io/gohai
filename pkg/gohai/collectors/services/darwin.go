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
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// darwin collects the launchd daemons of the system domain on macOS from
// `launchctl print system`: its services block has the PID, the last exit
// and the label of each daemon that launchd has loaded, and its disabled
// services block has launchd's override of each label. A user can read the
// system domain, so the result does not depend on who runs the collector:
// `launchctl list` as a user gives that user's domain.
type darwin struct {
	base
	Exec source.Runner
}

// newDarwin returns a Darwin variant wired to the production Executor.
func newDarwin() *darwin {
	return &darwin{Exec: source.Commands()}
}

// Collect runs launchctl and parses its output. A host with no launchctl
// gives an empty list. Any other failure of launchctl is an error.
func (d *darwin) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	out, err := d.Exec.Execute(ctx, "launchctl", "print", "system")
	if err != nil {
		// A host with no launchctl has no services to list. Any other
		// failure of launchctl is an error.
		if collector.Absent(err) {
			return &Info{Services: []Service{}}, nil
		}
		return nil, fmt.Errorf("launchctl print system: %w", err)
	}

	return parsePrintSystem(string(out)), nil
}

// parsePrintSystem parses the two blocks of `launchctl print system`:
//
//	services = {
//		     412      - 	com.apple.example
//		       0     78 	io.osapi.app
//	}
//	disabled services = {
//		"io.osapi.app" => disabled
//	}
//
// A daemon with a PID that is not 0 runs. One with none is failed when its
// last exit is a number that is not 0, and dead otherwise, as systemd says of
// a stopped unit. A daemon is enabled unless the disabled block says
// disabled. A label of the disabled block that launchd has not loaded is in
// the list too, dead, as systemd's list adds the unit files that it has not
// loaded.
func parsePrintSystem(
	out string,
) *Info {
	disabled := parseDisabled(block(out, "disabled services"))
	info := &Info{Services: []Service{}}
	loaded := map[string]bool{}
	for _, line := range block(out, "services") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		state := "running"
		if pid == 0 {
			state = stateDead
			if code, err := strconv.Atoi(f[1]); err == nil && code != 0 {
				state = "failed"
			}
		}
		loaded[f[2]] = true
		info.Services = append(info.Services, Service{
			Name:    f[2],
			Kind:    kindService,
			State:   state,
			Enabled: !disabled[f[2]],
			Loaded:  true,
			Type:    "launchd",
		})
	}
	labels := make([]string, 0, len(disabled))
	for label := range disabled {
		if !loaded[label] {
			labels = append(labels, label)
		}
	}
	sort.Strings(labels)
	for _, label := range labels {
		info.Services = append(info.Services, Service{
			Name:    label,
			Kind:    kindService,
			State:   stateDead,
			Enabled: !disabled[label],
			Type:    "launchd",
		})
	}

	return info
}

// block is the lines of the top-level block name of `launchctl print`, from
// its "name = {" line to its closing brace.
func block(
	out string,
	name string,
) []string {
	var lines []string
	in := false
	for _, line := range strings.Split(out, "\n") {
		switch {
		case line == "\t"+name+" = {":
			in = true
		case in && line == "\t}":
			return lines
		case in:
			lines = append(lines, line)
		}
	}

	return lines
}

// parseDisabled parses the lines of the disabled services block:
//
//	"com.apple.ftp-proxy" => disabled
//	"io.osapi.app" => enabled
func parseDisabled(
	lines []string,
) map[string]bool {
	disabled := map[string]bool{}
	for _, line := range lines {
		label, state, ok := strings.Cut(strings.TrimSpace(line), " => ")
		if ok && strings.HasPrefix(label, `"`) {
			disabled[strings.Trim(label, `"`)] = strings.TrimSpace(state) == "disabled"
		}
	}

	return disabled
}
