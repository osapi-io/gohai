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
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the typed fields parsed from /etc/os-release. Unknown
// keys are preserved in Extra.
type Info struct {
	ID              string            `json:"id,omitempty"               doc:"The short identifier: ubuntu, rhel, debian, alpine."`
	IDLike          []string          `json:"id_like,omitempty"          doc:"The parent or upstream distributions that this host is compatible with."`
	Name            string            `json:"name,omitempty"             doc:"The display name, for example 'Ubuntu'."`
	PrettyName      string            `json:"pretty_name,omitempty"      doc:"The name for people to read, for example 'Ubuntu 24.04 LTS'."`
	Version         string            `json:"version,omitempty"          doc:"The full version string, with the codename."`
	VersionID       string            `json:"version_id,omitempty"       doc:"Only the version number, for example '24.04'."`
	VersionCodename string            `json:"version_codename,omitempty" doc:"Only the codename, for example 'noble'."`
	BuildID         string            `json:"build_id,omitempty"         doc:"The build identifier, for rolling distributions."`
	Variant         string            `json:"variant,omitempty"          doc:"The distribution variant: edge, workstation, server, cloud."`
	VariantID       string            `json:"variant_id,omitempty"       doc:"The short identifier of the variant."`
	HomeURL         string            `json:"home_url,omitempty"         doc:"The home page of the distribution."`
	SupportURL      string            `json:"support_url,omitempty"      doc:"The support URL of the distribution."`
	BugReportURL    string            `json:"bug_report_url,omitempty"   doc:"The upstream URL for bug reports."`
	Extra           map[string]string `json:"extra,omitempty"            doc:"All keys that the collector does not parse into a typed field, for example UBUNTU_CODENAME."` // any keys we don't parse explicitly
}

// Key is the os_release collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"os_release",
	collector.CategorySystem,
	collect,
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
