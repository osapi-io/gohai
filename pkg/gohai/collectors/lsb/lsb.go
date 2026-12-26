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

// Package lsb reports Linux Standard Base identification fields via
// the `lsb_release` CLI, as Ohai's linux/lsb plugin does. The legacy
// /etc/lsb-release file fallback was deliberately removed by Ohai in
// chef/ohai#1562; we match that stance.
package lsb

import (
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds LSB release data.
type Info struct {
	ID          string `json:"id,omitempty"          doc:"The distributor ID (Ubuntu, RedHatEnterprise, CentOS)."`   // Distributor ID (e.g., "Ubuntu")
	Release     string `json:"release,omitempty"     doc:"The release version (22.04, 9.3)."`                        // Release number (e.g., "24.04")
	Codename    string `json:"codename,omitempty"    doc:"The release codename (jammy, Plow)."`                      // Release codename (e.g., "noble")
	Description string `json:"description,omitempty" doc:"A description that people can read (Ubuntu 22.04.3 LTS)."` // Human-readable description
}

// Key is the lsb collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"lsb",
	collector.CategoryLinux,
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

// parseLsbReleaseCLI parses `lsb_release -a` output. The CLI emits one
// labelled field per line, which Ohai's regex set in linux/lsb.rb matches.
func parseLsbReleaseCLI(
	content string,
) *Info {
	info := &Info{}
	for rawLine := range strings.Lines(content) {
		line := strings.TrimRight(rawLine, "\r\n")
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		switch key {
		case "Distributor ID":
			info.ID = val
		case "Release":
			info.Release = val
		case "Codename":
			info.Codename = val
		case "Description":
			info.Description = val
		}
	}
	return info
}
