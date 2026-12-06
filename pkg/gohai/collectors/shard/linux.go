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

package shard

import (
	"context"
	"errors"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/machineid"
)

// machineIDFiles are the files of machine_id that each user can read:
// systemd's, then the dbus one of hosts before systemd. The DMI product
// UUID, the last fallback of machine_id, is not one: only root can read
// it, so a run as a different user would seed from a different ID.
var machineIDFiles = map[string]bool{
	"/etc/machine-id":          true,
	"/var/lib/dbus/machine-id": true,
}

// ErrNoMachineID is the error of Collect on Linux when machine_id gave no
// ID from /etc/machine-id or /var/lib/dbus/machine-id. A seed from the
// machine name alone would put the host in a different shard once it has
// a machine ID, so shard gives none, as Ohai gives none when it cannot
// read its inputs.
var ErrNoMachineID = errors.New(
	"shard: machine_id gave no ID from /etc/machine-id or /var/lib/dbus/machine-id",
)

// linux computes a shard seed from machinename + machine ID.
type linux struct {
	base
}

// newLinux returns a Linux variant.
func newLinux() *linux {
	return &linux{}
}

// Collect derives the shard seed from the hostname and machine_id prior
// results. It is ErrNoMachineName or ErrNoMachineID, and no seed, when one
// of them is missing.
func (l *linux) Collect(
	_ context.Context,
	prior collector.PriorResults,
) (any, error) {
	machinename, err := getMachineName(prior)
	if err != nil {
		return nil, err
	}
	info, ok := collector.GetDep[*machineid.Info](prior, "machine_id")
	if !ok || info == nil || info.ID == "" || !machineIDFiles[info.Source] {
		return nil, ErrNoMachineID
	}

	return &Info{
		Seed:   computeSeed(machinename + info.ID),
		Inputs: []string{"machinename", "machine_id"},
	}, nil
}
