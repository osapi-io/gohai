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

package rpm_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/rpm"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// showrcNoMarker has no `=====` marker lines, so parseShowrc returns empty.
const showrcNoMarker = `ARCHITECTURE AND OS:
build arch : x86_64
- %_topdir /root/rpmbuild
`

type RPMPublicTestSuite struct {
	suite.Suite
}

func TestRPMPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RPMPublicTestSuite))
}

func (s *RPMPublicTestSuite) TestNew() {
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
				s.Equal("*rpm.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rpm.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rpm.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rpm.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*rpm.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				s.NotNil(c)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := rpm.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = rpm.New()
			}
			s.Equal("rpm", c.Name())
			s.Equal("linux", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *RPMPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		variant      string
		setupExec    func(ctrl *gomock.Controller) *mocks.MockRunner
		host         string // a real host, as sourcetest.Host reads it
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
			name:    "linux: with rpm not installed the macros are empty, with no error",
			variant: "linux",
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "rpm", "--showrc").
					Return(nil, fmt.Errorf("exec rpm: %w", exec.ErrNotFound))
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*rpm.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Macros)
			},
		},
		{
			name:    "linux: an rpm --showrc that fails is an error",
			variant: "linux",
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "rpm", "--showrc").
					Return(nil, errors.New("exec rpm: exit status 1"))
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().EqualError(err, "rpm --showrc: exec rpm: exit status 1")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a macro body over 64 KiB keeps the macros after it",
			variant: "linux",
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				long := strings.Repeat("x", 70000)
				out := "=====\n-13: first\tone\n-13: long\t" + long +
					"\n-13: last\ttwo\n=====\n"
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "rpm", "--showrc").
					Return([]byte(out), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*rpm.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"first": "one",
					"long":  strings.Repeat("x", 70000),
					"last":  "two",
				}, info.Macros)
			},
		},
		{
			name:    "linux: rpm --showrc, as Fedora prints it, parsed correctly",
			variant: "linux",
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				out, err := osfs.NewWithNoIdm().ReadFile("testdata/showrc-fedora.txt")
				s.Require().NoError(err)
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "rpm", "--showrc").
					Return(out, nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*rpm.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"P":             "<builtin>",
					"S":             "<builtin>",
					"__7zip":        "/usr/bin/7za",
					"___build_args": "-e",
					"___build_cmd": "%{?_sudo:%{_sudo} }%{?_remsh:%{_remsh} %{_remhost} }" +
						"%{?_remsudo:%{_remsudo} }%{?_remchroot:%{_remchroot} %{_remroot} }" +
						"%{___build_shell} %{___build_args}",
					"___build_post": "",
					"__spec_install_pre": "%{___build_pre}\n" +
						"    %{__rm} -rf \"%{buildroot}\"\n" +
						"    %{__mkdir_p} \"%{dirname:%{buildroot}}\"\n" +
						"    %{__mkdir} \"%{buildroot}\"\n" +
						"%{nil}",
					"_target": "aarch64-linux",
					"with":    "%{expand:%%{?with_%{1}:1}%%{!?with_%{1}:0}}",
					"without": "%{expand:%%{?with_%{1}:0}%%{!?with_%{1}:1}}",
					"x86_64":  "x86_64 x86_64_v2 x86_64_v3 x86_64_v4 amd64 em64t",
				}, info.Macros)
			},
		},
		{
			name:    "linux: with no marker lines the macros are empty",
			variant: "linux",
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				m.EXPECT().
					Execute(gomock.Any(), "rpm", "--showrc").
					Return([]byte(showrcNoMarker), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*rpm.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Macros)
			},
		},
		{
			name:      "linux: with no commands the macros are empty",
			variant:   "linux",
			setupExec: nil,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*rpm.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{}, info.Macros)
			},
		},
		{
			name:    "linux: a stray continuation, a macro with no body and run-time macros",
			variant: "linux",
			setupExec: func(ctrl *gomock.Controller) *mocks.MockRunner {
				m := mocks.NewMockRunner(ctrl)
				// A continuation before any macro is dropped. A macro with no
				// tab has an empty body. A run-time macro has level 0 or more.
				out := "=====\nstray\n-13: novalue\n  0: runtime\tset\n 12: nested\tdeep\n=====\n"
				m.EXPECT().
					Execute(gomock.Any(), "rpm", "--showrc").
					Return([]byte(out), nil)
				return m
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)

				info, ok := got.(*rpm.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{
					"novalue": "",
					"runtime": "set",
					"nested":  "deep",
				}, info.Macros)
			},
		},
		{
			name:    "ubuntu-24.04: the real host has no rpm, so no macros",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&rpm.Info{Macros: map[string]string{}}, got)
			},
		},
		{
			name:    "debian-13: the real host has no rpm, so no macros",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&rpm.Info{Macros: map[string]string{}}, got)
			},
		},
		{
			name:    "fedora-42: the real rpm --showrc",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				macros := got.(*rpm.Info).Macros
				// The macros between the two ===== lines of the capture.
				s.Len(macros, 393)
				s.Equal("aarch64", macros["_arch"])
				s.Equal("linux", macros["_host_os"])
				s.Equal("lib64", macros["_lib"])
				s.Equal("/usr", macros["_usr"])
				s.Equal("redhat", macros["_vendor"])
			},
		},
		{
			name:    "opensuse-leap-16.0: the real rpm --showrc",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				macros := got.(*rpm.Info).Macros
				// The macros between the two ===== lines of the capture.
				s.Len(macros, 607)
				s.Equal("aarch64", macros["_arch"])
				s.Equal("linux", macros["_host_os"])
				s.Equal("lib64", macros["_lib"])
				s.Equal("/usr", macros["_usr"])
				s.Equal("suse", macros["_vendor"])
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			ctrl := gomock.NewController(s.T())

			var c collector.Collector
			switch tt.variant {
			case "host":
				c = rpm.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				src := source.Sources{
					Family: family.Debian,
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
				}
				if tt.setupExec != nil {
					src.Exec = tt.setupExec(ctrl)
				}
				c = rpm.NewWith(src)
			case "darwin":
				c = rpm.NewWith(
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
