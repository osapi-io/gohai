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

// Package apparmor reports whether AppArmor is enabled, and the profiles
// that the kernel has loaded, with the mode of each.
package apparmor

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the status of AppArmor and its loaded profiles.
type Info struct {
	// Status is "enabled" when the kernel has AppArmor on, and "disabled"
	// when it has AppArmor off or not built in.
	Status string `json:"status" doc:"Tells if the kernel has AppArmor on: 'enabled' or 'disabled'."`
	// Profiles are the profiles that the kernel has loaded, in the order
	// that the kernel lists them. Only root can read them, so a run that
	// is not root has none.
	Profiles []Profile `json:"profiles,omitempty" doc:"The profiles that the kernel has loaded, in its order. Empty in a run as user."`
}

// Profile is one loaded profile of AppArmor.
type Profile struct {
	// Name is the name of the profile, such as "docker-default".
	Name string `json:"name"`
	// Mode is the mode of the profile: "enforce", "complain", "kill",
	// "unconfined" or "prompt".
	Mode string `json:"mode"`
}

// Key is the apparmor collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"apparmor",
	collector.CategorySecurity,
	collect,
	collector.ContentReads(contentReads),
	// It is opt-in, as selinux is.
	collector.OptIn(),
	// A run that is not root lacks what only root can read: the kernel lets
	// only root read the list of the loaded profiles.
	collector.Privileged(
		"/sys/kernel/security/apparmor/profiles, the loaded profiles, which only root can read",
		"profiles is empty",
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
