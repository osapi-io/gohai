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
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostname"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds the derived shard seed.
type Info struct {
	Seed int `json:"seed"`
	// Inputs names the sources that went into Seed. On Linux it is
	// machinename and machine_id. On macOS it is machinename, then serial
	// and uuid when the host has them.
	Inputs []string `json:"inputs"`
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

type base struct{}

func (base) Name() string                 { return "shard" }
func (base) Category() collector.Category { return collector.CategorySystem }

func (base) DefaultEnabled() bool { return true }

// Privilege returns NoPrivilege: each user can read the machine ID, the
// machine name, and the serial and UUID of macOS.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }

// Dependencies returns hostname, for the machine name, and machine_id, for
// the machine ID of Linux.
func (base) Dependencies() []string { return []string{"hostname", "machine_id"} }

// New returns the shard variant for the host OS.
func New() collector.Collector {
	return NewWith(source.Sources{})
}

// NewWith returns the variant for src's family, reading the host through
// src: its filesystem, its commands and its clock.
func NewWith(
	src source.Sources,
) collector.Collector {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src)
	}

	return wire.Wire(newLinux(), src)
}

// ErrNoMachineName is the error of Collect when the hostname collector gave
// no machine name, such as when it failed. A seed without the machine name is
// the same on each host that lost it, so shard gives none.
var ErrNoMachineName = errors.New("shard: the hostname collector gave no machine name")

// getMachineName extracts the raw hostname from the hostname prior. It is
// ErrNoMachineName when the prior has none.
func getMachineName(
	prior collector.PriorResults,
) (string, error) {
	info, ok := collector.GetDep[*hostname.Info](prior, "hostname")
	if !ok || info == nil || strings.TrimSpace(info.MachineName) == "" {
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
