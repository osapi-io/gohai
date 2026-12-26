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

// Package motd is an extension of gohai: a collector of a fact that only its
// program needs. collector.New makes it from its name, its category and its
// read, its init registers it with gohai.Register, and a caller reads its
// fact typed with From.
package motd

import (
	"context"
	"fmt"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/platform"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info is the fact: the first line of /etc/motd, and the platform that the
// host runs. The doc tag of each field is its doc in gohai extension get.
type Info struct {
	FirstLine string `json:"first_line"         doc:"The first line of /etc/motd."`
	Platform  string `json:"platform,omitempty" doc:"The name of the platform, such as ubuntu."`
}

// Motd is the extension, named example.motd: <vendor>.<name>. It runs after
// the built-in platform collector, whose fact it reads with platform.Key.
var Motd = collector.New(
	"example.motd",
	collector.CategoryMisc,
	collect,
	collector.DependsOn(platform.Key),
	collector.Unprivileged(),
)

// init registers Motd. Thus a program that imports this package, or a gohai
// binary that gohai xbuild built with it, has the extension with no other
// code:
//
//	gohai xbuild --with example.com/extension/motd=./examples/extension
func init() {
	gohai.Register(Motd)
}

// collect gives the first line of /etc/motd, or no fact when the file is not
// there. It reads the host only through src, so a test gives it a fake host.
func collect(
	_ context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	b, err := src.FS.ReadFile("/etc/motd")
	if collector.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read /etc/motd: %w", err)
	}
	line, _, _ := strings.Cut(string(b), "\n")
	info := &Info{FirstLine: line}
	p, err := platform.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if p != nil {
		info.Platform = p.Name
	}

	return info, nil
}
