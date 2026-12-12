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

package process_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/process"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type ProcessPublicTestSuite struct {
	suite.Suite
}

func TestProcessPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ProcessPublicTestSuite))
}

func (s *ProcessPublicTestSuite) TestNew() {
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
				s.Equal("*process.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*process.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*process.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*process.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*process.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				// New picks the variant for the host the test runs on.
				s.Equal(runtime.GOOS == "darwin", fmt.Sprintf("%T", c) == "*process.darwin")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := process.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = process.New()
			}
			s.Equal("process", c.Name())
			s.Equal("misc", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.False(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *ProcessPublicTestSuite) TestCollect() {
	started, err := time.ParseInLocation(
		"Mon Jan 2 15:04:05 2006",
		"Thu Nov 20 12:04:00 2026",
		time.Local,
	)
	s.Require().NoError(err)
	const psMain = "ps -ax -o pid=,ppid=,user=,state=,pcpu=,pmem=,rss=,time=,tty=,lstart="
	const psName = "ps -ax -o pid=,ucomm="
	const psArgs = "ps -ax -ww -o pid=,args="

	is := func(want *process.Info) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			s.Equal(want, got)
		}
	}
	// An error gives no snapshot.
	fails := func(msg string) func(any, error) {
		return func(got any, err error) {
			s.ErrorContains(err, msg)
			s.Exactly(nil, got)
		}
	}
	tests := []struct {
		name      string
		variant   string
		files     map[string]string
		failRead  []string
		runner    sourcetest.Commands
		cancelled bool   // the context is cancelled before Collect
		host      string // a real host, as sourcetest.Host reads it

		validateFunc func(any, error)
	}{
		{
			name:    "linux: /proc, with owners and start times",
			variant: "linux",
			files: map[string]string{
				"/proc/stat":      "cpu 1 2 3\nbtime 1700000000\n",
				"/proc/meminfo":   "MemFree: 1 kB\nMemTotal:        4096 kB\n",
				"/etc/passwd":     "root:x:0:0::/root:/bin/sh\nbad line\n",
				"/proc/1/stat":    "1 (my (proc)) S 0 1 1 0 -1 4194560 1 2 3 4 5 6 7 8 20 0 1 0 500 9 10\n",
				"/proc/1/status":  "Name:\tmy (proc)\nUid:\t0\t0\t0\t0\nVmRSS:\t    1024 kB\n",
				"/proc/1/cmdline": "/sbin/init\x00splash\x00",
				"/proc/42/stat":   "42 (kworker) R\n",
				"/proc/42/status": "Uid:\t1000\t1000\t1000\t1000\n",
				"/proc/99/status": "Uid:\t0\n",
				"/proc/77/stat":   "no parens here\n",
				"/proc/self/stat": "not a pid\n",
			},
			validateFunc: is(&process.Info{Count: 2, Processes: []process.Process{
				{
					PID: 1, Name: "my (proc)", State: "sleep", Owner: "root",
					CmdLine: "/sbin/init splash", CreationTime: 1700000005,
					CPUPercent: 1, RSS: 1024 * 1024, MemPercent: 25, CPUSeconds: 0.11,
				},
				// uid 1000 is not in /etc/passwd, so it is the owner.
				{PID: 42, Name: "kworker", Owner: "1000"},
			}}),
		},
		{
			name:    "linux: no boot time, no passwd, and no MemTotal keeps the CPU seconds",
			variant: "linux",
			files: map[string]string{
				"/proc/stat":    "cpu 1 2 3\n",
				"/proc/meminfo": "MemFree: 1 kB\n",
				"/proc/1/stat":  "1 (init) Z 0 1 1 0 -1 4194560 1 2 3 4 5 6 7 8 20 0 1 0 500 9 10\n",
			},
			validateFunc: is(&process.Info{Count: 1, Processes: []process.Process{
				{PID: 1, Name: "init", State: "zombie", CPUSeconds: 0.11},
			}}),
		},
		{
			name:    "linux: no /proc/stat",
			variant: "linux",
			files:   map[string]string{"/proc/5/stat": "5 (x) S 1\n"},
			validateFunc: is(&process.Info{Count: 1, Processes: []process.Process{
				{PID: 5, Name: "x", State: "sleep", ParentPID: 1},
			}}),
		},
		{
			name:    "linux: the terminal from tty_nr, the thread count and the open files",
			variant: "linux",
			files: map[string]string{
				// tty_nr is the fifth field after the name: major<<8 | minor,
				// with the high bits of minor above bit 19.
				"/proc/10/stat":   "10 (bash) S 1 10 10 34816\n", // 136:0
				"/proc/10/status": "Name:\tbash\nThreads:\t3\n",
				"/proc/10/fd/0":   "",
				"/proc/10/fd/1":   "",
				"/proc/11/stat":   "11 (vim) S 1 11 11 35075\n",   // 137:3
				"/proc/12/stat":   "12 (getty) S 1 12 12 1025\n",  // 4:1
				"/proc/13/stat":   "13 (agetty) S 1 13 13 1088\n", // 4:64
				"/proc/14/stat":   "14 (sh) S 1 14 14 1281\n",     // 5:1
				"/proc/15/stat":   "15 (cron) S 1 15 15 0\n",
				// 136:300; minor 300 needs the bits above bit 19.
				"/proc/16/stat": "16 (ssh) S 1 16 16 1083436\n",
			},
			validateFunc: is(&process.Info{Count: 7, Processes: []process.Process{
				{
					PID:       10,
					Name:      "bash",
					State:     "sleep",
					ParentPID: 1,
					TTY:       "pts/0",
					Threads:   3,
					OpenFiles: 2,
				},
				{PID: 11, Name: "vim", State: "sleep", ParentPID: 1, TTY: "pts/259"},
				{PID: 12, Name: "getty", State: "sleep", ParentPID: 1, TTY: "tty1"},
				{PID: 13, Name: "agetty", State: "sleep", ParentPID: 1, TTY: "ttyS0"},
				{PID: 14, Name: "sh", State: "sleep", ParentPID: 1},
				{PID: 15, Name: "cron", State: "sleep", ParentPID: 1},
				{PID: 16, Name: "ssh", State: "sleep", ParentPID: 1, TTY: "pts/300"},
			}}),
		},
		{
			name:    "linux: fields that are not numbers are left empty",
			variant: "linux",
			files: map[string]string{
				"/proc/stat":     "btime 1700000000\n",
				"/proc/1/stat":   "1 (init) S x 1 1 y -1 4194560 1 2 3 4 u s 7 8 20 0 1 0 z 9 10\n",
				"/proc/1/status": "VmRSS:\t lots kB\nThreads:\tsome\n",
			},
			validateFunc: is(&process.Info{Count: 1, Processes: []process.Process{
				{PID: 1, Name: "init", State: "sleep"},
			}}),
		},
		{
			name:    "linux: a btime that is not a number is an error",
			variant: "linux",
			files: map[string]string{
				"/proc/stat":   "btime 17000000x0\n",
				"/proc/1/stat": "1 (init) S 0\n",
			},
			validateFunc: fails("btime of /proc/stat: strconv.ParseInt"),
		},
		{
			name:         "linux: a /proc/stat that can't be read is an error",
			variant:      "linux",
			failRead:     []string{"/proc/stat"},
			validateFunc: fails("read /proc/stat"),
		},
		{
			name:    "linux: a MemTotal that is not a number is an error",
			variant: "linux",
			files: map[string]string{
				"/proc/meminfo": "MemTotal: 4x96 kB\n",
				"/proc/1/stat":  "1 (init) S 0\n",
			},
			validateFunc: fails("MemTotal of /proc/meminfo: strconv.ParseInt"),
		},
		{
			name:         "linux: a /proc/meminfo that can't be read is an error",
			variant:      "linux",
			failRead:     []string{"/proc/meminfo"},
			validateFunc: fails("read /proc/meminfo"),
		},
		{
			name:    "darwin: ps columns that are not numbers are left empty",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				psMain: "    7     x john     S     a.b  c.d    e 0:03.00 ??\n",
				psName: "    7 osapi\n",
				psArgs: "    7 osapi\n",
			}},
			validateFunc: is(&process.Info{Count: 1, Processes: []process.Process{
				{
					PID:        7,
					Name:       "osapi",
					Owner:      "john",
					State:      "sleep",
					CmdLine:    "osapi",
					CPUSeconds: 3,
				},
			}}),
		},
		{name: "linux: no /proc", variant: "linux", validateFunc: fails("read /proc")},
		{
			name:    "darwin: ps, joined by pid",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				psMain: "    1     0 root     Ss    0.0  0.1   1024 1-02:03:04.50 ?? Thu Nov 20 12:04:00 2026\n" +
					"  500     1 john     R+   12.5  3.0   2048 0:01.25 ttys000 not a date at all\n" +
					"  x 1 bad R\n" +
					"short\n",
				psName: "    1 launchd\n  500 Google Chrome Helper\nnospace\n",
				psArgs: "    1 /sbin/launchd\n  500 /Applications/Google Chrome.app/x --type=gpu\n",
			}},
			validateFunc: is(&process.Info{Count: 2, Processes: []process.Process{
				{
					PID: 1, Name: "launchd", Owner: "root", State: "sleep",
					CmdLine: "/sbin/launchd", CreationTime: started.Unix(),
					MemPercent: 0.1, RSS: 1024 * 1024, CPUSeconds: 86400 + 2*3600 + 3*60 + 4.5,
				},
				{
					PID:        500,
					ParentPID:  1,
					Name:       "Google Chrome Helper",
					Owner:      "john",
					State:      "running",
					CmdLine:    "/Applications/Google Chrome.app/x --type=gpu",
					CPUPercent: 12.5,
					MemPercent: 3,
					RSS:        2048 * 1024,
					CPUSeconds: 1.25,
					TTY:        "ttys000",
				},
			}}),
		},
		{
			name:    "darwin: a process in an uninterruptible wait (U) is blocked",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				psMain: "  700     1 root     U     0.0  0.0     16 0:00.01 ?? Thu Nov 20 12:04:00 2026\n",
				psName: "  700 kernel_task\n",
				psArgs: "  700 kernel_task\n",
			}},
			validateFunc: is(&process.Info{Count: 1, Processes: []process.Process{{
				PID: 700, ParentPID: 1, Name: "kernel_task", Owner: "root", State: "blocked",
				CmdLine: "kernel_task", CreationTime: started.Unix(), RSS: 16 * 1024,
				CPUSeconds: 0.01,
			}}}),
		},
		{
			name:    "darwin: no ps for the name and the args leaves them empty",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{
					psMain: "    7     1 john     ?     0.0  0.0      0 x-1:00 ?? Thu Nov 20 12:04:00 2026\n",
				},
			},
			validateFunc: is(&process.Info{Count: 1, Processes: []process.Process{
				{PID: 7, ParentPID: 1, Owner: "john", CreationTime: started.Unix()},
			}}),
		},
		{
			name:    "darwin: a ps for the names that fails is an error",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{
					psMain: "    7     1 john     U     0.0  0.0      0 x-1:00 ?? Thu Nov 20 12:04:00 2026\n",
				},
				Err: map[string]error{psName: errors.New("boom")},
			},
			validateFunc: fails("pid=,ucomm=: boom"),
		},
		{
			name:    "darwin: a ps for the args that fails is an error",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{
					psMain: "    7     1 john     U     0.0  0.0      0 x-1:00 ?? Thu Nov 20 12:04:00 2026\n",
					psName: "    7 launchd\n",
				},
				Err: map[string]error{psArgs: errors.New("boom")},
			},
			validateFunc: fails("pid=,args=: boom"),
		},
		{
			name:         "darwin: ps fails",
			variant:      "darwin",
			runner:       sourcetest.Commands{Err: map[string]error{psMain: errors.New("boom")}},
			validateFunc: fails("ps: boom"),
		},
		{
			name:         "linux: a cancelled context is the error, with no snapshot",
			variant:      "linux",
			files:        map[string]string{"/proc/1/stat": "1 (init) S 0\n"},
			cancelled:    true,
			validateFunc: fails(context.Canceled.Error()),
		},
		{
			name:    "ubuntu-24.04: the real /proc/1 and the files it needs",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*process.Info)
				s.Equal(1, info.Count)
				p := info.Processes[0]
				s.Equal(int32(1), p.PID)
				s.Equal("systemd", p.Name)
				s.Equal("root", p.Owner)
				s.Equal("/sbin/init", p.CmdLine)
				s.Equal("sleep", p.State)
				// btime plus the start time, which is 0 ticks for pid 1.
				s.Equal(int64(1795815498), p.CreationTime)
				s.Equal(int64(13672448), p.RSS)
				// utime plus stime, at 100 ticks a second.
				s.InDelta(23.76, p.CPUSeconds, 1e-9)
				s.InDelta(0.6686832668923657, p.MemPercent, 1e-9)
				s.Equal(1, p.Threads)
			},
		},
		{
			name:    "debian-13: the real /proc/1 and the files it needs",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*process.Info)
				s.Equal(1, info.Count)
				p := info.Processes[0]
				s.Equal(int32(1), p.PID)
				s.Equal("systemd", p.Name)
				s.Equal("root", p.Owner)
				s.Equal("/sbin/init", p.CmdLine)
				s.Equal("sleep", p.State)
				// btime plus the start time, which is 0 ticks for pid 1.
				s.Equal(int64(1795739623), p.CreationTime)
				s.Equal(int64(15073280), p.RSS)
				// utime plus stime, at 100 ticks a second.
				s.InDelta(13.87, p.CPUSeconds, 1e-9)
				s.InDelta(0.7296245407628146, p.MemPercent, 1e-9)
				s.Equal(1, p.Threads)
			},
		},
		{
			name:    "fedora-42: the real /proc/1 and the files it needs",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*process.Info)
				s.Equal(1, info.Count)
				p := info.Processes[0]
				s.Equal(int32(1), p.PID)
				s.Equal("systemd", p.Name)
				s.Equal("root", p.Owner)
				s.Equal(
					"/usr/lib/systemd/systemd --switched-root --system --deserialize=47 no_timer_check",
					p.CmdLine,
				)
				s.Equal("sleep", p.State)
				// btime plus the start time, which is 0 ticks for pid 1.
				s.Equal(int64(1795739632), p.CreationTime)
				s.Equal(int64(19419136), p.RSS)
				// utime plus stime, at 100 ticks a second.
				s.InDelta(40.07, p.CPUSeconds, 1e-9)
				s.InDelta(0.9510722381592409, p.MemPercent, 1e-9)
				s.Equal(1, p.Threads)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/1 and the files it needs",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*process.Info)
				s.Equal(1, info.Count)
				p := info.Processes[0]
				s.Equal(int32(1), p.PID)
				s.Equal("systemd", p.Name)
				s.Equal("root", p.Owner)
				s.Equal(
					"/usr/lib/systemd/systemd --switched-root --system --deserialize=50",
					p.CmdLine,
				)
				s.Equal("sleep", p.State)
				// btime plus the start time, which is 0 ticks for pid 1.
				s.Equal(int64(1795735401), p.CreationTime)
				s.Equal(int64(51335168), p.RSS)
				// utime plus stime, at 100 ticks a second.
				s.InDelta(42.6, p.CPUSeconds, 1e-9)
				s.InDelta(2.4898581935068598, p.MemPercent, 1e-9)
				s.Equal(1, p.Threads)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "linux":
				c = process.NewWith(source.Sources{
					Family: family.Debian,
					FS: sourcetest.FailRead(
						s.T(),
						sourcetest.FS(s.T(), tt.files),
						tt.failRead...),
					Exec: sourcetest.Commands{}.Runner(s.T()),
					Now:  func() time.Time { return time.Unix(1700000016, 0) },
				})
			case "darwin":
				c = process.NewWith(source.Sources{
					Family: family.Darwin,
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   tt.runner.Runner(s.T()),
				})
			case "host":
				c = process.NewWith(sourcetest.Host(s.T(), tt.host))
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancelled {
				cancel()
			}
			tt.validateFunc(c.Collect(ctx, nil))
		})
	}
}

