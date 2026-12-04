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

package extensiontest

import (
	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// SetRegistered makes the registered extensions that Problems reads list,
// and returns a func that puts gohai.Extensions back.
func SetRegistered(
	list ...collector.Extension,
) func() {
	registeredFn = func() []collector.Extension { return list }

	return func() { registeredFn = gohaiExtensions }
}

// SetSourceFS replaces the file system that Check reads the code from, and
// returns a func that puts it back.
func SetSourceFS(
	vfs avfs.VFS,
) func() {
	old := sourceFS
	sourceFS = vfs

	return func() { sourceFS = old }
}
