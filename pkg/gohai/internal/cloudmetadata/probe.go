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

package cloudmetadata

import (
	"github.com/osapi-io/gohai/pkg/gohai/family"
)

// ProbeWithoutDMI reports whether a cloud collector asks its metadata
// service when the dmi fact is absent. dmi has no fact when it did not
// run, as when a caller asks for the cloud collector alone, and on macOS,
// which has no SMBIOS tables. Without dmi, only the metadata service can
// tell, so the collector asks it, except on macOS: a cloud that uses this
// rule has no macOS instances, so there is nothing to find there. EC2,
// which has macOS instances, does not use it, and always asks.
//
// fam is the collector's family, which wire.Wire sets from the
// collector's sources: the real host's in a run of gohai, and the fake
// host's for Key.NewWith. An empty fam, as from a filesystem with no
// os-release, is not macOS.
func ProbeWithoutDMI(
	fam string,
) bool {
	return fam != family.Darwin
}
