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

// Package osrelease parses /etc/os-release into typed fields. Matches
// Ohai's linux/os_release plugin: each field documented in os-release(5).
package osrelease

import (
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the typed fields parsed from /etc/os-release. Unknown
// keys are preserved in Extra.
type Info struct {
	ID              string            `json:"id,omitempty"`
	IDLike          []string          `json:"id_like,omitempty"`
	Name            string            `json:"name,omitempty"`
	PrettyName      string            `json:"pretty_name,omitempty"`
	Version         string            `json:"version,omitempty"`
	VersionID       string            `json:"version_id,omitempty"`
	VersionCodename string            `json:"version_codename,omitempty"`
	BuildID         string            `json:"build_id,omitempty"`
	Variant         string            `json:"variant,omitempty"`
	VariantID       string            `json:"variant_id,omitempty"`
	HomeURL         string            `json:"home_url,omitempty"`
	SupportURL      string            `json:"support_url,omitempty"`
	BugReportURL    string            `json:"bug_report_url,omitempty"`
	Extra           map[string]string `json:"extra,omitempty"` // any keys we don't parse explicitly
}

type base struct{}

func (base) Name() string                 { return "os_release" }
func (base) Category() collector.Category { return collector.CategorySystem }
func (base) DefaultEnabled() bool         { return true }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }
func (base) Dependencies() []string         { return nil }

// New returns the os_release variant for the host OS. Linux only, because
// macOS has no equivalent (sw_vers is already wrapped by platform).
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

// parseOSRelease is the Info of os-release content, whose pairs
// family.ParseOSRelease reads. ID_LIKE is space-separated, and a key that
// Info has no field for goes in Extra.
func parseOSRelease(
	content []byte,
) *Info {
	info := &Info{Extra: map[string]string{}}
	for key, val := range family.ParseOSRelease(content) {
		switch key {
		case "ID":
			info.ID = val
		case "ID_LIKE":
			info.IDLike = strings.Fields(val)
		case "NAME":
			info.Name = val
		case "PRETTY_NAME":
			info.PrettyName = val
		case "VERSION":
			info.Version = val
		case "VERSION_ID":
			info.VersionID = val
		case "VERSION_CODENAME":
			info.VersionCodename = val
		case "BUILD_ID":
			info.BuildID = val
		case "VARIANT":
			info.Variant = val
		case "VARIANT_ID":
			info.VariantID = val
		case "HOME_URL":
			info.HomeURL = val
		case "SUPPORT_URL":
			info.SupportURL = val
		case "BUG_REPORT_URL":
			info.BugReportURL = val
		default:
			info.Extra[key] = val
		}
	}
	if len(info.Extra) == 0 {
		info.Extra = nil
	}
	return info
}
