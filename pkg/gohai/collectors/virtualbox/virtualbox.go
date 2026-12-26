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

// Package virtualbox collects VirtualBox guest additions data from a guest VM.
// It requires VBoxControl to be installed (part of VirtualBox Guest Additions).
// When the host is not a VirtualBox guest, Collect returns nil with no error.
// Only the guest role is supported; host-side VBoxManage enumeration is not
// implemented (Ohai's host branch requires VBoxManage, which is a much heavier
// dependency).
package virtualbox

import (
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds VirtualBox guest additions data gathered from the guest VM.
type Info struct {
	HostVersion            string `json:"version,omitempty"                  doc:"The VirtualBox host version (7.0.14), from VBoxVer."`      // VBoxVer guest property: the VirtualBox version of the host
	HostRevision           string `json:"revision,omitempty"                 doc:"The VirtualBox host revision (161095), from VBoxRev."`     // VBoxRev guest property: the VirtualBox revision of the host
	GuestAdditionsVersion  string `json:"guest_additions_version,omitempty"  doc:"The Guest Additions version, from GuestAdd/Version."`      // GuestAdd/Version: the Guest Additions version
	GuestAdditionsRevision string `json:"guest_additions_revision,omitempty" doc:"The Guest Additions revision, from GuestAdd/Revision."`    // GuestAdd/Revision: the Guest Additions revision
	LanguageID             string `json:"language_id,omitempty"              doc:"The host locale or language ID (en_US), from LanguageID."` // LanguageID guest property: the locale of the host
}

// Key is the virtualbox collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"virtualbox",
	collector.CategoryVirtualization,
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

// reLanguageID extracts the LanguageID value from VBoxControl output.
var reLanguageID = pattern.New(`LanguageID, value: (\S+),`)

// reVBoxVer extracts the VBoxVer value (host VirtualBox version).
var reVBoxVer = pattern.New(`VBoxVer, value: (\S+),`)

// reVBoxRev extracts the VBoxRev value (host VirtualBox revision).
var reVBoxRev = pattern.New(`VBoxRev, value: (\S+),`)

// reGuestAddVer extracts the GuestAdd/Version value, the version that the
// manual names. GuestAdd/VersionExt, which Ohai reads, is the same version
// with the prerelease tag and the publisher of the build after it.
var reGuestAddVer = pattern.New(`GuestAdd/Version, value: (\S+),`)

// reGuestAddRev extracts the GuestAdd/Revision value.
var reGuestAddRev = pattern.New(`GuestAdd/Revision, value: (\S+),`)

// parseVBoxControlOutput parses `VBoxControl guestproperty enumerate` output
// into an Info struct. Mirrors Ohai's virtualbox.rb regex set for the guest
// branch, except that it reads GuestAdd/Version, not GuestAdd/VersionExt.
func parseVBoxControlOutput(
	output []byte,
) *Info {
	info := &Info{}
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(string(output)) {
		line := strings.TrimRight(rawLine, "\r\n")
		if m := reLanguageID.FindStringSubmatch(line); m != nil {
			info.LanguageID = m[1]
			continue
		}
		if m := reVBoxVer.FindStringSubmatch(line); m != nil {
			info.HostVersion = m[1]
			continue
		}
		if m := reVBoxRev.FindStringSubmatch(line); m != nil {
			info.HostRevision = m[1]
			continue
		}
		if m := reGuestAddVer.FindStringSubmatch(line); m != nil {
			info.GuestAdditionsVersion = m[1]
			continue
		}
		if m := reGuestAddRev.FindStringSubmatch(line); m != nil {
			info.GuestAdditionsRevision = m[1]
		}
	}
	return info
}
