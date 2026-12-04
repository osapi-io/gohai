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

package tc

import (
	"context"
	"fmt"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// linux collects traffic-control qdisc configuration on Linux hosts by
// running `tc -s qdisc show`. A host with no tc, such as one without
// iproute2's tc package, gives no fact, so its status is absent.
type linux struct {
	base

	Exec source.Runner
}

// newLinux returns a Linux variant wired to the production Executor.
func newLinux() *linux {
	return &linux{Exec: source.Commands()}
}

// Collect runs `tc -s qdisc show` and parses the output. With no Exec, or
// a host with no tc, it gives no fact. A failed run is an error. A tc
// that prints no qdiscs gives an empty list.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	if l.Exec == nil {
		return nil, nil
	}
	out, err := l.Exec.Execute(ctx, "tc", "-s", "qdisc", "show")
	if err != nil {
		if collector.Absent(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("tc -s qdisc show: %w", err)
	}
	return parseTCOutput(string(out)), nil
}
