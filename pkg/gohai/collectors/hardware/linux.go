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

package hardware

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// linux has nothing to read. The hardware collector is Darwin-only, and
// matches Ohai's `darwin/hardware.rb` scope. Linux gets the same
// information from the dmi (identity), cpu and memory collectors.
type linux struct {
	base
}

// newLinux returns a Linux variant.
func newLinux() *linux {
	return &linux{}
}

// Collect returns collector.ErrUnsupported on Linux, so the status is
// unsupported and no fact is recorded.
func (l *linux) Collect(
	_ context.Context,
	_ collector.PriorResults,
) (any, error) {
	return nil, collector.ErrUnsupported
}
