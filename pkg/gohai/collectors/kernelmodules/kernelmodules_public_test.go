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

package kernelmodules_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/kernelmodules"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type KernelModulesPublicTestSuite struct {
	suite.Suite
}

func TestKernelModulesPublicTestSuite(t *testing.T) {
	suite.Run(t, new(KernelModulesPublicTestSuite))
}

// linuxFS returns a memfs populated with the provided (path → contents) map.
func linuxFS(
	s *KernelModulesPublicTestSuite,
	files map[string]string,
) avfs.VFS {
	fs := memfs.New()
	for path, content := range files {
		s.Require().NoError(fs.MkdirAll(dirOf(path), 0o755))
		s.Require().NoError(fs.WriteFile(path, []byte(content), 0o644))
	}
	return fs
}

func dirOf(
	p string,
) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			if i == 0 {
				return "/"
			}
			return p[:i]
		}
	}
	return "/"
}

// kextstatExec returns a mock that maps the kextstat call to the given
// (output, error) pair.
func kextstatExec(
	t *testing.T,
	out []byte,
	err error,
) source.Runner {
	ctrl := gomock.NewController(t)
	m := mocks.NewMockRunner(ctrl)
	m.EXPECT().
		Execute(gomock.Any(), "kextstat", "-k", "-l").
		Return(out, err).
		AnyTimes()
	return m
}

