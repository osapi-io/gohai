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
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// darwin calls `system_profiler SPDisplaysDataType -json` through the
// shared Executor. Apple's output uses "sppci_"/"spdisplays_" prefixes
// on every key; we normalize them onto Card.
type darwin struct {
	Exec source.Runner
}

// newDarwin returns a Darwin variant wired to the production Executor.
func newDarwin() *darwin {
	return &darwin{Exec: source.Commands()}
}

// Collect shells out to system_profiler. A system_profiler that is not
// on the PATH gives an empty Info. A failed run or malformed JSON is an
// error.
func (d *darwin) Collect(
	ctx context.Context,
	_ collector.FactReader,
) (*Info, error) {
	info := &Info{}
	out, err := d.Exec.Execute(ctx, "system_profiler", "SPDisplaysDataType", "-json")
	if collector.Absent(err) {
		return info, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read displays: %w", err)
	}
	var payload struct {
		Displays []darwinDisplay `json:"SPDisplaysDataType"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, fmt.Errorf("parse system_profiler SPDisplaysDataType: %w", err)
	}
	for _, display := range payload.Displays {
		info.Cards = append(info.Cards, display.toCard())
	}
	return info, nil
}

// darwinDisplay mirrors the shape of each entry in the
// SPDisplaysDataType array. Unused keys (displays/connections) are
// left out on purpose: this collector reports the adapter, not the
// attached displays.
type darwinDisplay struct {
	Name   string `json:"_name"`
	Vendor string `json:"spdisplays_vendor"`
	Bus    string `json:"sppci_bus"`
	Model  string `json:"sppci_model"`
	Cores  string `json:"sppci_cores"`
	Metal  string `json:"spdisplays_mtlgpufamilysupport"`
}

// toCard lifts the darwin display payload onto Card. We strip Apple's
// "sppci_" / "spdisplays_" prefixes so consumers don't have to know
// system_profiler's naming convention.
func (d darwinDisplay) toCard() Card {
	c := Card{
		Vendor:      cleanSPValue(d.Vendor),
		Model:       d.Model,
		Address:     d.Bus,
		Bus:         cleanSPValue(d.Bus),
		MetalFamily: cleanSPValue(d.Metal),
	}
	if c.Model == "" {
		c.Model = d.Name
	}
	if n, err := strconv.Atoi(d.Cores); err == nil {
		c.Cores = n
	}
	return c
}

// cleanSPValue strips the Apple-ish `sppci_` / `spdisplays_` /
// `sppci_vendor_` prefixes system_profiler wraps human-readable values
// with. An unprefixed value passes through untouched.
func cleanSPValue(
	v string,
) string {
	for _, prefix := range []string{"sppci_vendor_", "spdisplays_", "sppci_"} {
		if strings.HasPrefix(v, prefix) {
			return strings.TrimPrefix(v, prefix)
		}
	}
	return v
}
