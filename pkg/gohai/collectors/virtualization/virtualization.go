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

// Package virtualization detects every hypervisor and container
// runtime the host participates in, as guest, host, or both. A
// single host can legitimately report multiple systems (a Docker host
// that is itself a KVM guest on EC2, an LXD host on bare metal,
// etc.). Mirrors Ohai's linux/virtualization.rb and
// darwin/virtualization.rb cascades.
package virtualization

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cpu"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// The roles of a system: the host of the others, or a guest of one.
const (
	roleHost  = "host"
	roleGuest = "guest"
)

// The container systems that more than one check names.
const (
	systemDocker = "docker"
	systemCRIO   = "crio"
)

// Info holds virtualization detection data.
type Info struct {
	System         string            `json:"system,omitempty"          doc:"The primary system, that is, the last positive result ('docker', 'kvm', 'lxc', '' for bare metal)."`                                // primary / innermost runtime ("docker", "kvm", "vmware", "")
	Role           string            `json:"role,omitempty"            doc:"'host', 'guest', or ''."`                                                                                                           // "host" | "guest" | ""
	Systems        map[string]string `json:"systems,omitempty"         doc:"Each layer that the collector finds: {'kvm': 'guest', 'docker': 'host'}. One entry on a host with one layer. Empty on bare metal."` // every detected layer: {"kvm": "guest", "docker": "host"}
	HypervisorHost string            `json:"hypervisor_host,omitempty" doc:"The hostname of the hypervisor, if the guest can see it. On Linux, the value comes from the Hyper-V KVP pool."`                     // hostname of the hypervisor, when the guest can see it (Hyper-V KVP pool)
}

// containers are the systems that are containers, by the names the
// cascade and systemd-detect-virt --container give them. A virtual machine,
// such as kvm or wsl, is not one.
var containers = map[string]bool{
	systemDocker:     true,
	systemCRIO:       true,
	"kubernetes":     true,
	"podman":         true,
	"lxc":            true,
	"lxc-libvirt":    true,
	"lxd":            true,
	"nspawn":         true,
	"systemd-nspawn": true,
	"openvz":         true,
	"linux-vserver":  true,
	"rkt":            true,
	"pouch":          true,
	"proot":          true,
}

// InContainer reports whether the host runs as a guest of a container
// system: docker, podman, lxc, nspawn and the others. A host that only
// runs containers, such as a Docker host, is not in one.
func (i *Info) InContainer() bool {
	if i == nil {
		return false
	}
	for name, role := range i.Systems {
		if role == roleGuest && containers[name] {
			return true
		}
	}

	return false
}

// Key is the virtualization collector. A collector that depends on it reads
// its fact with Key.From(prior).
var Key = collector.New(
	"virtualization",
	collector.CategoryVirtualization,
	collect,
	collector.ContentReads(contentReads),
	// It depends on cpu, because the Linux cascade consults the cpu prior
	// result's HypervisorVendor/VirtualizationType as a KVM fallback when
	// /sys/devices/virtual/misc/kvm isn't exposed (nested VMs). Every other
	// signal reads /proc or /sys directly.
	collector.DependsOn(cpu.Key),
	collector.Privileged(
		"/proc/1/environ, for container variables that only init has",
		"detection reads only its own environment and the other signals",
		collector.StatusOK,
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

// addSystem records a detected layer in info.Systems and makes it the
// primary System. Layers are preserved on conflict unless force is true
// (used for `.dockerenv` and other authoritative signals Ohai overrides
// on). Role is the role that Systems keeps for the name, so the two never
// disagree. Callers always pass non-empty literal name/role; no defensive
// empty-string check.
func addSystem(
	info *Info,
	name string,
	role string,
	force bool,
) {
	if info.Systems == nil {
		info.Systems = map[string]string{}
	}
	if _, exists := info.Systems[name]; !exists || force {
		info.Systems[name] = role
	}
	info.System = name
	info.Role = info.Systems[name]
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
