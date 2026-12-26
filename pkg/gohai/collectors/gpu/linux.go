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

package gpu

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/internal/pcidev"
)

// drmDir has a link for each DRM device; cardN links to its PCI device.
const drmDir = "/sys/class/drm"

// pciAddressRE is a PCI address in the path of a card's link.
var pciAddressRE = pattern.New(`^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-9a-fA-F]$`)

// linux lists the graphics cards of /sys/class/drm through FS: each
// cardN, its PCI address from where its link goes, and the vendor and
// model of that PCI device.
type linux struct {
	base

	FS avfs.VFS
}

// newLinux returns a Linux variant that reads the host's sysfs.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm()}
}

// ContentReads are what l reads on a host with content, past what it reads
// on the empty host: the PCI device of each card, and pci.ids for the names
// of its vendor and model.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{
		Files: []string{
			"/sys/bus/pci/devices",
			"/usr/share/hwdata/pci.ids",
			"/usr/share/hwdata/pci.ids.gz",
			"/usr/share/misc/pci.ids",
			"/usr/share/misc/pci.ids.gz",
		},
	}
}

// Collect returns the GPU Info.
func (l *linux) Collect(
	_ context.Context,
	_ collector.PriorResults,
) (any, error) {
	info := &Info{}
	entries, err := l.FS.ReadDir(drmDir)
	if collector.Absent(err) {
		return info, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", drmDir, err)
	}
	var db *pcidev.DB
	var errs []error
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, "card") || strings.Contains(n, "-") {
			continue
		}
		// Each card of /sys/class/drm is a link to its device. An entry
		// that is not a link has no device to read. A link that cannot be
		// read is an error, and the other cards are kept with it.
		if e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		target, err := l.FS.Readlink(drmDir + "/" + n)
		if err != nil {
			errs = append(errs, fmt.Errorf("read link %s/%s: %w", drmDir, n, err))

			continue
		}
		address := ""
		for _, part := range strings.Split(path.Clean(target), "/") {
			if pciAddressRE.MatchString(part) {
				address = part
			}
		}
		if address == "" {
			continue
		}
		if db == nil {
			db = pcidev.LoadDB(l.FS)
		}
		card := Card{Address: address}
		if d, ok := pcidev.Read(l.FS, db, address); ok {
			card.Vendor, card.VendorID = d.VendorName, d.VendorID
			card.Model, card.DeviceID = d.ProductName, d.ProductID
		}
		info.Cards = append(info.Cards, card)
	}

	return info, errors.Join(errs...)
}
