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

// Package zpools reports ZFS pool status by running
//
//	zpool list -H -o name,size,alloc,free,health,altroot,fragmentation,dedupratio
//
// Both Linux and macOS can host ZFS (OpenZFS), so both variants run zpool
// when available.
package zpools

import (
	"context"
	"fmt"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Pool holds the attributes of a single ZFS pool.
type Pool struct {
	// Name is the pool name.
	Name string `json:"name"`
	// Size is the total pool size as reported by zpool (e.g. "1.82T").
	// Empty when zpool reports "-".
	Size string `json:"size,omitempty"`
	// Alloc is the amount of storage space allocated (e.g. "672G").
	// Empty when zpool reports "-".
	Alloc string `json:"alloc,omitempty"`
	// Free is the amount of unallocated storage space (e.g. "1.17T").
	// Empty when zpool reports "-".
	Free string `json:"free,omitempty"`
	// Health is the pool health status: "ONLINE", "DEGRADED", "FAULTED",
	// "OFFLINE", "REMOVED", or "UNAVAIL".
	Health string `json:"health,omitempty"`
	// Altroot is the alternate root directory for the pool.
	// Empty when none is set (zpool reports "-").
	Altroot string `json:"altroot,omitempty"`
	// Fragmentation is the percent of the free space of the pool that is in
	// small pieces (e.g. "12%"). Empty when zpool reports "-".
	Fragmentation string `json:"fragmentation,omitempty"`
	// Dedupratio is the ratio of deduplication of the pool (e.g. "1.00x").
	// Empty when zpool reports "-".
	Dedupratio string `json:"dedupratio,omitempty"`
}

// Info holds the list of ZFS pools found on the host.
type Info struct {
	Pools []Pool `json:"pools" doc:"The list of ZFS pools from zpool list."`
}

// Key is the zpools collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"zpools",
	collector.CategoryLinux,
	collect,
	collector.OptIn(),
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

// zpoolArgs are the arguments passed to zpool to enumerate pools.
// -H suppresses the header; -o selects exactly the fields we want.
var zpoolArgs = []string{
	"list",
	"-H",
	"-o",
	"name,size,alloc,free,health,altroot,fragmentation,dedupratio",
}

// sanitize converts "-" (zpool's "not available" sentinel) to empty
// string so consumers don't have to special-case the sentinel.
func sanitize(
	v string,
) string {
	if v == "-" {
		return ""
	}
	return v
}

// parseZpoolList parses the tab-separated output of
// `zpool list -H -o name,size,alloc,free,health,altroot,fragmentation,dedupratio`.
// Lines that don't have exactly 8 tab-separated fields are skipped.
func parseZpoolList(
	out []byte,
) []Pool {
	pools := []Pool{}
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB and drops every line after it.
	for rawLine := range strings.Lines(string(out)) {
		line := strings.TrimRight(rawLine, "\r\n")
		fields := strings.Split(line, "\t")
		if len(fields) != 8 {
			continue
		}
		pools = append(pools, Pool{
			Name:          fields[0],
			Size:          sanitize(fields[1]),
			Alloc:         sanitize(fields[2]),
			Free:          sanitize(fields[3]),
			Health:        sanitize(fields[4]),
			Altroot:       sanitize(fields[5]),
			Fragmentation: sanitize(fields[6]),
			Dedupratio:    sanitize(fields[7]),
		})
	}
	return pools
}

// collectPools runs `zpool list` and parses the output. If zpool is
// not on the host, ZFS is not installed, and it returns an empty list.
// A failed zpool run is an error.
func collectPools(
	ctx context.Context,
	exec source.Runner,
) (*Info, error) {
	out, err := exec.Execute(ctx, "zpool", zpoolArgs...)
	if err != nil {
		// zpool is not installed: ZFS is not on this host.
		if collector.Absent(err) {
			return &Info{Pools: []Pool{}}, nil
		}
		return nil, fmt.Errorf("zpool list: %w", err)
	}
	return &Info{Pools: parseZpoolList(out)}, nil
}
