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

package grub2_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/grub2"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// grubenv is a representative GRUB2 environment block.
const grubenv = `# GRUB Environment Block
saved_entry=0
boot_success=1
boot_indeterminate=0
kernelopts=root=/dev/mapper/fedora-root ro
`

type Grub2PublicTestSuite struct {
	suite.Suite
}

func TestGrub2PublicTestSuite(t *testing.T) {
	suite.Run(t, new(Grub2PublicTestSuite))
}

func (s *Grub2PublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*grub2.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*grub2.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*grub2.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*grub2.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*grub2.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(grub2.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := grub2.NewWith(source.Sources{Family: tt.detect})
			s.Equal("grub2", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.False(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *Grub2PublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		setupFS      func() avfs.VFS
		validateFunc func(any, error)
	}{
		{
			name:    "darwin: unsupported",
			variant: "darwin",
			setupFS: func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: no grubenv on any path gives no fact",
			variant: "linux",
			setupFS: func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a grubenv that cannot be read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv/x": "",
					"/boot/grub/grubenv":    "from=grub\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /boot/grub2/grubenv")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: grubenv at /boot/grub2/grubenv",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv": grubenv,
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"saved_entry":        "0",
					"boot_success":       "1",
					"boot_indeterminate": "0",
					"kernelopts":         "root=/dev/mapper/fedora-root ro",
				}, info.Environment)
			},
		},
		{
			name:    "linux: grubenv at /boot/grub/grubenv (Debian path)",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub/grubenv": "# GRUB Environment Block\nsaved_entry=ubuntu\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"saved_entry": "ubuntu",
				}, info.Environment)
			},
		},
		{
			name:    "linux: grub2 path takes priority over grub path",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv": "from=grub2\n",
					"/boot/grub/grubenv":  "from=grub\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"from": "grub2"}, info.Environment)
			},
		},
		{
			name:    "linux: empty grubenv file",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv": "",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Environment)
			},
		},
		{
			name:    "linux: lines without equals sign are skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv": "# comment\nno_equals_here\nkey=value\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"key": "value"}, info.Environment)
			},
		},
		{
			name:    "linux: a line with an empty key is skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv": "=orphan\nkey=value\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"key": "value"}, info.Environment)
			},
		},
		{
			name:    "linux: a line after one over 64 KiB is still read",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/boot/grub2/grubenv": "long=" + strings.Repeat("x", 70_000) + "\nkey=value\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*grub2.Info)
				s.Require().True(ok)
				s.Equal("value", info.Environment["key"])
				s.Len(info.Environment["long"], 70_000)
			},
		},
		{
			name:    "ubuntu-24.04: a real /boot/grub/grubenv with no pair gives an empty map",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&grub2.Info{Environment: map[string]string{}}, got)
			},
		},
		{
			name:    "debian-13: a real /boot/grub/grubenv with no pair gives an empty map",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&grub2.Info{Environment: map[string]string{}}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: a real /boot/grub2/grubenv with no pair gives an empty map",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&grub2.Info{Environment: map[string]string{}}, got)
			},
		},
		{
			name:    "fedora-42: no grubenv on either path gives no fact",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = grub2.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = grub2.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = grub2.NewWith(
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
