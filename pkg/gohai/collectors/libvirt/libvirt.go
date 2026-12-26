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

// Package libvirt collects libvirt domain information from a KVM/QEMU host.
// It uses the virsh CLI (part of the libvirt-client / libvirt-bin package)
// rather than the ruby-libvirt gem used by Ohai, since the Go ecosystem has
// no maintained libvirt binding with equivalent coverage. When virsh is not on
// PATH or the daemon is not running, Collect gives no fact. Any other failure
// of virsh, such as no permission on the daemon's socket, is an error.
package libvirt

import (
	"context"
	"strconv"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Domain describes a single libvirt domain (virtual machine).
type Domain struct {
	Name       string `json:"name"`                 // domain name
	UUID       string `json:"uuid,omitempty"`       // domain UUID
	State      string `json:"state,omitempty"`      // running/paused/shut off/etc.
	VCPUs      int    `json:"vcpus,omitempty"`      // number of virtual CPUs
	MaxMemory  string `json:"max_memory,omitempty"` // maximum memory allocation
	Autostart  bool   `json:"autostart"`            // whether the domain autostarts
	Persistent bool   `json:"persistent"`           // whether libvirt keeps the domain's definition after it stops
}

// Info holds libvirt host and domain data.
type Info struct {
	URI        string   `json:"uri,omitempty"        doc:"The libvirt connection URI, for example qemu:///system."`                        // connection URI (e.g. "qemu:///system")
	Version    string   `json:"version,omitempty"    doc:"The libvirt daemon version, for example 10.0.0."`                                // libvirt daemon version
	Hypervisor string   `json:"hypervisor,omitempty" doc:"The hypervisor that the daemon runs, with its version, for example QEMU 8.2.1."` // running hypervisor and its version
	Domains    []Domain `json:"domains,omitempty"    doc:"The list of all domains, running and stopped."`                                  // list of all domains (running and stopped)
}

// Key is the libvirt collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"libvirt",
	collector.CategoryVirtualization,
	collect,
	collector.OptIn(),
	collector.Privileged(
		"the socket of qemu:///system, which root and the libvirt group can open",
		"no fact and an error",
		collector.StatusFailed,
	),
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

// parseVirshVersion extracts the libvirt version from `virsh version` output.
// Precedence: "Running against daemon: <ver>" first, then "Using library:
// libvirt <ver>" as a fallback (matches cases where virsh runs without a
// daemon, e.g. QEMU direct). Mirrors Ohai's libvirt_version reporting.
//
// Example virsh version output:
//
//	Compiled against library: libvirt 10.0.0
//	Using library: libvirt 10.0.0
//	Using API: QEMU 10.0.0
//	Running hypervisor: QEMU 8.2.1
//	Running against daemon: 10.0.0
func parseVirshVersion(
	output []byte,
) string {
	var libraryVer string
	for rawLine := range strings.Lines(string(output)) {
		line := strings.TrimRight(rawLine, "\r\n")
		if after, ok := strings.CutPrefix(line, "Running against daemon:"); ok {
			return strings.TrimSpace(after)
		}
		if after, ok := strings.CutPrefix(line, "Using library:"); ok {
			v := strings.TrimSpace(after)
			if after2, ok2 := strings.CutPrefix(v, "libvirt "); ok2 {
				libraryVer = strings.TrimSpace(after2)
			} else {
				libraryVer = v
			}
		}
	}
	return libraryVer
}

// parseVirshHypervisor extracts the running hypervisor and its version, such
// as QEMU 8.2.1, from the "Running hypervisor:" line of `virsh version`
// output.
func parseVirshHypervisor(
	output []byte,
) string {
	for line := range strings.Lines(string(output)) {
		if after, ok := strings.CutPrefix(line, "Running hypervisor:"); ok {
			return strings.TrimSpace(after)
		}
	}
	return ""
}

// parseVirshURI extracts the connection URI from `virsh uri` output (a single
// line trimmed of whitespace).
func parseVirshURI(
	output []byte,
) string {
	return strings.TrimSpace(string(output))
}

// parseVirshList parses `virsh list --all` output into Domain stubs (name +
// state). Full domain detail (UUID, vCPUs, memory, autostart) is enriched
// per-domain via separate virsh dominfo calls.
//
// virsh list --all output format:
//
//	 Id   Name        State
//	-----------------------------
//	 1    myvm        running
//	 -    stopped-vm  shut off
func parseVirshList(
	output []byte,
) []Domain {
	var domains []Domain
	for rawLine := range strings.Lines(string(output)) {
		line := strings.TrimRight(rawLine, "\r\n")
		fields := strings.Fields(line)
		// A valid data row has at least 3 fields: id, name, state (possibly multi-word).
		if len(fields) < 3 {
			continue
		}
		// Skip the header line, whose first field is "Id".
		if fields[0] == "Id" {
			continue
		}
		// fields[0] = id (or "-"), fields[1] = name, fields[2..] = state words.
		name := fields[1]
		state := strings.Join(fields[2:], " ")
		domains = append(domains, Domain{Name: name, State: state})
	}
	return domains
}

// parseVirshDominfo parses `virsh dominfo <name>` output and updates the
// provided Domain pointer with UUID, VCPUs, MaxMemory, Persistent and
// Autostart.
//
// Output format (key: value pairs):
//
//	Id:             1
//	Name:           myvm
//	UUID:           12345678-1234-1234-1234-123456789abc
//	OS Type:        hvm
//	State:          running
//	CPU(s):         2
//	Max memory:     2097152 KiB
//	Used memory:    2097152 KiB
//	Persistent:     yes
//	Autostart:      disable
//	Managed save:   no
func parseVirshDominfo(
	output []byte,
	d *Domain,
) {
	for rawLine := range strings.Lines(string(output)) {
		line := strings.TrimRight(rawLine, "\r\n")
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		switch key {
		case "UUID":
			d.UUID = val
		case "CPU(s)":
			if f := strings.Fields(val); len(f) > 0 {
				if n, err := strconv.Atoi(f[0]); err == nil {
					d.VCPUs = n
				}
			}
		case "Max memory":
			d.MaxMemory = val
		case "Persistent":
			d.Persistent = val == "yes"
		case "Autostart":
			d.Autostart = val == "enable"
		}
	}
}
