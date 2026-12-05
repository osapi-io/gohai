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

package fips_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/fips"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type FIPSPublicTestSuite struct {
	suite.Suite
}

func TestFIPSPublicTestSuite(t *testing.T) {
	suite.Run(t, new(FIPSPublicTestSuite))
}

func (s *FIPSPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*fips.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*fips.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*fips.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*fips.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*fips.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(fips.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := fips.NewWith(source.Sources{Family: tt.detect})
			s.Equal("fips", c.Name())
			s.Equal("system", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *FIPSPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		setupFS      func() avfs.VFS
		validateFunc func(any, error)
	}{
		{
			name:    "linux: kernel enabled, no crypto-policies",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(
					s.T(),
					map[string]string{"/proc/sys/crypto/fips_enabled": "1\n"},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(true, info.Kernel.Enabled)
				s.Nil(info.Policy)
			},
		},
		{
			name:    "linux: kernel enabled + FIPS policy effective",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/sys/crypto/fips_enabled": "1\n",
					"/etc/crypto-policies/config":   "FIPS\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(true, info.Kernel.Enabled)
				s.Require().NotNil(info.Policy)
				s.Equal("FIPS", info.Policy.Name)
				s.Equal(true, info.Policy.FIPSEffective)
			},
		},
		{
			name:    "linux: kernel enabled + FIPS subpolicy",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/sys/crypto/fips_enabled": "1\n",
					"/etc/crypto-policies/config":   "FIPS:OSPP\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(true, info.Kernel.Enabled)
				s.Require().NotNil(info.Policy)
				s.Equal("FIPS:OSPP", info.Policy.Name)
				s.Equal(true, info.Policy.FIPSEffective)
			},
		},
		{
			name:    "linux: kernel enabled, policy toggled to DEFAULT (drift)",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/sys/crypto/fips_enabled": "1\n",
					"/etc/crypto-policies/config":   "DEFAULT\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(true, info.Kernel.Enabled)
				s.Require().NotNil(info.Policy)
				s.Equal("DEFAULT", info.Policy.Name)
				s.Equal(false, info.Policy.FIPSEffective)
			},
		},
		{
			name:    "linux: policy with comments and blanks",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/sys/crypto/fips_enabled": "1\n",
					"/etc/crypto-policies/config":   "# set by update-crypto-policies\n\nFIPS\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(true, info.Kernel.Enabled)
				s.Require().NotNil(info.Policy)
				s.Equal("FIPS", info.Policy.Name)
				s.Equal(true, info.Policy.FIPSEffective)
			},
		},
		{
			name:    "linux: policy file comments only → no policy",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(s.T(), map[string]string{
					"/proc/sys/crypto/fips_enabled": "1\n",
					"/etc/crypto-policies/config":   "# comment\n",
				})
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(true, info.Kernel.Enabled)
				s.Nil(info.Policy)
			},
		},
		{
			name:    "linux: kernel disabled",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.FS(
					s.T(),
					map[string]string{"/proc/sys/crypto/fips_enabled": "0\n"},
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(false, info.Kernel.Enabled)
				s.Nil(info.Policy)
			},
		},
		{
			name:    "linux: kernel file missing → disabled",
			variant: "linux",
			setupFS: func() avfs.VFS { return sourcetest.FS(s.T(), nil) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*fips.Info)
				s.Require().True(ok)
				s.Equal(false, info.Kernel.Enabled)
				s.Nil(info.Policy)
			},
		},
		{
			name:    "linux: kernel read error propagated",
			variant: "linux",
			setupFS: func() avfs.VFS {
				return sourcetest.ReadError(
					sourcetest.FS(s.T(), nil),
					errors.New("permission denied"),
					"/proc/sys/crypto/fips_enabled",
				)
			},
			validateFunc: func(got any, err error) {
				s.EqualError(err, "read /proc/sys/crypto/fips_enabled: permission denied")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a policy file that cannot be read is an error",
			variant: "linux",
			setupFS: func() avfs.VFS {
				base := sourcetest.FS(
					s.T(),
					map[string]string{"/proc/sys/crypto/fips_enabled": "1\n"},
				)
				return sourcetest.ReadError(
					base,
					errors.New("permission denied"),
					"/etc/crypto-policies/config",
				)
			},
			validateFunc: func(got any, err error) {
				s.EqualError(err, "read /etc/crypto-policies/config: permission denied")
				s.Exactly(nil, got)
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
			name:    "ubuntu-24.04: no fips_enabled and no crypto-policies",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&fips.Info{}, got)
			},
		},
		{
			name:    "debian-13: fips_enabled 0, no crypto-policies",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&fips.Info{Kernel: fips.Kernel{Enabled: false}}, got)
			},
		},
		{
			name:    "fedora-42: fips_enabled 0, policy DEFAULT",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&fips.Info{Policy: &fips.Policy{Name: "DEFAULT"}}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: fips_enabled 0, policy DEFAULT",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&fips.Info{Policy: &fips.Policy{Name: "DEFAULT"}}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = fips.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = fips.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     tt.setupFS(),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = fips.NewWith(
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
