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

// Package selinux reports SELinux status, mode, and policy information.
// On Darwin the collector is unsupported, because SELinux is a
// linux-only security framework. On Linux the collector reads
// /etc/selinux/config for the configured policy and mode, and runs
// `sestatus` for the runtime mode, policy version, and kernel policy
// version. The collector is opt-in (DefaultEnabled false) because
// sestatus requires root on some kernels.
package selinux

import (
	"context"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// selinuxConfigPath is the standard SELinux configuration file.
const selinuxConfigPath = "/etc/selinux/config"

// Info holds SELinux status and policy information.
type Info struct {
	// Status is "enabled" when SELinux is compiled into the kernel and
	// the config sets SELINUX to enforcing or permissive, "disabled"
	// when SELINUX=disabled in the config or SELinux is not compiled in.
	Status string `json:"status" doc:"Tells if SELinux is available: 'enabled' or 'disabled'."`
	// CurrentMode is the runtime enforcement mode reported by sestatus:
	// "enforcing", "permissive", or "disabled".
	CurrentMode string `json:"current_mode,omitempty" doc:"The runtime enforcement mode from sestatus (enforcing/permissive)."`
	// ConfigMode is the SELINUX= value from /etc/selinux/config:
	// "enforcing", "permissive", or "disabled".
	ConfigMode string `json:"config_mode,omitempty" doc:"The SELINUX= value from /etc/selinux/config (enforcing/permissive/disabled)."`
	// PolicyVersion is the running policy version string (e.g. "33").
	PolicyVersion string `json:"policy_version,omitempty" doc:"The version number of the running policy, for example '33'."`
	// MaxKernelPolicyVersion is the maximum policy version the running
	// kernel supports (e.g. "33").
	MaxKernelPolicyVersion string `json:"max_kernel_policy_version,omitempty" doc:"The maximum policy version that the kernel supports, for example '33'."`
	// LoadedPolicyName is the name of the loaded policy module
	// (e.g. "targeted", "mls", "minimum").
	LoadedPolicyName string `json:"loaded_policy_name,omitempty" doc:"The name of the loaded SELinux policy module (targeted, mls, minimum)."`
	// Modules are the modules in the store of the loaded policy, sorted, such
	// as "apache" and "osapi". Only root can read the store, so a run that is
	// not root has none.
	Modules []string `json:"modules,omitempty" doc:"The modules in the store of the loaded policy, sorted, such as osapi. Empty in a run as user."`
}

// Key is the selinux collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"selinux",
	collector.CategorySecurity,
	collect,
	collector.ContentReads(contentReads),
	collector.OptIn(),
	// A run that is not root lacks what only root can read: only root can read
	// the store of the policy, which lists its modules.
	collector.Privileged(
		"/var/lib/selinux, the store of the policy and its modules, which only root can read",
		"modules is empty",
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

// parseConfigFile reads SELINUX= and SELINUXTYPE= from /etc/selinux/config.
// Lines beginning with '#' and blank lines are skipped. Values are
// lowercased before being returned.
func parseConfigFile(
	fs avfs.VFS,
) (selinuxMode string, selinuxType string) {
	b, err := fs.ReadFile(selinuxConfigPath)
	if err != nil {
		return "", ""
	}
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(string(b)) {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r\n"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "SELINUX":
			selinuxMode = strings.ToLower(strings.TrimSpace(val))
		case "SELINUXTYPE":
			selinuxType = strings.ToLower(strings.TrimSpace(val))
		}
	}
	return selinuxMode, selinuxType
}

// parseSestatus parses the output of `sestatus` and populates the
// runtime fields in info. Ohai uses `sestatus -v -b` for booleans and
// contexts; we use plain `sestatus` for the core status fields.
//
// Example sestatus output:
//
//	SELinux status:                 enabled
//	SELinuxfs mount:                /sys/fs/selinux
//	Loaded policy name:             targeted
//	Current mode:                   enforcing
//	Mode from config file:          enforcing
//	Policy MLS status:              enabled
//	Policy deny_unknown status:     allowed
//	Memory protection checking:     actual (secure)
//	Max kernel policy version:      33
func parseSestatus(
	output []byte,
	info *Info,
) {
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(string(output)) {
		line := strings.TrimRight(rawLine, "\r\n")
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(strings.ToLower(key))
		val = strings.TrimSpace(val)
		// The running kernel's selinuxfs decides the status and the mode;
		// sestatus only adds the policy and its versions.
		switch key {
		case "loaded policy name":
			info.LoadedPolicyName = val
		case "max kernel policy version":
			info.MaxKernelPolicyVersion = val
		case "policy version":
			info.PolicyVersion = val
		}
	}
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