func (s *KernelModulesPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*kernelmodules.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*kernelmodules.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*kernelmodules.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(kernelmodules.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := kernelmodules.NewWith(source.Sources{Family: tt.detect})
			s.Equal("kernel_modules", c.Name())
			s.Equal("system", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *KernelModulesPublicTestSuite) TestCollect() {
	kextstatOut := []byte(
		`Index Refs Address            Size       Wired      Name (Version) <Linked Against>
    1    0 0xffffff7f80000000 0x8a8      0xa8       com.apple.iokit.IOPCIFamily (2.9)
    2   12 0xffffff7f80001000 0x1000     0x100      com.apple.driver.AppleACPIPlatform (6.1)
    3    0 0xffffff7f80002000 0x2000     0x200      com.paragon-software.filesystems.ntfs (1.0)
    4    0 0xffffff7f80003000 0x3000     0x300      com.devguru.driver.Samsung_USB_Driver (1.2)
    5    0 0xffffff7f80004000 0x1000     0x100      com.apple.driver.AppleFoo (1.0.0d1) 1234-5678 <>
`,
	)

	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		fs           avfs.VFS
		exec         func(*testing.T) source.Runner
		validateFunc func(any, error)
	}{
		{
			name:    "linux: canonical modules with versions",
			variant: "linux",
			fs: linuxFS(s, map[string]string{
				"/proc/modules": "nf_tables 217088 25 rfkill,nf_conntrack - Live 0x0000000000000000\n" +
					"ipv6 557056 24 - Live 0x0000000000000000\n",
				"/sys/module/nf_tables/version": "1.2.3\n",
				"/sys/module/ipv6/version":      "\n",
			}),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Len(i.Modules, 2)
				s.Equal(uint64(217088), i.Modules["nf_tables"].Size)
				s.Equal(25, i.Modules["nf_tables"].RefCount)
				s.Equal("1.2.3", i.Modules["nf_tables"].Version)
				s.Equal(uint64(557056), i.Modules["ipv6"].Size)
				s.Empty(i.Modules["ipv6"].Version)
			},
		},
		{
			name:    "linux: an empty /proc/modules gives an empty map, not absent",
			variant: "linux",
			fs:      linuxFS(s, map[string]string{"/proc/modules": ""}),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&kernelmodules.Info{Modules: map[string]kernelmodules.Module{}}, got)
			},
		},
		{
			name:    "linux: a missing /proc/modules gives no fact",
			variant: "linux",
			fs:      linuxFS(s, nil),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a /proc/modules that can't be read is an error",
			variant: "linux",
			fs:      sourcetest.FailRead(s.T(), linuxFS(s, nil), "/proc/modules"),
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorContains(err, "read /proc/modules:")
			},
		},
		{
			name:    "linux: a module version file that can't be read is an error",
			variant: "linux",
			fs: sourcetest.FailRead(s.T(), linuxFS(s, map[string]string{
				"/proc/modules": "ipv6 557056 24 - Live 0x0000000000000000\n",
			}), "/sys/module/ipv6/version"),
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorContains(err, "read /sys/module/ipv6/version:")
			},
		},
		{
			name:    "linux: a line over 64 KiB keeps the modules after it",
			variant: "linux",
			fs: linuxFS(s, map[string]string{
				"/proc/modules": "huge 1 0 " + strings.Repeat("x", 70000) + " Live 0x0\n" +
					"ipv6 557056 24 - Live 0x0000000000000000\n",
			}),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Contains(i.Modules, "ipv6")
			},
		},
		{
			name:    "darwin: a kextstat line over 64 KiB keeps the kexts after it",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				out := "    1    0 0xffffff7f80000000 0x8a8      0xa8       com.example." +
					strings.Repeat("x", 70000) + " (1.0)\n" +
					"    2   12 0xffffff7f80001000 0x1000     0x100      com.apple.driver.AppleACPIPlatform (6.1)\n"
				return kextstatExec(t, []byte(out), nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Equal("6.1", i.Modules["com.apple.driver.AppleACPIPlatform"].Version)
			},
		},
		{
			name:    "linux: malformed line skipped, remaining rows parsed",
			variant: "linux",
			fs: linuxFS(s, map[string]string{
				"/proc/modules": "short\nvalid_mod 1024 3 - Live 0x0\n",
			}),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Len(i.Modules, 1)
				s.Equal(uint64(1024), i.Modules["valid_mod"].Size)
				s.Equal(3, i.Modules["valid_mod"].RefCount)
			},
		},
		{
			name:    "linux: unparseable size/refcount leaves field zero",
			variant: "linux",
			fs: linuxFS(s, map[string]string{
				"/proc/modules": "broken abc xyz - Live 0x0\n",
			}),
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Contains(i.Modules, "broken")
				s.Equal(uint64(0), i.Modules["broken"].Size)
				s.Equal(0, i.Modules["broken"].RefCount)
			},
		},
		{
			name:    "darwin: kextstat output parsed into modules",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return kextstatExec(t, kextstatOut, nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Len(i.Modules, 5)
				s.Equal("2.9", i.Modules["com.apple.iokit.IOPCIFamily"].Version)
				s.Equal("1.0.0d1", i.Modules["com.apple.driver.AppleFoo"].Version)
				s.Equal(3, i.Modules["com.paragon-software.filesystems.ntfs"].Index)
				s.Equal("1.2", i.Modules["com.devguru.driver.Samsung_USB_Driver"].Version)
				s.Equal(uint64(0x8a8), i.Modules["com.apple.iokit.IOPCIFamily"].Size)
				s.Equal(1, i.Modules["com.apple.iokit.IOPCIFamily"].Index)
				s.Equal(12, i.Modules["com.apple.driver.AppleACPIPlatform"].RefCount)
				s.Equal(2, i.Modules["com.apple.driver.AppleACPIPlatform"].Index)
			},
		},
		{
			name:    "darwin: a failed kextstat is an error",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return kextstatExec(t, nil, errors.New("exit status 1"))
			},
			validateFunc: func(_ any, err error) {
				s.ErrorContains(err, "read kexts")
			},
		},
		{
			name:    "darwin: no kextstat gives no fact",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return kextstatExec(t, nil, fmt.Errorf("exec %s: %w", "x", exec.ErrNotFound))
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: unparseable line skipped leaves empty",
			variant: "darwin",
			exec: func(t *testing.T) source.Runner {
				return kextstatExec(t, []byte("garbage line that cannot match\n"), nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				i, ok := got.(*kernelmodules.Info)
				s.Require().True(ok)
				s.Empty(i.Modules)
			},
		},
		{
			name:    "darwin: no commands gives no fact",
			variant: "darwin",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: the real /proc/modules and module versions",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				mods := got.(*kernelmodules.Info).Modules
				s.Len(mods, 74)
				s.Equal(
					kernelmodules.Module{Size: 413696, RefCount: 0, Version: "2.3"},
					mods["bridge"],
				)
			},
		},
		{
			name:    "debian-13: the real /proc/modules and module versions",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				mods := got.(*kernelmodules.Info).Modules
				s.Len(mods, 79)
				s.Equal(
					kernelmodules.Module{Size: 315392, RefCount: 1, Version: "2.3"},
					mods["bridge"],
				)
			},
		},
		{
			name:    "fedora-42: the real /proc/modules and module versions",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				mods := got.(*kernelmodules.Info).Modules
				s.Len(mods, 47)
				s.Equal(
					kernelmodules.Module{Size: 372736, RefCount: 0, Version: "2.3"},
					mods["bridge"],
				)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/modules and module versions",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				mods := got.(*kernelmodules.Info).Modules
				s.Len(mods, 69)
				s.Equal(
					kernelmodules.Module{Size: 360448, RefCount: 0, Version: "2.3"},
					mods["bridge"],
				)
			},
		},
		{
			name:    "macos-26.5: the real kextstat",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				mods := got.(*kernelmodules.Info).Modules
				s.Len(mods, 245)
				s.Equal(
					kernelmodules.Module{Size: 125360, RefCount: 20, Version: "26.0", Index: 10},
					mods["com.apple.kec.corecrypto"],
				)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = kernelmodules.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = kernelmodules.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.fs,
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				src := source.Sources{
					Family: family.Darwin,
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
				}
				if tt.exec != nil {
					src.Exec = tt.exec(s.T())
				}
				c = kernelmodules.NewWith(src)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}

func (s *KernelModulesPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux reads the version of each module",
			detect: "debian",
			validateFunc: func(r collector.Reads) {
				s.Contains(r.Files, "/sys/module")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := kernelmodules.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
