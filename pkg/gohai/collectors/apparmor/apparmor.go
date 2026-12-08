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
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the status of AppArmor and its loaded profiles.
type Info struct {
	// Status is "enabled" when the kernel has AppArmor on, and "disabled"
	// when it has AppArmor off or not built in.
	Status string `json:"status"`
	// Profiles are the profiles that the kernel has loaded, in the order
	// that the kernel lists them. Only root can read them, so a run that
	// is not root has none.
	Profiles []Profile `json:"profiles,omitempty"`
}

// Profile is one loaded profile of AppArmor.
type Profile struct {
	// Name is the name of the profile, such as "docker-default".
	Name string `json:"name"`
	// Mode is the mode of the profile: "enforce", "complain", "kill",
	// "unconfined" or "prompt".
	Mode string `json:"mode"`
}

// base holds the fields every OS variant has in common.
type base struct{}

// Name returns "apparmor".
func (base) Name() string { return "apparmor" }

// Category returns "security".
func (base) Category() collector.Category { return collector.CategorySecurity }

// DefaultEnabled returns false, because AppArmor collection is opt-in, as
// SELinux collection is.
func (base) DefaultEnabled() bool { return false }

// Privilege returns what a run that is not root lacks: the kernel lets
// only root read the list of the loaded profiles.
func (base) Privilege() collector.Privilege {
	return collector.NeedsPrivilege(
		"/sys/kernel/security/apparmor/profiles, the loaded profiles, which only root can read",
		"profiles is empty",
		collector.StatusOK,
	)
}

// Dependencies returns no dependencies.
func (base) Dependencies() []string { return nil }

// New returns the apparmor collector variant appropriate to the detected
// host OS.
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
