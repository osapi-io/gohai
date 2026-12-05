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

package ipc_test

import (
	"context"
	"fmt"
	"io/fs"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ipc"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type IPCPublicTestSuite struct {
	suite.Suite
}

func TestIPCPublicTestSuite(t *testing.T) {
	suite.Run(t, new(IPCPublicTestSuite))
}

func (s *IPCPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*ipc.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*ipc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*ipc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*ipc.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*ipc.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(ipc.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := ipc.NewWith(source.Sources{Family: tt.detect})
			s.Equal("ipc", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *IPCPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		setupFS      func() *memfs.MemFS
		validateFunc func(any, error)
	}{
		{
			name:    "linux: all sysctl files present",
			variant: "linux",
			setupFS: func() *memfs.MemFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/sys/kernel", 0o755))
				s.Require().NoError(f.WriteFile(
					"/proc/sys/kernel/sem",
					[]byte("250\t32000\t32\t128\n"),
					fs.FileMode(0o444),
				))
				s.Require().
					NoError(f.WriteFile("/proc/sys/kernel/msgmnb", []byte("65536\n"), fs.FileMode(0o444)))
				s.Require().
					NoError(f.WriteFile("/proc/sys/kernel/msgmni", []byte("32000\n"), fs.FileMode(0o444)))
				s.Require().
					NoError(f.WriteFile("/proc/sys/kernel/msgmax", []byte("8192\n"), fs.FileMode(0o444)))
				s.Require().NoError(f.WriteFile(
					"/proc/sys/kernel/shmall",
					[]byte("18446744073692774399\n"),
					fs.FileMode(0o444),
				))
				s.Require().NoError(f.WriteFile(
					"/proc/sys/kernel/shmmax",
					[]byte("18446744073692774399\n"),
					fs.FileMode(0o444),
				))
				s.Require().
					NoError(f.WriteFile("/proc/sys/kernel/shmmni", []byte("4096\n"), fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*ipc.Info)
				s.Require().True(ok)
				s.Equal(&ipc.Info{
					Sem: ipc.SemLimits{SEMMSL: "250", SEMMNS: "32000", SEMOPM: "32", SEMMNI: "128"},
					Msg: ipc.MsgLimits{MSGMNB: "65536", MSGMNI: "32000", MSGMAX: "8192"},
					Shm: ipc.ShmLimits{
						SHMALL: "18446744073692774399",
						SHMMAX: "18446744073692774399",
						SHMMNI: "4096",
					},
				}, info)
			},
		},
		{
			name:    "linux: missing sysctl files yield empty strings",
			variant: "linux",
			setupFS: func() *memfs.MemFS { return memfs.New() },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*ipc.Info)
				s.Require().True(ok)
				s.Equal(&ipc.Info{
					Sem: ipc.SemLimits{},
					Msg: ipc.MsgLimits{},
					Shm: ipc.ShmLimits{},
				}, info)
			},
		},
		{
			name:    "linux: a sysctl file that can't be read is an error",
			variant: "linux",
			setupFS: func() *memfs.MemFS {
				f := memfs.New()
				// A directory where the file should be: ReadFile fails
				// with an error that is not fs.ErrNotExist.
				s.Require().NoError(f.MkdirAll("/proc/sys/kernel/shmmax", 0o755))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorContains(err, "read /proc/sys/kernel/shmmax:")
			},
		},
		{
			name:    "linux: sem file with fewer than 4 fields is partial",
			variant: "linux",
			setupFS: func() *memfs.MemFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/sys/kernel", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/sys/kernel/sem", []byte("250\t32000\n"), fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*ipc.Info)
				s.Require().True(ok)
				s.Equal(&ipc.Info{
					Sem: ipc.SemLimits{SEMMSL: "250", SEMMNS: "32000"},
					Msg: ipc.MsgLimits{},
					Shm: ipc.ShmLimits{},
				}, info)
			},
		},
		{
			name:    "linux: sem file with only one field",
			variant: "linux",
			setupFS: func() *memfs.MemFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/sys/kernel", 0o755))
				s.Require().
					NoError(f.WriteFile("/proc/sys/kernel/sem", []byte("250\n"), fs.FileMode(0o444)))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*ipc.Info)
				s.Require().True(ok)
				s.Equal(&ipc.Info{
					Sem: ipc.SemLimits{SEMMSL: "250"},
					Msg: ipc.MsgLimits{},
					Shm: ipc.ShmLimits{},
				}, info)
			},
		},
		{
			name:    "linux: sem file with three fields",
			variant: "linux",
			setupFS: func() *memfs.MemFS {
				f := memfs.New()
				s.Require().NoError(f.MkdirAll("/proc/sys/kernel", 0o755))
				s.Require().NoError(f.WriteFile(
					"/proc/sys/kernel/sem",
					[]byte("250 32000 32\n"),
					fs.FileMode(0o444),
				))
				return f
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*ipc.Info)
				s.Require().True(ok)
				s.Equal(&ipc.Info{
					Sem: ipc.SemLimits{SEMMSL: "250", SEMMNS: "32000", SEMOPM: "32"},
					Msg: ipc.MsgLimits{},
					Shm: ipc.ShmLimits{},
				}, info)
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
			name:    "ubuntu-24.04: the real /proc/sys/kernel limits",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*ipc.Info)
				s.Equal(
					ipc.SemLimits{
						SEMMSL: "32000",
						SEMMNS: "1024000000",
						SEMOPM: "500",
						SEMMNI: "32000",
					},
					info.Sem,
				)
				s.Equal(ipc.MsgLimits{MSGMNB: "16384", MSGMNI: "32000", MSGMAX: "8192"}, info.Msg)
				s.Equal(
					ipc.ShmLimits{
						SHMALL: "18446744073692774399",
						SHMMAX: "18446744073692774399",
						SHMMNI: "4096",
					},
					info.Shm,
				)
			},
		},
		{
			name:    "debian-13: the real /proc/sys/kernel limits",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*ipc.Info)
				s.Equal(
					ipc.SemLimits{
						SEMMSL: "32000",
						SEMMNS: "1024000000",
						SEMOPM: "500",
						SEMMNI: "32000",
					},
					info.Sem,
				)
				s.Equal(ipc.MsgLimits{MSGMNB: "16384", MSGMNI: "32000", MSGMAX: "8192"}, info.Msg)
				s.Equal(
					ipc.ShmLimits{
						SHMALL: "18446744073692774399",
						SHMMAX: "18446744073692774399",
						SHMMNI: "4096",
					},
					info.Shm,
				)
			},
		},
		{
			name:    "fedora-42: the real /proc/sys/kernel limits",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*ipc.Info)
				s.Equal(
					ipc.SemLimits{
						SEMMSL: "32000",
						SEMMNS: "1024000000",
						SEMOPM: "500",
						SEMMNI: "32000",
					},
					info.Sem,
				)
				s.Equal(ipc.MsgLimits{MSGMNB: "16384", MSGMNI: "32000", MSGMAX: "8192"}, info.Msg)
				s.Equal(
					ipc.ShmLimits{
						SHMALL: "18446744073692774399",
						SHMMAX: "18446744073692774399",
						SHMMNI: "4096",
					},
					info.Shm,
				)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/sys/kernel limits",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*ipc.Info)
				s.Equal(
					ipc.SemLimits{
						SEMMSL: "32000",
						SEMMNS: "1024000000",
						SEMOPM: "500",
						SEMMNI: "32000",
					},
					info.Sem,
				)
				s.Equal(ipc.MsgLimits{MSGMNB: "65536", MSGMNI: "32000", MSGMAX: "65536"}, info.Msg)
				s.Equal(
					ipc.ShmLimits{
						SHMALL: "1152921504606846720",
						SHMMAX: "18446744073709551615",
						SHMMNI: "4096",
					},
					info.Shm,
				)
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
				c = ipc.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = ipc.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = ipc.NewWith(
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
