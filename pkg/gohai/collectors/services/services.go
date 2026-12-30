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

// Package services reports the services of the host: the systemd units on
// linux, and on macOS the launchd daemons of the system domain.
package services

import (
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// The kinds of a service.
const (
	kindService = "service"
	kindSocket  = "socket"
	kindTimer   = "timer"
)

// The states of a unit that the collector reads past list-units.
const (
	// stateDead is the state of a service that does not run.
	stateDead = "dead"
	// stateFailed is the state of a unit whose last run failed.
	stateFailed = "failed"
)

// Service holds metadata for a single systemd service, socket or timer unit,
// or a launchd daemon.
type Service struct {
	// Name is the unit without its suffix, such as ssh for ssh.service and
	// ssh.socket. Kind tells them apart.
	Name string `json:"name"`
	// Kind is the type of the unit: service, socket or timer. A launchd
	// daemon is a service.
	Kind    string `json:"kind"`
	State   string `json:"state"`
	Enabled bool   `json:"enabled"`
	// Loaded is whether the init system has the service loaded: systemd's
	// LOAD column is "loaded", or launchd's services block has the label.
	// A unit that only has a unit file, or a label that only has a launchd
	// override, is not loaded.
	Loaded bool   `json:"loaded"`
	Type   string `json:"type,omitempty"`
	// UnitFileState is the state of the unit file, as systemctl
	// list-unit-files prints it: enabled, enabled-runtime, disabled,
	// static, masked and the others. Empty when list-unit-files failed.
	UnitFileState string `json:"unit_file_state,omitempty"`
	// Description is the unit's Description=, as systemctl list-units
	// prints it, or systemctl show for a unit that systemd has not loaded.
	Description string `json:"description,omitempty"`
	// Result is how the last run of a failed unit ended, as systemctl show
	// prints Result=, such as oom-kill when the kernel stopped it because it
	// used more memory than it can have, or exit-code. Empty for a unit that
	// did not fail, and for a launchd daemon.
	Result string `json:"result,omitempty"`
}

// Info holds the list of systemd services.
type Info struct {
	Services []Service `json:"services" doc:"The list of service objects"`
}

// Key is the services collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"services",
	collector.CategorySoftware,
	collect,
	collector.ContentReads(contentReads),
	// It is opt-in, because the full service list can be large.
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

// kinds are the unit types that the collector lists, by their suffix.
var kinds = []string{kindService, kindSocket, kindTimer}

// split returns the name and the kind of unit, such as ssh and socket for
// ssh.socket, and false for a unit of a type that the collector does not
// list.
func split(
	unit string,
) (string, string, bool) {
	for _, k := range kinds {
		if name, ok := strings.CutSuffix(unit, "."+k); ok {
			return name, k, true
		}
	}

	return "", "", false
}

// parseSystemctlOutput parses `systemctl list-units --type=service,socket,timer
// --all --no-pager --plain` output, then adds each unit of files that
// list-units did not give.
//
// Plain output columns (no header, no legend):
//
//	UNIT  LOAD  ACTIVE  SUB  DESCRIPTION
//
// list-units --all lists only the units that systemd has loaded. A unit
// that is stopped and disabled is usually not loaded, but it is installed,
// so it is in the list from its unit file, with the state dead and no
// description: the linux collector reads it with systemctl show. A
// template, such as getty@, is not a unit that runs, and an alias is a
// second name of a unit that is in the list already, so the list has
// neither. The state of a socket is listening when it waits for a
// connection, and the state of a timer is waiting between its times.
func parseSystemctlOutput(
	output string,
	files []unitFile,
) *Info {
	state := map[string]string{}
	for _, f := range files {
		state[f.unit] = f.state
	}
	info := &Info{Services: []Service{}}
	seen := map[string]bool{}
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(output) {
		fields := strings.Fields(rawLine)
		// The header, a blank line, the legend and a short line are not
		// units, nor is a unit of another type.
		if len(fields) < 4 {
			continue
		}
		name, kind, ok := split(fields[0])
		if !ok {
			continue
		}
		seen[fields[0]] = true
		fileState := unitFileState(state, name, kind)
		// fields[1] = LOAD, fields[2] = ACTIVE, fields[3] = SUB, then the
		// description, which can have spaces.
		info.Services = append(info.Services, Service{
			Name:          name,
			Kind:          kind,
			State:         fields[3],
			Loaded:        fields[1] == "loaded",
			Enabled:       enabled(fileState),
			UnitFileState: fileState,
			Description:   strings.Join(fields[4:], " "),
		})
	}
	for _, f := range files {
		name, kind, _ := split(f.unit)
		if seen[f.unit] || strings.HasSuffix(name, "@") || f.state == "alias" {
			continue
		}
		seen[f.unit] = true
		info.Services = append(info.Services, Service{
			Name:          name,
			Kind:          kind,
			State:         stateDead,
			Enabled:       enabled(f.state),
			UnitFileState: f.state,
		})
	}

	return info
}

// unitFile is one line of systemctl list-unit-files: the unit, with its
// suffix, and the state of its file.
type unitFile struct {
	unit  string
	state string
}

// parseUnitFiles parses `systemctl list-unit-files --type=service,socket,timer
// --no-legend --no-pager`: each line is a unit, its state and its preset,
// in the order that systemctl prints them.
func parseUnitFiles(
	output string,
) []unitFile {
	var files []unitFile
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if _, _, ok := split(fields[0]); !ok {
			continue
		}
		files = append(files, unitFile{unit: fields[0], state: fields[1]})
	}

	return files
}

// shown is what systemctl show gives for one unit.
type shown struct {
	description string
	result      string
}

// parseShow parses `systemctl show --property=Id,Description,Result`: a
// block of KEY=value lines for each unit, with a blank line between the
// blocks. It returns what it shows of each unit, by its Id, the unit with its
// suffix.
func parseShow(
	output string,
) map[string]shown {
	units := map[string]shown{}
	for block := range strings.SplitSeq(output, "\n\n") {
		var id string
		var u shown
		for line := range strings.Lines(block) {
			key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
			switch key {
			case "Id":
				id = value
			case "Description":
				u.description = value
			case "Result":
				u.result = value
			}
		}
		units[id] = u
	}

	return units
}

// unitFileState returns the state of the file of the unit name of kind. An
// instance of a template, such as getty@tty1, has no file of its own unless
// somebody made one, so it takes the state of its template's file, getty@:
// the same answer that `systemctl is-enabled` gives.
func unitFileState(
	state map[string]string,
	name string,
	kind string,
) string {
	if s, ok := state[name+"."+kind]; ok {
		return s
	}
	if i := strings.Index(name, "@"); i > 0 {
		return state[name[:i+1]+"."+kind]
	}

	return ""
}

// enabled reports whether a unit file state starts the unit at boot,
// whether or not it runs now: enabled or enabled-runtime.
func enabled(
	state string,
) bool {
	return state == "enabled" || state == "enabled-runtime"
}

// contentReads are the reads of the variant for platform on a host with
// content, past what it reads on the empty host.
func contentReads(
	platform string,
) collector.Reads {
	if platform == family.Darwin {
		return collector.Reads{}
	}

	return linuxContentReads()
}