func (s *ProcessPublicTestSuite) TestRead() {
	const one = "ps -p 7 -o pid=,ppid=,user=,state=,pcpu=,pmem=,rss=,time=,tty=,lstart="
	is := func(want *process.Process) func(*process.Process, error) {
		return func(got *process.Process, err error) {
			s.Require().NoError(err)
			s.Equal(want, got)
		}
	}
	fails := func(msg string) func(*process.Process, error) {
		return func(got *process.Process, err error) {
			s.ErrorContains(err, msg)
			s.Nil(got)
		}
	}
	tests := []struct {
		name    string
		variant string
		files   map[string]string
		runner  sourcetest.Commands

		validateFunc func(*process.Process, error)
	}{
		{
			name:    "linux: one /proc directory",
			variant: "linux",
			files: map[string]string{
				"/proc/stat":     "btime 1700000000\n",
				"/proc/7/stat":   "7 (agent) S 1 7 7 0 -1 4194560 1 2 3 4 300 200 7 8 20 0 1 0 1000 9 10\n",
				"/proc/7/status": "VmRSS:\t2048 kB\n",
				"/proc/8/stat":   "8 (other) S 1\n",
			},
			validateFunc: is(&process.Process{
				PID: 7, ParentPID: 1, Name: "agent", State: "sleep",
				CreationTime: 1700000010, CPUPercent: 50, RSS: 2048 * 1024, CPUSeconds: 5,
			}),
		},
		{name: "linux: no such process", variant: "linux", validateFunc: fails("no process 7")},
		{
			name:    "linux: a btime that is not a number is an error",
			variant: "linux",
			files: map[string]string{
				"/proc/stat":   "btime x\n",
				"/proc/7/stat": "7 (agent) S 1\n",
			},
			validateFunc: fails("btime of /proc/stat"),
		},
		{
			name:    "linux: a MemTotal that is not a number is an error",
			variant: "linux",
			files: map[string]string{
				"/proc/meminfo": "MemTotal: x kB\n",
				"/proc/7/stat":  "7 (agent) S 1\n",
			},
			validateFunc: fails("MemTotal of /proc/meminfo"),
		},
		{
			name:    "darwin: ps -p",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				one:                         "    7     1 john     S     2.5  0.4   4096 0:03.00 ?? not a date at all\n",
				"ps -p 7 -o pid=,ucomm=":    "    7 osapi\n",
				"ps -p 7 -ww -o pid=,args=": "    7 /usr/local/bin/osapi agent start\n",
			}},
			validateFunc: is(&process.Process{
				PID: 7, ParentPID: 1, Name: "osapi", Owner: "john", State: "sleep",
				CmdLine: "/usr/local/bin/osapi agent start", CPUPercent: 2.5, MemPercent: 0.4,
				RSS: 4096 * 1024, CPUSeconds: 3,
			}),
		},
		{
			name:    "darwin: a time that is not a time",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				one: "    7     1 john     S     0.0  0.0      0 n/a\n",
			}},
			validateFunc: is(&process.Process{PID: 7, ParentPID: 1, Owner: "john", State: "sleep"}),
		},
		{
			name:         "darwin: ps prints nothing",
			variant:      "darwin",
			runner:       sourcetest.Commands{Out: map[string]string{one: ""}},
			validateFunc: fails("no process 7"),
		},
		{
			name:    "darwin: ps fails",
			variant: "darwin",
			runner: sourcetest.Commands{
				Err: map[string]error{one: errors.New("exit status 1")},
			},
			validateFunc: fails("ps: exit status 1"),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			src := source.Sources{
				Family: family.Darwin,
				FS:     sourcetest.FS(s.T(), nil),
				Exec:   tt.runner.Runner(s.T()),
			}
			if tt.variant == "linux" {
				src = source.Sources{
					Family: family.Debian,
					FS:     sourcetest.FS(s.T(), tt.files),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
					Now:    func() time.Time { return time.Unix(1700000020, 0) },
				}
			}
			tt.validateFunc(process.Read(context.Background(), src, 7))
		})
	}
}

func (s *ProcessPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux reads /etc/passwd for the users of the processes",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Files, "/etc/passwd")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := process.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
