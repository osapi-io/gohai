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

package pci

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// darwin returns no fact, as each collector does on a platform it does not
// support. macOS exposes PCI topology through IOKit (reachable via
// `ioreg -p IODeviceTree -c IOPCIDevice -l`), but Ohai's pci plugin is
// linux-only and the shape it emits is built around Linux's sysfs and lspci
// model, so gohai has the same scope.
type darwin struct {
	base
}

// newDarwin returns a Darwin variant.
func newDarwin() *darwin {
	return &darwin{}
}

// Collect returns no fact on macOS.
func (d *darwin) Collect(
	_ context.Context,
	_ collector.PriorResults,
) (any, error) {
	return nil, collector.ErrUnsupported
}
