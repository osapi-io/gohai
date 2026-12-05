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

// Package interrupts reports IRQ statistics and per-CPU event counts as
// found in /proc/interrupts on Linux.
package interrupts

import (
	"strconv"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// IRQ holds the statistics for a single interrupt line.
type IRQ struct {
	// Number is the IRQ identifier. Numeric for hardware IRQs ("0", "9"),
	// or a string label for architecture-defined entries ("NMI", "LOC",
	// "ERR", "MIS", etc.).
	Number string `json:"number"`
	// Type is the interrupt controller type (e.g. "IO-APIC", "PCI-MSI").
	// Empty for non-numeric IRQs that lack this field.
	Type string `json:"type,omitempty"`
	// Device is the driver/device name associated with this IRQ.
	// Empty for non-numeric IRQs.
	Device string `json:"device,omitempty"`
	// CountsPerCPU contains the event count for each CPU in CPU-index
	// order. The slice length equals the number of CPUs reported in
	// the /proc/interrupts header.
	CountsPerCPU []int64 `json:"counts_per_cpu"`
}

// Info holds all interrupt lines parsed from /proc/interrupts.
type Info struct {
	IRQs []IRQ `json:"irqs"`
}

// base holds the fields every OS variant has in common.
type base struct{}

// Name returns "interrupts".
func (base) Name() string { return "interrupts" }

// Category returns "linux".
func (base) Category() collector.Category { return collector.CategoryLinux }

// DefaultEnabled returns false, because interrupts is opt-in.
func (base) DefaultEnabled() bool { return false }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (base) Privilege() collector.Privilege { return collector.NoPrivilege() }

// Dependencies returns no dependencies.
func (base) Dependencies() []string { return nil }

// New returns the interrupts collector variant appropriate to the
// detected host OS.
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

// parseInterrupts parses the content of /proc/interrupts and returns an
// Info struct. The first line is the CPU header; subsequent lines are
// IRQ entries in the format:
//
//	<IRQ>: <count0> <count1> ... [type] [vector] [device]
//
// Non-numeric IRQ labels (NMI, LOC, ERR, MIS, …) may carry a type string
// in the trailing field but no vector or device.
func parseInterrupts(
	content []byte,
) *Info {
	irqs := []IRQ{}
	// The first line is the CPU header: "           CPU0       CPU1 ...".
	// strings.Lines, not a bufio.Scanner, which stops with no error at a
	// line over 64 KiB: a host with thousands of CPUs has such a line.
	cpuCount := -1
	for rawLine := range strings.Lines(string(content)) {
		line := strings.TrimRight(rawLine, "\r\n")
		if cpuCount < 0 {
			cpuCount = len(strings.Fields(line))
			continue
		}

		colonIdx := strings.Index(line, ":")
		if colonIdx < 0 {
			continue
		}

		number := strings.TrimSpace(line[:colonIdx])
		rest := line[colonIdx+1:]

		fields := strings.Fields(rest)

		// The counts end at the first field that is not a number: a line
		// can have fewer counts than CPUs, then its type or description.
		counts := make([]int64, cpuCount)
		extraStart := 0
		for extraStart < cpuCount && extraStart < len(fields) {
			v, err := strconv.ParseInt(fields[extraStart], 10, 64)
			if err != nil {
				break
			}
			counts[extraStart] = v
			extraStart++
		}

		irq := IRQ{
			Number:       number,
			CountsPerCPU: counts,
		}

		// Fields after the CPU counts are the chip, the hwirq, and the
		// device. On x86 the hwirq carries its trigger ("2-edge"). On arm64
		// the trigger is a word of its own ("27 Level"), which is not part
		// of the device. Kernels before 4.x on x86 print no hwirq: the
		// trigger is part of the chip ("IO-APIC-edge timer"), so the device
		// starts at the second word. For non-numeric IRQs the trailing
		// content is just a type label.
		extra := fields[extraStart:]
		isNumeric := isNumericIRQ(number)
		if isNumeric && len(extra) >= 1 {
			irq.Type = extra[0]
			device := 2
			if len(extra) > 1 && !isHwirq(extra[1]) {
				device = 1
			}
			if len(extra) > device && isTrigger(extra[device]) {
				device++
			}
			if len(extra) > device {
				irq.Device = strings.Join(extra[device:], " ")
			}
		} else if !isNumeric && len(extra) >= 1 {
			irq.Type = strings.Join(extra, " ")
		}

		irqs = append(irqs, irq)
	}

	return &Info{IRQs: irqs}
}

// isTrigger reports whether field is the trigger word that arm64 prints
// between the hwirq and the device.
func isTrigger(
	field string,
) bool {
	return field == "Level" || field == "Edge"
}

// isHwirq reports whether field is the hwirq word that newer kernels print
// after the chip: a number, alone ("27") or with its trigger ("2-edge").
func isHwirq(
	field string,
) bool {
	return field != "" && field[0] >= '0' && field[0] <= '9'
}

// isNumericIRQ reports whether the IRQ number string is a decimal integer.
func isNumericIRQ(
	number string,
) bool {
	_, err := strconv.ParseInt(number, 10, 64)
	return err == nil
}
