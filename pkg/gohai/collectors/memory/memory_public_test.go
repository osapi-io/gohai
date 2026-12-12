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

package memory_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/memory"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type MemoryPublicTestSuite struct {
	suite.Suite
}

func TestMemoryPublicTestSuite(t *testing.T) {
	suite.Run(t, new(MemoryPublicTestSuite))
}

func (s *MemoryPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		real         bool // New, on the real host
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*memory.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*memory.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*memory.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*memory.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				s.Equal("*memory.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				// New picks the variant for the host the test runs on.
				darwin := fmt.Sprintf("%T", c) == "*memory.darwin"
				s.Equal(runtime.GOOS == "darwin", darwin)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := memory.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = memory.New()
			}
			s.Equal("memory", c.Name())
			s.Equal("hardware", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *MemoryPublicTestSuite) TestCollect() {
	const meminfo = `MemTotal:        1000 kB
MemFree:          200 kB
MemAvailable:     600 kB
Buffers:           10 kB
Cached:           100 kB
SwapCached:         5 kB
Active:           300 kB
Inactive:         150 kB
Active(anon):     120 kB
Inactive(anon):    30 kB
Active(file):     180 kB
Inactive(file):   121 kB
Unevictable:        1 kB
Dirty:              2 kB
Writeback:          3 kB
WritebackTmp:       4 kB
AnonPages:         50 kB
Mapped:            60 kB
Shmem:             70 kB
KReclaimable:      41 kB
Slab:              80 kB
SReclaimable:      40 kB
SUnreclaim:        39 kB
KernelStack:        6 kB
PageTables:         7 kB
NFS_Unstable:       8 kB
Bounce:             9 kB
CommitLimit:      900 kB
Committed_AS:     800 kB
VmallocTotal:     100 kB
VmallocUsed:       20 kB
VmallocChunk:      31 kB
Percpu:            11 kB
HighTotal:         12 kB
HighFree:          13 kB
LowTotal:          14 kB
LowFree:           15 kB
AnonHugePages:     16 kB
HugePages_Total:     9
HugePages_Free:      4
HugePages_Rsvd:      2
HugePages_Surp:      1
Hugepagesize:    2048 kB
Hugetlb:         4096 kB
DirectMap4k:      100 kB
DirectMap2M:      200 kB
DirectMap1G:      300 kB
SwapTotal:        400 kB
SwapFree:         100 kB
no colon here
Broken:
NotANumber:       abc kB
`
	const vmStat = `Mach Virtual Memory Statistics: (page size of 4096 bytes)
Pages free:                               10.
Pages active:                             20.
Pages inactive:                           30.
Pages speculative:                         5.
Pages wired down:                         40.
Pages stored in compressor:                6.
no colon line
Pages bogus:                         lots.
`
	const swapUsage = "total = 2048.00M  used = 512.00M  free = 1536.00M  (encrypted)\n"
	const kb = 1024

	is := func(check func(*memory.Info)) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			info, ok := got.(*memory.Info)
			s.Require().True(ok)
			check(info)
		}
	}
	// An error gives no fact.
	fails := func(msg string) func(any, error) {
		return func(got any, err error) {
			s.ErrorContains(err, msg)
			s.Exactly(nil, got)
		}
	}
	tests := []struct {
		name    string
		variant string
		files   map[string]string
		runner  sourcetest.Commands
		host    string // a real host, as sourcetest.Host reads it

		validateFunc func(any, error)
	}{
		{
			name:    "linux: every field of /proc/meminfo",
			variant: "linux",
			files:   map[string]string{"/proc/meminfo": meminfo},
			validateFunc: is(func(i *memory.Info) {
				// Each key has its own value, so a field that reads the
				// wrong key fails. Cached includes SReclaimable, as in
				// gopsutil, and Used is Total less Available.
				s.Equal(&memory.Info{
					Total:        1000 * kb,
					Available:    600 * kb,
					Used:         400 * kb,
					UsedPercent:  40,
					Free:         200 * kb,
					Active:       300 * kb,
					Inactive:     150 * kb,
					ActiveAnon:   120 * kb,
					InactiveAnon: 30 * kb,
					ActiveFile:   180 * kb,
					InactiveFile: 121 * kb,
					Unevictable:  1 * kb,
					Buffers:      10 * kb,
					Cached:       140 * kb,
					Dirty:        2 * kb,
					WriteBack:    3 * kb,
					WriteBackTmp: 4 * kb,
					Shared:       70 * kb,
					Mapped:       60 * kb,
					Slab:         80 * kb,
					SReclaimable: 40 * kb,
					SUnreclaim:   39 * kb,
					KReclaimable: 41 * kb,
					PageTables:   7 * kb,
					KernelStack:  6 * kb,
					PerCPU:       11 * kb,
					HighTotal:    12 * kb,
					HighFree:     13 * kb,
					LowTotal:     14 * kb,
					LowFree:      15 * kb,
					NFSUnstable:  8 * kb,
					Bounce:       9 * kb,
					AnonPages:    50 * kb,
					Shmem:        70 * kb,
					CommitLimit:  900 * kb,
					CommittedAS:  800 * kb,
					VmallocTotal: 100 * kb,
					VmallocUsed:  20 * kb,
					VmallocChunk: 31 * kb,
					HugePages: &memory.Hugepages{
						Total: 9, Free: 4, Reserved: 2, Surplus: 1, Size: 2048 * kb,
						AnonHugePages: 16 * kb, Hugetlb: 4096 * kb,
					},
					DirectMap: &memory.DirectMap{Map4k: 100 * kb, Map2M: 200 * kb, Map1G: 300 * kb},
					Swap: &memory.Swap{
						Total:       400 * kb,
						Used:        300 * kb,
						Free:        100 * kb,
						UsedPercent: 75,
						Cached:      5 * kb,
					},
				}, i)
			}),
		},
		{
			name:    "linux: a line over 64 KiB keeps the fields after it",
			variant: "linux",
			files: map[string]string{
				"/proc/meminfo": "Junk: " + strings.Repeat("x", 70000) + "\nMemTotal: 1000 kB\n",
			},
			validateFunc: is(func(i *memory.Info) {
				s.Equal(uint64(1000*kb), i.Total)
			}),
		},
		{
			name:    "darwin: a vm_stat line over 64 KiB keeps the lines after it",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				"sysctl -n hw.memsize": "409600\n",
				"vm_stat": "Junk: " + strings.Repeat(
					"x",
					70000,
				) + "\nPages free: 10.\n",
				"sysctl -n vm.swapusage": swapUsage,
			}},
			validateFunc: is(func(i *memory.Info) {
				s.Equal(uint64(10*4096), i.Free)
			}),
		},
		{
			name:    "linux: an old kernel with no MemAvailable",
			variant: "linux",
			files: map[string]string{"/proc/meminfo": "MemTotal: 1000 kB\nMemFree: 200 kB\n" +
				"Cached: 100 kB\nSReclaimable: 50 kB\n"},
			validateFunc: is(func(i *memory.Info) {
				// Cached plus Free.
				s.Equal(uint64(350*kb), i.Available)
				s.Equal(uint64(650*kb), i.Used)
				s.Nil(i.HugePages)
				s.Nil(i.DirectMap)
				s.Nil(i.Swap)
			}),
		},
		{
			name:    "linux: no MemTotal",
			variant: "linux",
			files:   map[string]string{"/proc/meminfo": "MemFree: 200 kB\n"},
			validateFunc: is(func(i *memory.Info) {
				s.Zero(i.Used)
				s.Zero(i.UsedPercent)
			}),
		},
		{
			name:         "linux: no /proc/meminfo",
			variant:      "linux",
			validateFunc: fails("read /proc/meminfo"),
		},
		{
			name:    "linux: more swap free than swap total",
			variant: "linux",
			files: map[string]string{"/proc/meminfo": "MemTotal: 1000 kB\n" +
				"SwapTotal: 100 kB\nSwapFree: 200 kB\n"},
			validateFunc: is(func(i *memory.Info) {
				s.Equal(&memory.Swap{Total: 100 * kb, Free: 100 * kb}, i.Swap)
			}),
		},
		{
			name:    "darwin: hw.memsize, vm_stat and vm.swapusage",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				"sysctl -n hw.memsize":   "409600\n",
				"vm_stat":                vmStat,
				"sysctl -n vm.swapusage": swapUsage,
			}},
			validateFunc: is(func(i *memory.Info) {
				s.Equal(uint64(409600), i.Total)
				s.Equal(uint64(10*4096), i.Free)
				s.Equal(uint64(20*4096), i.Active)
				s.Equal(uint64(30*4096), i.Inactive)
				s.Equal(uint64(40*4096), i.Wired)
				s.Equal(uint64(5*4096), i.Speculative)
				s.Equal(uint64(6*4096), i.Compressed)
				// Free plus inactive, as in gopsutil.
				s.Equal(uint64(40*4096), i.Available)
				s.Equal(uint64(409600-40*4096), i.Used)
				s.Equal(&memory.Swap{
					Total: 2048 << 20, Used: 512 << 20, Free: 1536 << 20, UsedPercent: 25,
				}, i.Swap)
			}),
		},
		{
			name:    "darwin: vm_stat fails",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{"sysctl -n hw.memsize": "409600\n"},
			},
			validateFunc: fails("vm_stat: exec vm_stat: not found"),
		},
		{
			name:    "darwin: vm.swapusage fails",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{"sysctl -n hw.memsize": "409600\n", "vm_stat": vmStat},
			},
			validateFunc: fails("sysctl vm.swapusage"),
		},
		{
			name:    "darwin: more available than the total, and no swap",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				"sysctl -n hw.memsize":   "1\n",
				"vm_stat":                vmStat,
				"sysctl -n vm.swapusage": "total = 0.00M  used = 0.00M  free = 0.00M\n",
			}},
			validateFunc: is(func(i *memory.Info) {
				s.Zero(i.Used)
				s.Nil(i.Swap)
			}),
		},
		{
			name:    "darwin: a swap figure that is not a number, or too large, is left out",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				"sysctl -n hw.memsize": "409600\n",
				"vm_stat":              vmStat,
				// 1.2.3 does not parse, and 400 nines parse as +Inf with an
				// error, which a uint64 would hold as a large number.
				"sysctl -n vm.swapusage": "total = 3.00M  used = 1.2.3M  free = 2.00M  used = " +
					strings.Repeat("9", 400) + "M\n",
			}},
			validateFunc: is(func(i *memory.Info) {
				s.Require().NotNil(i.Swap)
				s.Equal(uint64(3<<20), i.Swap.Total)
				s.Zero(i.Swap.Used)
				s.Equal(uint64(2<<20), i.Swap.Free)
			}),
		},
		{
			name:    "darwin: hw.memsize fails",
			variant: "darwin",
			runner: sourcetest.Commands{
				Err: map[string]error{"sysctl -n hw.memsize": errors.New("boom")},
			},
			validateFunc: fails("sysctl hw.memsize: boom"),
		},
		{
			name:    "darwin: hw.memsize is not a number",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{"sysctl -n hw.memsize": "lots\n"},
			},
			validateFunc: fails("sysctl hw.memsize"),
		},
		{
			name:    "ubuntu-24.04: the real /proc/meminfo",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*memory.Info)
				s.Equal(uint64(2044682240), info.Total)
				s.Equal(uint64(303058944), info.Free)
				s.Equal(uint64(1658654720), info.Available)
				s.Equal(uint64(78532608), info.Buffers)
				s.Equal(info.Total-info.Available, info.Used)
			},
		},
		{
			name:    "debian-13: the real /proc/meminfo",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*memory.Info)
				s.Equal(uint64(2065895424), info.Total)
				s.Equal(uint64(1335140352), info.Free)
				s.Equal(uint64(1779130368), info.Available)
				s.Equal(uint64(82579456), info.Buffers)
				s.Equal(info.Total-info.Available, info.Used)
			},
		},
		{
			name:    "fedora-42: the real /proc/meminfo",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*memory.Info)
				s.Equal(uint64(2041815040), info.Total)
				s.Equal(uint64(826662912), info.Free)
				s.Equal(uint64(1720266752), info.Available)
				s.Equal(uint64(5648384), info.Buffers)
				s.Equal(info.Total-info.Available, info.Used)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/meminfo",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*memory.Info)
				s.Equal(uint64(2061770752), info.Total)
				s.Equal(uint64(1037160448), info.Free)
				s.Equal(uint64(1708670976), info.Available)
				s.Equal(uint64(1261568), info.Buffers)
				s.Equal(info.Total-info.Available, info.Used)
			},
		},
		{
			name:    "macos-26.5: the real sysctl, vm_stat and swap usage",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*memory.Info)
				s.Equal(uint64(34359738368), info.Total)
				s.Equal(uint64(4211*16384), info.Free)
				s.Equal(uint64(698974*16384), info.Inactive)
				s.Equal(info.Free+info.Inactive, info.Available)
				s.Require().NotNil(info.Swap)
				s.Equal(uint64(6144*1024*1024), info.Swap.Total)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = memory.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = memory.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     sourcetest.FS(s.T(), tt.files),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = memory.NewWith(
					source.Sources{
						Family: family.Darwin,
						Exec:   tt.runner.Runner(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}

func (s *MemoryPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "macOS runs vm_stat",
			detect: "darwin",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Commands, "vm_stat")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := memory.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
