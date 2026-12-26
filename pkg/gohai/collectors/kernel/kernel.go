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

// Package kernel reports kernel identity (name, release, version,
// machine, processor, high-level OS) plus macOS Rosetta 2 translation
// state. Loaded-module enumeration lives in the sibling kernel_modules
// collector, because that work shells out to kextstat on macOS (~280ms wall
// time) and walks /sys/module on Linux, neither of which most
// consumers need; splitting keeps this collector fast enough to stay
// in the default set.
package kernel

import (
	"context"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds kernel identification data. Field semantics follow POSIX
// uname(1) plus two synthesized fields (processor, os) matching what
// the `uname(1)` CLI reports versus the raw syscall.
type Info struct {
	Name              string `json:"name"                         doc:"uname -s ('Linux', 'Darwin')."`                                 // uname -s: "Linux", "Darwin"
	Release           string `json:"release"                      doc:"uname -r, the kernel release ('5.15.0-47-generic')."`           // uname -r: "5.15.0-47-generic" (OCSF: os.kernel_release, with the leaf removed)
	Version           string `json:"version,omitempty"            doc:"uname -v, the build string."`                                   // uname -v: build string
	Machine           string `json:"machine"                      doc:"uname -m, the hardware architecture ('x86_64', 'arm64')."`      // uname -m: hardware arch ("x86_64", "arm64")
	Processor         string `json:"processor,omitempty"          doc:"Made like uname -p: the same as machine on Linux and Darwin."`  // uname -p synthesis: same as Machine on Linux/Darwin
	OS                string `json:"os,omitempty"                 doc:"Made like uname -o: 'GNU/Linux' on Linux, 'Darwin' on Darwin."` // uname -o synthesis: "GNU/Linux" on Linux, "Darwin" on Darwin (OCSF: os.type)
	RosettaTranslated bool   `json:"rosetta_translated,omitempty" doc:"macOS only. True if the process runs under Rosetta 2."`         // macOS only: true when process is under Rosetta 2
}

// Key is the kernel collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"kernel",
	collector.CategorySystem,
	collect,
	collector.ContentReads(contentReads),
	collector.Unprivileged(),
)

// collect reads the fact with the variant for the family of src, which reads
// the host through src: on Linux the files under /proc/sys/kernel and uname
// -m, on macOS sysctl. Thus a fake host gives the collector its kernel.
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

// field is the first line of b, with its white space trimmed.
func field(
	b []byte,
) string {
	line, _, _ := strings.Cut(string(b), "\n")

	return strings.TrimSpace(line)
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
