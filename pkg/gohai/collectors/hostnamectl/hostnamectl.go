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

// Package hostnamectl parses `hostnamectl` output on Linux to report
// static hostname, chassis type, deployment environment, kernel info,
// and hardware model. Matches Ohai's linux/hostnamectl plugin.
package hostnamectl

import (
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// nonASCIIRe strips the icon that newer systemd versions print after the
// chassis, such as "vm 🖴". It mirrors Ohai's `/[^\p{ASCII}]/u` regex, but
// only on the chassis: a location, a deployment or a vendor name can be
// UTF-8 text.
var nonASCIIRe = pattern.New(`[^\x00-\x7F]+`)

// Info holds hostnamectl fields.
type Info struct {
	StaticHostname string `json:"static_hostname,omitempty" doc:"The static hostname that hostnamectl sets."`
	// TransientHostname is the hostname that DHCP or mDNS set, which
	// hostnamectl shows when it differs from the static one.
	TransientHostname         string `json:"transient_hostname,omitempty"           doc:"The hostname that DHCP or mDNS set, when it differs from the static one."`
	IconName                  string `json:"icon_name,omitempty"                    doc:"The Freedesktop icon name for the chassis class."`
	Chassis                   string `json:"chassis,omitempty"                      doc:"The chassis type, for example vm, container, desktop or server."`
	Deployment                string `json:"deployment,omitempty"                   doc:"The deployment environment, for example production or staging."`
	Location                  string `json:"location,omitempty"                     doc:"The physical or logical location."`
	KernelName                string `json:"kernel_name,omitempty"                  doc:"The kernel name, for example Linux."`
	KernelRelease             string `json:"kernel_release,omitempty"               doc:"The kernel release, for example 5.15.0-91-generic."`
	OperatingSystemPrettyName string `json:"operating_system_pretty_name,omitempty" doc:"The human-readable OS name, for example Ubuntu 22.04.3 LTS."`
	OperatingSystemCPEName    string `json:"operating_system_cpe_name,omitempty"    doc:"The CPE OS identifier, for example cpe:/o:ubuntu:ubuntu:22.04."`
	Virtualization            string `json:"virtualization,omitempty"               doc:"The virtualization type that systemd finds, for example kvm or docker."`
	HardwareVendor            string `json:"hardware_vendor,omitempty"              doc:"The hardware vendor."`
	HardwareModel             string `json:"hardware_model,omitempty"               doc:"The hardware model."`
	FirmwareVersion           string `json:"firmware_version,omitempty"             doc:"The firmware or BIOS version."`
}

// Key is the hostnamectl collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"hostnamectl",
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

// parseHostnamectl parses `hostnamectl` key: value output into an Info
// struct. Mirrors Ohai's linux/hostnamectl.rb: splits on ": ", strips
// non-ASCII from values, and maps known keys to typed fields.
//
// Ohai converts keys to snake_case by downcasing and replacing spaces with
// underscores. We do the same mapping from the canonical English labels.
func parseHostnamectl(
	output string,
) *Info {
	info := &Info{}
	// A split has no line limit, where a bufio.Scanner stops at 64 KiB
	// and drops the rest without an error.
	for line := range strings.SplitSeq(output, "\n") {
		idx := strings.Index(line, ": ")
		if idx < 0 {
			continue
		}
		rawKey := strings.TrimSpace(line[:idx])
		rawVal := strings.TrimSpace(line[idx+2:])
		val := rawVal
		// Map to fields using the same key→snake_case logic as Ohai:
		// key.downcase.tr(" ", "_").
		key := strings.ToLower(strings.ReplaceAll(rawKey, " ", "_"))
		if key == "chassis" {
			// Strip the icon that systemd v250 and later prints, then
			// collapse the spaces that the strip leaves.
			val = strings.Join(strings.Fields(nonASCIIRe.ReplaceAllString(val, "")), " ")
		}
		switch key {
		case "static_hostname":
			info.StaticHostname = val
		case "transient_hostname":
			info.TransientHostname = val
		case "icon_name":
			info.IconName = val
		case "chassis":
			info.Chassis = val
		case "deployment":
			info.Deployment = val
		case "location":
			info.Location = val
		case "kernel":
			// "Kernel: Linux 5.15.0-91-generic", split into name and release.
			parts := strings.SplitN(val, " ", 2)
			if len(parts) >= 1 {
				info.KernelName = parts[0]
			}
			if len(parts) >= 2 {
				info.KernelRelease = parts[1]
			}
		case "operating_system":
			info.OperatingSystemPrettyName = val
		case "cpe_os_name":
			info.OperatingSystemCPEName = val
		case "virtualization":
			info.Virtualization = val
		case "hardware_vendor":
			info.HardwareVendor = val
		case "hardware_model":
			info.HardwareModel = val
		case "firmware_version":
			info.FirmwareVersion = val
		}
	}
	return info
}
