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

package osrelease_test

import (
	"context"
	"fmt"
	"io/fs"
	"runtime"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/osrelease"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type OSReleasePublicTestSuite struct {
	suite.Suite
}

func TestOSReleasePublicTestSuite(t *testing.T) {
	suite.Run(t, new(OSReleasePublicTestSuite))
}

func (s *OSReleasePublicTestSuite) TestNew() {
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
				s.Equal("*osrelease.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*osrelease.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*osrelease.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*osrelease.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*osrelease.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				// New picks the variant for the host the test runs on.
				darwin := fmt.Sprintf("%T", c) == "*osrelease.darwin"
				s.Equal(runtime.GOOS == "darwin", darwin)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := osrelease.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = osrelease.New()
			}
			s.Equal("os_release", c.Name())
			s.Equal("system", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *OSReleasePublicTestSuite) TestCollect() {
	const ubuntu = `NAME="Ubuntu"
VERSION="24.04 LTS (Noble Numbat)"
ID=ubuntu
ID_LIKE=debian
PRETTY_NAME="Ubuntu 24.04 LTS"
VERSION_ID="24.04"
VERSION_CODENAME=noble
HOME_URL="https://www.ubuntu.com/"
SUPPORT_URL="https://help.ubuntu.com/"
BUG_REPORT_URL="https://bugs.launchpad.net/ubuntu/"
UBUNTU_CODENAME=noble
`

	tests := []struct {
		name         string
		variant      string
		content      string
		missing      bool
		readErr      bool
		usrLib       bool   // content is in /usr/lib/os-release, and /etc has none
		host         string // a real host, as sourcetest.Host reads it
		validateFunc func(any, error)
	}{
		{
			name:    "linux: ubuntu 24.04",
			variant: "linux",
			content: ubuntu,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*osrelease.Info)
				s.Require().True(ok)
				s.Equal(osrelease.Info{
					ID: "ubuntu", IDLike: []string{"debian"},
					Name: "Ubuntu", PrettyName: "Ubuntu 24.04 LTS",
					Version: "24.04 LTS (Noble Numbat)", VersionID: "24.04",
					VersionCodename: "noble",
					HomeURL:         "https://www.ubuntu.com/",
					SupportURL:      "https://help.ubuntu.com/",
					BugReportURL:    "https://bugs.launchpad.net/ubuntu/",
					Extra:           map[string]string{"UBUNTU_CODENAME": "noble"},
				}, *info)
			},
		},
		{
			name:    "linux: quotes and escapes, as os-release(5) writes them",
			variant: "linux",
			content: "NAME=\"Say \\\"Hi\\\"\"\nPRETTY_NAME='it''s'\nID=plain\nVERSION=\"don't\"\nVERSION_ID=\"1\nBUILD_ID=\"\"\n",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*osrelease.Info)
				s.Require().True(ok)
				s.Equal(`Say "Hi"`, info.Name)
				s.Equal(`it''s`, info.PrettyName)
				s.Equal("plain", info.ID)
				s.Equal("don't", info.Version)
				s.Equal(`"1`, info.VersionID)
				s.Equal("", info.Extra["BUILD_ID"])
			},
		},
		{
			name:    "linux: no /etc/os-release, so /usr/lib/os-release names the distribution",
			variant: "linux",
			usrLib:  true,
			content: "ID=fedora\nVERSION_ID=42\n",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*osrelease.Info)
				s.Require().True(ok)
				s.Equal("fedora", info.ID)
				s.Equal("42", info.VersionID)
			},
		},
		{
			name:    "linux: no os-release file gives no fact",
			variant: "linux",
			missing: true,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Nil(got)
			},
		},
		{
			name:    "linux: other read error propagated, wrapped",
			variant: "linux",
			readErr: true,
			validateFunc: func(_ any, err error) {
				s.EqualError(
					err,
					"os-release: read /etc/os-release: read /etc/os-release: is a directory",
				)
			},
		},
		{
			name:    "linux: comments and blanks and malformed lines",
			variant: "linux",
			content: "# some comment\n\nmalformed\nID=\"quoted\"\n",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*osrelease.Info)
				s.Require().True(ok)
				s.Equal(osrelease.Info{ID: "quoted"}, *info)
			},
		},
		{
			name:    "linux: build/variant fields populated (Fedora-style)",
			variant: "linux",
			content: `ID=fedora
BUILD_ID=40.20240416.0
VARIANT="Workstation Edition"
VARIANT_ID=workstation
`,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*osrelease.Info)
				s.Require().True(ok)
				s.Equal(osrelease.Info{
					ID:        "fedora",
					BuildID:   "40.20240416.0",
					Variant:   "Workstation Edition",
					VariantID: "workstation",
				}, *info)
			},
		},
		{
			name:    "ubuntu-24.04: the real /etc/os-release",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*osrelease.Info)
				s.Equal("ubuntu", info.ID)
				s.Equal([]string{"debian"}, info.IDLike)
				s.Equal("24.04", info.VersionID)
				s.Equal("noble", info.VersionCodename)
				s.Equal("Ubuntu 24.04.5 LTS", info.PrettyName)
			},
		},
		{
			name:    "debian-13: the real /etc/os-release",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*osrelease.Info)
				s.Equal("debian", info.ID)
				s.Empty(info.IDLike)
				s.Equal("13", info.VersionID)
				s.Equal("trixie", info.VersionCodename)
				s.Equal("Debian GNU/Linux 13 (trixie)", info.PrettyName)
			},
		},
		{
			name:    "fedora-42: the real /etc/os-release",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*osrelease.Info)
				s.Equal("fedora", info.ID)
				s.Empty(info.IDLike)
				s.Equal("42", info.VersionID)
				s.Equal("", info.VersionCodename)
				s.Equal("Fedora Linux 42 (Cloud Edition)", info.PrettyName)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /etc/os-release",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*osrelease.Info)
				s.Equal("opensuse-leap", info.ID)
				s.Equal([]string{"suse", "opensuse"}, info.IDLike)
				s.Equal("16.0", info.VersionID)
				s.Equal("", info.VersionCodename)
				s.Equal("openSUSE Leap 16.0", info.PrettyName)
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
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "linux":
				var vfs avfs.VFS
				switch {
				case tt.readErr:
					vfs = sourcetest.FailRead(s.T(), memfs.New(), "/etc/os-release")
				case tt.missing:
					vfs = memfs.New()
				case tt.usrLib:
					f := memfs.New()
					s.Require().NoError(f.MkdirAll("/usr/lib", 0o755))
					s.Require().
						NoError(f.WriteFile("/usr/lib/os-release", []byte(tt.content), fs.FileMode(0o644)))
					vfs = f
				default:
					f := memfs.New()
					s.Require().NoError(f.MkdirAll("/etc", 0o755))
					s.Require().
						NoError(f.WriteFile("/etc/os-release", []byte(tt.content), fs.FileMode(0o644)))
					vfs = f
				}
				c = osrelease.NewWith(
					source.Sources{
						Family: family.Debian,
						FS:     vfs,
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "darwin":
				c = osrelease.NewWith(
					source.Sources{
						Family: family.Darwin,
						FS:     sourcetest.FS(s.T(), nil),
						Exec:   sourcetest.Commands{}.Runner(s.T()),
					},
				)
			case "host":
				c = osrelease.NewWith(sourcetest.Host(s.T(), tt.host))
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
