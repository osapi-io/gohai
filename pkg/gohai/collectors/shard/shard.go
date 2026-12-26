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

// Package shard derives a deterministic shard seed from stable host
// identity. On Linux it hashes the machine name and the machine ID; on
// macOS, the machine name, the hardware serial and the IOPlatformUUID. It
// takes the first 7 hex chars of the SHA-256 digest as an integer, so the
// same host always maps to the same bucket. Ohai's shard plugin uses MD5
// when FIPS is off, which is not a FIPS 140-3 approved algorithm, so the
// seeds differ from Ohai's.
package shard

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostname"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/machineid"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the derived shard seed.
type Info struct {
	Seed int `json:"seed" doc:"The first 7 hex characters of the SHA-256 of the inputs, read as a base-16 integer. A reboot does not change it. A reinstall of Linux makes a new machine ID, and so a new seed."`
	// Inputs names the sources that went into Seed. On Linux it is
	// machinename and machine_id. On macOS it is machinename, then serial
	// and uuid when the host has them.
	Inputs []string `json:"inputs" doc:"The sources that went into seed. On Linux it is machinename and machine_id. On macOS it is machinename, then serial and uuid when the host has them."`
}

// newInfo is the Info of a seed made from machinename, serial and uuid.
func newInfo(
	machinename string,
	serial string,
	uuid string,
) *Info {
	inputs := []string{"machinename"}
	if serial != "" {
		inputs = append(inputs, "serial")
	}
	if uuid != "" {
		inputs = append(inputs, "uuid")
	}

	return &Info{Seed: computeSeed(machinename + serial + uuid), Inputs: inputs}
}

// Key is the shard collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"shard",
	collector.CategorySystem,
	collect,
	// It depends on hostname, for the machine name, and machine_id, for the
	// machine ID of Linux.
	collector.DependsOn(hostname.Key, machineid.Key),
	// It reads nothing that only root can read: each user can read the
	// machine ID, the machine name, and the serial and UUID of macOS.
	collector.Unprivileged(),
)

// collect reads the fact with the variant for the family of src, which reads
// the host through src: its filesystem, its commands and its clock.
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

// ErrNoMachineName is the error of Collect when the hostname collector gave
// no machine name, such as when it failed. A seed without the machine name is
// the same on each host that lost it, so shard gives none.
var ErrNoMachineName = errors.New("shard: the hostname collector gave no machine name")

// getMachineName extracts the raw hostname from the hostname prior. It is
// ErrNoMachineName when the prior has none, and the error of From for a
// hostname fact that does not read as a *hostname.Info.
func getMachineName(
	prior collector.FactReader,
) (string, error) {
	info, err := hostname.Key.From(prior)
	if err != nil {
		return "", err
	}
	if info == nil || strings.TrimSpace(info.MachineName) == "" {
		return "", ErrNoMachineName
	}
	return info.MachineName, nil
}

// computeSeed hashes data, the sources joined with no separator, with
// SHA-256, and reads the first 7 hex chars as a base-16 integer.
func computeSeed(
	data string,
) int {
	h := sha256.Sum256([]byte(data))
	// The first 7 hex digits of the digest, as Ohai takes them: its top
	// 28 bits.
	return int(binary.BigEndian.Uint32(h[:4]) >> 4)
}
