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
	StaticHostname string `json:"static_hostname,omitempty"`
	// TransientHostname is the hostname that DHCP or mDNS set, which
	// hostnamectl shows when it differs from the static one.
	TransientHostname         string `json:"transient_hostname,omitempty"`
	IconName                  string `json:"icon_name,omitempty"`
	Chassis                   string `json:"chassis,omitempty"`
	Deployment                string `json:"deployment,omitempty"`
	Location                  string `json:"location,omitempty"`
	KernelName                string `json:"kernel_name,omitempty"`
	KernelRelease             string `json:"kernel_release,omitempty"`
	OperatingSystemPrettyName string `json:"operating_system_pretty_name,omitempty"`
	OperatingSystemCPEName    string `json:"operating_system_cpe_name,omitempty"`
	Virtualization            string `json:"virtualization,omitempty"`
	HardwareVendor            string `json:"hardware_vendor,omitempty"`
	HardwareModel             string `json:"hardware_model,omitempty"`
	FirmwareVersion           string `json:"firmware_version,omitempty"`
}

type base struct{}

func (base) Name() string                 { return "hostnamectl" }
func (base) Category() collector.Category { return collector.CategoryLinux }
func (base) DefaultEnabled() bool         { return false }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }
func (base) Dependencies() []string         { return nil }

// New returns the hostnamectl variant for the host OS.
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
