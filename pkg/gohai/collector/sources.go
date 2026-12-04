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

package collector

import (
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/platform"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// IsDarwin reports whether a collector built from src takes its macOS
// variant, by Family.
func IsDarwin(
	src source.Sources,
) bool {
	return Family(src) == family.Darwin
}

// Family is src's family. When src names none, it is the family of src.FS's
// /etc/os-release, so that a fake filesystem and the variant agree. With no
// FS either, it is the real host's, through platform.Detect, which a test
// can swap.
func Family(
	src source.Sources,
) string {
	switch {
	case src.Family != "":
		return src.Family
	case src.FS != nil:
		return family.FromFS(src.FS)
	default:
		return platform.Detect()
	}
}
