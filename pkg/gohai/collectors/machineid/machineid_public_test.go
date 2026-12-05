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

package machineid_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/machineid"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type MachineIDPublicTestSuite struct {
	suite.Suite
}

func TestMachineIDPublicTestSuite(t *testing.T) {
	suite.Run(t, new(MachineIDPublicTestSuite))
}

func (s *MachineIDPublicTestSuite) TestNew() {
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
				s.Equal("*machineid.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*machineid.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				s.Equal("*machineid.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				s.Equal("*machineid.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "unknown",
			validateFunc: func(c collector.Collector) {
				s.Equal("*machineid.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name: "New reads the real host",
			real: true,
			validateFunc: func(c collector.Collector) {
				// New picks the variant for the host the test runs on.
				darwin := fmt.Sprintf("%T", c) == "*machineid.darwin"
				s.Equal(runtime.GOOS == "darwin", darwin)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := machineid.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = machineid.New()
			}
			s.Equal("machine_id", c.Name())
			s.Equal("system", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.False(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *MachineIDPublicTestSuite) TestCollect() {
	const ioregLine = "ioreg -rd1 -c IOPlatformExpertDevice"
	is := func(want *machineid.Info) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			s.Equal(want, got)
		}
	}
	// An error gives no fact.
	fails := func(msg string) func(any, error) {
		return func(got any, err error) {
			s.ErrorContains(err, msg)
			s.Exactly(nil, got)
		}
	}
	noFact := func(got any, err error) {
		s.Require().NoError(err)
		s.Exactly(nil, got)
	}
	tests := []struct {
		name     string
		variant  string
		host     string // a real host, as sourcetest.Host reads it
		files    map[string]string
		failRead []string
		denied   []string
		runner   sourcetest.Commands

		validateFunc func(any, error)
	}{
		{
			name: "linux: /etc/machine-id first", variant: "linux",
			files: map[string]string{
				"/etc/machine-id":          "3b185187f1855c4c3b185187f1855c4c\n",
				"/var/lib/dbus/machine-id": "4d0e1f3a4d0e1f3a4d0e1f3a4d0e1f3a\n",
			},
			validateFunc: is(&machineid.Info{
				ID:     "3b185187f1855c4c3b185187f1855c4c",
				Source: "/etc/machine-id",
			}),
		},
		{
			name: "linux: an empty /etc/machine-id falls to dbus", variant: "linux",
			files: map[string]string{
				"/etc/machine-id":          "\n",
				"/var/lib/dbus/machine-id": "4d0e1f3a4d0e1f3a4d0e1f3a4d0e1f3a\n",
			},
			validateFunc: is(&machineid.Info{
				ID:     "4d0e1f3a4d0e1f3a4d0e1f3a4d0e1f3a",
				Source: "/var/lib/dbus/machine-id",
			}),
		},
		{
			name:    "linux: a first-boot uninitialized /etc/machine-id falls to dbus",
			variant: "linux",
			files: map[string]string{
				"/etc/machine-id":          "uninitialized\n",
				"/var/lib/dbus/machine-id": "4d0e1f3a4d0e1f3a4d0e1f3a4d0e1f3a\n",
			},
			validateFunc: is(&machineid.Info{
				ID:     "4d0e1f3a4d0e1f3a4d0e1f3a4d0e1f3a",
				Source: "/var/lib/dbus/machine-id",
			}),
		},
		{
			name:    "linux: a machine-id that is not 32 hex digits is skipped, so no fact",
			variant: "linux",
			files: map[string]string{
				"/etc/machine-id":          "abc123\n",
				"/var/lib/dbus/machine-id": "uninitialized\n",
			},
			validateFunc: noFact,
		},
		{
			name: "linux: the DMI product UUID, in lower case", variant: "linux",
			files: map[string]string{"/sys/class/dmi/id/product_uuid": "4C4C4544-0042\n"},
			validateFunc: is(&machineid.Info{
				ID:     "4c4c4544-0042",
				Source: "/sys/class/dmi/id/product_uuid",
			}),
		},
		{
			name:         "linux: a product_uuid that only root may read, as for a non-root run, gives no fact",
			variant:      "linux",
			denied:       []string{"/sys/class/dmi/id/product_uuid"},
			validateFunc: noFact,
		},
		{
			name:         "linux: a machine-id that may not be read is still an error",
			variant:      "linux",
			denied:       []string{"/etc/machine-id"},
			validateFunc: fails("read /etc/machine-id: permission denied"),
		},
		{
			name: "linux: an unreadable product_uuid is an error", variant: "linux",
			failRead:     []string{"/sys/class/dmi/id/product_uuid"},
			validateFunc: fails("read /sys/class/dmi/id/product_uuid:"),
		},
		{name: "linux: no ID anywhere gives no fact", variant: "linux", validateFunc: noFact},
		{
			name:    "darwin: IOPlatformUUID",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{ioregLine: "+-o J316sAP  <class IOPlatformExpertDevice>\n" +
					"    {\n      \"IOPlatformUUID\" = \"052A2E50-1749-5FAA-0000-000000000000\"\n    }\n"},
			},
			validateFunc: is(&machineid.Info{
				ID:     "052A2E50-1749-5FAA-0000-000000000000",
				Source: "IOPlatformUUID",
			}),
		},
		{
			name: "darwin: no UUID in the output gives no fact", variant: "darwin",
			runner:       sourcetest.Commands{Out: map[string]string{ioregLine: "{}\n"}},
			validateFunc: noFact,
		},
		{
			name: "darwin: ioreg fails", variant: "darwin",
			runner:       sourcetest.Commands{Err: map[string]error{ioregLine: errors.New("boom")}},
			validateFunc: fails("ioreg IOPlatformExpertDevice: boom"),
		},
		{
			name:    "ubuntu-24.04: the real /etc/machine-id",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&machineid.Info{
						ID:     "20010db8000000000000000000000001",
						Source: "/etc/machine-id",
					},
					got,
				)
			},
		},
		{
			name:    "debian-13: the real /etc/machine-id",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&machineid.Info{
						ID:     "20010db8000000000000000000000001",
						Source: "/etc/machine-id",
					},
					got,
				)
			},
		},
		{
			name:    "fedora-42: the real /etc/machine-id",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&machineid.Info{
						ID:     "20010db8000000000000000000000001",
						Source: "/etc/machine-id",
					},
					got,
				)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /etc/machine-id",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&machineid.Info{
						ID:     "20010db8000000000000000000000001",
						Source: "/etc/machine-id",
					},
					got,
				)
			},
		},
		{
			name:    "macos-26.5: the real IOPlatformUUID",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(
					&machineid.Info{
						ID:     "00000000-0000-4000-8000-0000000000f7",
						Source: "IOPlatformUUID",
					},
					got,
				)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = machineid.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = machineid.NewWith(
					source.Sources{Family: family.Debian, FS: sourcetest.ReadError(
						sourcetest.FailRead(s.T(), sourcetest.FS(s.T(), tt.files), tt.failRead...),
						fs.ErrPermission,
						tt.denied...,
					), Exec: sourcetest.Commands{}.Runner(s.T())},
				)
			case "darwin":
				c = machineid.NewWith(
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
