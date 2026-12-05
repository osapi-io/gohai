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

package livepatch_test

import (
	"context"
	"fmt"
	"io/fs"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/livepatch"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// fsWith builds a memfs with the given path→content entries.
func fsWith(
	t require.TestingT,
	dirs []string,
	files map[string]string,
) avfs.VFS {
	f := memfs.New()
	for _, d := range dirs {
		require.NoError(t, f.MkdirAll(d, 0o755))
	}
	for path, content := range files {
		require.NoError(t, f.WriteFile(path, []byte(content), fs.FileMode(0o644)))
	}
	return f
}

type LivepatchPublicTestSuite struct {
	suite.Suite
}

func TestLivepatchPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LivepatchPublicTestSuite))
}

func (s *LivepatchPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*livepatch.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*livepatch.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*livepatch.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*livepatch.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*livepatch.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(livepatch.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := livepatch.NewWith(source.Sources{Family: tt.detect})
			s.Equal("livepatch", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *LivepatchPublicTestSuite) TestCollect() {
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
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, collector.ErrUnsupported)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: livepatch sysfs absent gives no fact",
			variant: "linux",
			setupFS: func() avfs.VFS { return memfs.New() },
			// /sys/kernel/livepatch does not exist: no livepatch support.
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a livepatch dir that can't be read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				// A file where the directory should be.
				return fsWith(
					s.T(),
					[]string{"/sys/kernel"},
					map[string]string{"/sys/kernel/livepatch": "x\n"},
				)
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorContains(err, "read /sys/kernel/livepatch:")
			},
		},
		{
			name:    "linux: a patch file that can't be read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				// A directory where the enabled file should be.
				return fsWith(
					s.T(),
					[]string{"/sys/kernel/livepatch/lp_bad/enabled"},
					map[string]string{},
				)
			},
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.ErrorContains(err, "read /sys/kernel/livepatch/lp_bad/enabled:")
			},
		},
		{
			name:    "linux: livepatch dir exists but empty",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return fsWith(
					s.T(),
					[]string{"/sys/kernel/livepatch"},
					map[string]string{},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*livepatch.Info)
				s.Require().True(ok)
				s.Equal(map[string]livepatch.Patch{}, info.Patches)
			},
		},
		{
			name:    "linux: one patch enabled not in transition",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return fsWith(
					s.T(),
					[]string{"/sys/kernel/livepatch/lp_cve_2023_0001"},
					map[string]string{
						"/sys/kernel/livepatch/lp_cve_2023_0001/enabled":    "1\n",
						"/sys/kernel/livepatch/lp_cve_2023_0001/transition": "0\n",
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*livepatch.Info)
				s.Require().True(ok)
				s.Equal(map[string]livepatch.Patch{
					"lp_cve_2023_0001": {Enabled: true, Transition: false},
				}, info.Patches)
			},
		},
		{
			name:    "linux: one patch disabled in transition",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return fsWith(
					s.T(),
					[]string{"/sys/kernel/livepatch/lp_test"},
					map[string]string{
						"/sys/kernel/livepatch/lp_test/enabled":    "0\n",
						"/sys/kernel/livepatch/lp_test/transition": "1\n",
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*livepatch.Info)
				s.Require().True(ok)
				s.Equal(map[string]livepatch.Patch{
					"lp_test": {Enabled: false, Transition: true},
				}, info.Patches)
			},
		},
		{
			name:    "linux: two patches",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return fsWith(
					s.T(),
					[]string{
						"/sys/kernel/livepatch/lp_a",
						"/sys/kernel/livepatch/lp_b",
					},
					map[string]string{
						"/sys/kernel/livepatch/lp_a/enabled":    "1\n",
						"/sys/kernel/livepatch/lp_a/transition": "0\n",
						"/sys/kernel/livepatch/lp_b/enabled":    "1\n",
						"/sys/kernel/livepatch/lp_b/transition": "0\n",
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*livepatch.Info)
				s.Require().True(ok)
				s.Equal(map[string]livepatch.Patch{
					"lp_a": {Enabled: true, Transition: false},
					"lp_b": {Enabled: true, Transition: false},
				}, info.Patches)
			},
		},
		{
			name:    "linux: with no sysfs files the default is false",
			variant: "linux",
			setupFS: func() avfs.VFS {
				// Patch dir exists but has no enabled/transition files.
				return fsWith(
					s.T(),
					[]string{"/sys/kernel/livepatch/lp_nofiles"},
					map[string]string{},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*livepatch.Info)
				s.Require().True(ok)
				s.Equal(map[string]livepatch.Patch{
					"lp_nofiles": {Enabled: false, Transition: false},
				}, info.Patches)
			},
		},
		{
			name:    "linux: non-directory entries in livepatch dir are skipped",
			variant: "linux",
			setupFS: func() avfs.VFS {
				// A regular file next to a patch directory must be skipped.
				return fsWith(
					s.T(),
					[]string{"/sys/kernel/livepatch/lp_real"},
					map[string]string{
						"/sys/kernel/livepatch/not_a_dir":       "junk\n",
						"/sys/kernel/livepatch/lp_real/enabled": "1\n",
					},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*livepatch.Info)
				s.Require().True(ok)
				s.Equal(map[string]livepatch.Patch{
					"lp_real": {Enabled: true, Transition: false},
				}, info.Patches)
			},
		},
		{
			name:    "ubuntu-24.04: the real empty /sys/kernel/livepatch",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Empty(got.(*livepatch.Info).Patches)
			},
		},
		{
			name:    "debian-13: no /sys/kernel/livepatch gives no fact",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "fedora-42: no /sys/kernel/livepatch gives no fact",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "opensuse-leap-16.0: no /sys/kernel/livepatch gives no fact",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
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
				c = livepatch.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = livepatch.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = livepatch.NewWith(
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
