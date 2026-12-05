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

package lsb_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/lsb"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type LSBPublicTestSuite struct {
	suite.Suite
}

func TestLSBPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LSBPublicTestSuite))
}

// lsbReleaseExec returns a MockRunner that canned-answers
// `lsb_release -a`.
func lsbReleaseExec(
	t *testing.T,
	out []byte, err error,
) source.Runner {
	ctrl := gomock.NewController(t)
	m := mocks.NewMockRunner(ctrl)
	m.EXPECT().
		Execute(gomock.Any(), "lsb_release", "-a").
		Return(out, err).
		AnyTimes()
	return m
}

func (s *LSBPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*lsb.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*lsb.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*lsb.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*lsb.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*lsb.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	s.NotNil(lsb.New())
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := lsb.NewWith(source.Sources{Family: tt.detect})
			s.Equal("lsb", c.Name())
			s.Equal("linux", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *LSBPublicTestSuite) TestCollect() {
	cliFull := []byte(`Distributor ID:	Ubuntu
Description:	Ubuntu 24.04 LTS
Release:	24.04
Codename:	noble
`)

	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		exec         func(*testing.T) source.Runner
		validateFunc func(any, error)
	}{
		{
			name:    "linux: a line over 64 KiB keeps the fields after it",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				out := "Description:\t" + strings.Repeat("x", 70000) + "\nRelease:\t24.04\n"
				return lsbReleaseExec(t, []byte(out), nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*lsb.Info)
				s.Require().True(ok)
				s.Equal("24.04", info.Release)
			},
		},
		{
			name:    "linux: CLI succeeds, four fields populated",
			variant: "linux",
			exec:    func(t *testing.T) source.Runner { return lsbReleaseExec(t, cliFull, nil) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*lsb.Info)
				s.Require().True(ok)
				s.Equal(lsb.Info{
					ID: "Ubuntu", Release: "24.04", Codename: "noble",
					Description: "Ubuntu 24.04 LTS",
				}, *info)
			},
		},
		{
			name:    "linux: CLI returns subset, only matching fields populated",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return lsbReleaseExec(t, []byte("Distributor ID:\tDebian\nRelease:\t12\n"), nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*lsb.Info)
				s.Require().True(ok)
				s.Equal(lsb.Info{ID: "Debian", Release: "12"}, *info)
			},
		},
		{
			name:    "linux: CLI output with unmatched / no-colon lines: skipped",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return lsbReleaseExec(t,
					[]byte("no colon line here\nunrelated: value\nDistributor ID:\tArch\n"),
					nil)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*lsb.Info)
				s.Require().True(ok)
				s.Equal(lsb.Info{ID: "Arch"}, *info)
			},
		},
		{
			name:    "linux: a failed lsb_release is an error",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return lsbReleaseExec(t, nil, errors.New("exit status 1"))
			},
			validateFunc: func(_ any, err error) {
				s.ErrorContains(err, "read lsb_release")
			},
		},
		{
			name:    "linux: CLI missing gives no fact",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return lsbReleaseExec(t, nil, fmt.Errorf("exec %s: %w", "x", exec.ErrNotFound))
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "linux: no commands gives no fact",
			variant: "linux",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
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
			name:    "ubuntu-24.04: the real lsb_release -a",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&lsb.Info{
						ID:          "Ubuntu",
						Release:     "24.04",
						Codename:    "noble",
						Description: "Ubuntu 24.04.5 LTS",
					},
					got,
				)
			},
		},
		{
			name:    "debian-13: the real lsb_release -a",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&lsb.Info{
						ID:          "Debian",
						Release:     "13",
						Codename:    "trixie",
						Description: "Debian GNU/Linux 13 (trixie)",
					},
					got,
				)
			},
		},
		{
			name:    "fedora-42: no lsb_release gives no fact",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "opensuse-leap-16.0: no lsb_release gives no fact",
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
				c = lsb.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = lsb.NewWith(
					source.Sources{
						Family: family.Debian,
						Exec:   tt.exec(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "darwin":
				c = lsb.NewWith(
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
