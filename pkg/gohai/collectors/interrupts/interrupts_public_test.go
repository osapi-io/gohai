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

package interrupts_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/interrupts"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// twoCPUInterrupts is a typical 2-CPU /proc/interrupts excerpt containing
// numeric IRQs with full type/vector/device fields and non-numeric labels.
var twoCPUInterrupts = []byte(
	"           CPU0       CPU1\n" +
		"  0:         46          0   IO-APIC    2-edge      timer\n" +
		"  9:          0          0   ACPI   9-fasteoi   acpi\n" +
		"NMI:          0          0   Non-maskable interrupts\n" +
		"ERR:          0\n",
)

type InterruptsPublicTestSuite struct {
	suite.Suite
}

func TestInterruptsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(InterruptsPublicTestSuite))
}

func (s *InterruptsPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*interrupts.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*interrupts.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*interrupts.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*interrupts.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*interrupts.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(interrupts.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := interrupts.NewWith(source.Sources{Family: tt.detect})
			s.Equal("interrupts", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *InterruptsPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		setupFS      func() avfs.VFS
		validateFunc func(any, error)
	}{
		{
			name:    "linux: two-cpu with numeric and non-numeric IRQs",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/interrupts", twoCPUInterrupts, fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{Number: "0", Type: "IO-APIC", Device: "timer", CountsPerCPU: []int64{46, 0}},
					{Number: "9", Type: "ACPI", Device: "acpi", CountsPerCPU: []int64{0, 0}},
					{Number: "NMI", Type: "Non-maskable interrupts", CountsPerCPU: []int64{0, 0}},
					{Number: "ERR", CountsPerCPU: []int64{0, 0}},
				}, info.IRQs)
			},
		},
		{
			name:    "linux: a line over 64 KiB keeps the IRQs after it",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				content := "           CPU0\n" +
					"  0:         46   IO-APIC   2-edge      " + strings.Repeat("x", 70000) + "\n" +
					"  1:          5   IO-APIC   1-edge      i8042\n"
				s.Require().
					NoError(f.WriteFile("/proc/interrupts", []byte(content), fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Require().Len(info.IRQs, 2)
				s.Equal("1", info.IRQs[1].Number)
				s.Equal("i8042", info.IRQs[1].Device)
			},
		},
		{
			name:    "linux: empty /proc/interrupts yields empty list",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile("/proc/interrupts", []byte{}, fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{}, info.IRQs)
			},
		},
		{
			name:    "linux: /proc/interrupts absent returns empty list",
			variant: "linux",
			setupFS: func() avfs.VFS { return memfs.New() },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{}, info.IRQs)
			},
		},
		{
			name:    "linux: permission denied propagates error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.ReadError(
					memfs.New(),
					errors.New("permission denied"),
					"/proc/interrupts",
				)
			},
			validateFunc: func(got any, err error) {
				s.EqualError(err, "read /proc/interrupts: permission denied")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a count that is not a number ends the counts, and the other lines stay",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile("/proc/interrupts",
					[]byte(
						"           CPU0       CPU1\n"+
							"XYZ:          5   text after one count\n"+
							"  0:         46          0   IO-APIC   2-edge      timer\n",
					),
					fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{Number: "XYZ", Type: "text after one count", CountsPerCPU: []int64{5, 0}},
					{Number: "0", Type: "IO-APIC", Device: "timer", CountsPerCPU: []int64{46, 0}},
				}, info.IRQs)
			},
		},
		{
			name:    "linux: arm64 GIC lines have a trigger word between the hwirq and the device",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile("/proc/interrupts",
					[]byte(
						"           CPU0       CPU1\n"+
							" 11:      12345      23456     GICv3  27 Level     arch_timer\n"+
							" 14:          0          0     GICv3  33 Edge      uart-pl011, serial\n"+
							"IPI0:       100        200       Rescheduling interrupts\n",
					),
					fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{
						Number:       "11",
						Type:         "GICv3",
						Device:       "arch_timer",
						CountsPerCPU: []int64{12345, 23456},
					},
					{
						Number:       "14",
						Type:         "GICv3",
						Device:       "uart-pl011, serial",
						CountsPerCPU: []int64{0, 0},
					},
					{
						Number:       "IPI0",
						Type:         "Rescheduling interrupts",
						CountsPerCPU: []int64{100, 200},
					},
				}, info.IRQs)
			},
		},
		{
			name:    "linux: kernels before 4.x print the trigger in the chip and no hwirq",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile("/proc/interrupts",
					[]byte(
						"           CPU0       CPU1\n"+
							"  0:         10          2   IO-APIC-edge      timer\n"+
							" 16:          5          0   IO-APIC-fasteoi   ehci_hcd:usb1\n"+
							" 24:          0          0   PCI-MSI-edge      eth0\n",
					),
					fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{
						Number:       "0",
						Type:         "IO-APIC-edge",
						Device:       "timer",
						CountsPerCPU: []int64{10, 2},
					},
					{
						Number:       "16",
						Type:         "IO-APIC-fasteoi",
						Device:       "ehci_hcd:usb1",
						CountsPerCPU: []int64{5, 0},
					},
					{
						Number:       "24",
						Type:         "PCI-MSI-edge",
						Device:       "eth0",
						CountsPerCPU: []int64{0, 0},
					},
				}, info.IRQs)
			},
		},
		{
			name:    "linux: line without colon is skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile(
					"/proc/interrupts",
					[]byte(
						"           CPU0\n  0:        10   IO-APIC   2-edge   timer\nno colon here\n",
					),
					fs.FileMode(0o444),
				))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{Number: "0", Type: "IO-APIC", Device: "timer", CountsPerCPU: []int64{10}},
				}, info.IRQs)
			},
		},
		{
			name:    "linux: numeric IRQ with only type (no vector or device)",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile("/proc/interrupts",
					[]byte("           CPU0\n  7:          0   IO-APIC\n"),
					fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{Number: "7", Type: "IO-APIC", CountsPerCPU: []int64{0}},
				}, info.IRQs)
			},
		},
		{
			name:    "linux: numeric IRQ with type and vector but no device",
			variant: "linux",
			setupFS: func() avfs.VFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc", 0o755))
				s.Require().NoError(f.WriteFile("/proc/interrupts",
					[]byte("           CPU0\n  8:          3   IO-APIC   8-edge\n"),
					fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*interrupts.Info)
				s.Require().True(ok)
				s.Equal([]interrupts.IRQ{
					{Number: "8", Type: "IO-APIC", CountsPerCPU: []int64{3}},
				}, info.IRQs)
			},
		},
		{
			name:    "darwin: unsupported",
			variant: "darwin",
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real /proc/interrupts",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				irqs := got.(*interrupts.Info).IRQs
				s.Len(irqs, 40)
				s.Equal("10", irqs[0].Number)
				s.Equal([]int64{60516687, 27718224}, irqs[0].CountsPerCPU)
				s.Equal("GICv3", irqs[0].Type)
				s.Equal("arch_timer", irqs[0].Device)
				s.Equal("Err", irqs[len(irqs)-1].Number)
				s.Equal([]int64{0, 0}, irqs[len(irqs)-1].CountsPerCPU)
			},
		},
		{
			name:    "debian-13: the real /proc/interrupts",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				irqs := got.(*interrupts.Info).IRQs
				s.Len(irqs, 40)
				s.Equal("10", irqs[0].Number)
				s.Equal([]int64{25086722, 21418401}, irqs[0].CountsPerCPU)
				s.Equal("GICv3", irqs[0].Type)
				s.Equal("arch_timer", irqs[0].Device)
				s.Equal("Err", irqs[len(irqs)-1].Number)
				s.Equal([]int64{0, 0}, irqs[len(irqs)-1].CountsPerCPU)
			},
		},
		{
			name:    "fedora-42: the real /proc/interrupts",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				irqs := got.(*interrupts.Info).IRQs
				s.Len(irqs, 35)
				s.Equal("10", irqs[0].Number)
				s.Equal([]int64{32436462, 29285115}, irqs[0].CountsPerCPU)
				s.Equal("GICv3", irqs[0].Type)
				s.Equal("arch_timer", irqs[0].Device)
				s.Equal("Err", irqs[len(irqs)-1].Number)
				s.Equal([]int64{0, 0}, irqs[len(irqs)-1].CountsPerCPU)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/interrupts",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				irqs := got.(*interrupts.Info).IRQs
				s.Len(irqs, 40)
				s.Equal("10", irqs[0].Number)
				s.Equal([]int64{21815164, 19942781}, irqs[0].CountsPerCPU)
				s.Equal("GICv3", irqs[0].Type)
				s.Equal("arch_timer", irqs[0].Device)
				s.Equal("Err", irqs[len(irqs)-1].Number)
				s.Equal([]int64{0, 0}, irqs[len(irqs)-1].CountsPerCPU)
			},
		},
		{
			name:    "macos-26.5: unsupported on the real host",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Nil(got)
				s.ErrorIs(err, collector.ErrUnsupported)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = interrupts.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = interrupts.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = interrupts.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     sourcetest.FS(s.T(), nil),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
