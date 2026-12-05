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

package scsi_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/scsi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The command lines that the rows answer, as sourcetest.Commands keys them.
const (
	lsscsiLine = "lsscsi"
)

type SCSIPublicTestSuite struct {
	suite.Suite
}

func TestSCSIPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SCSIPublicTestSuite))
}

func (s *SCSIPublicTestSuite) TestNew() {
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
				s.Equal("*scsi.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*scsi.linux", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				s.Equal("*scsi.linux", fmt.Sprintf("%T", c))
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
			c := scsi.NewWith(source.Sources{Family: tt.detect, FS: memfs.New()})
			if tt.real {
				c = scsi.New()
			}
			s.Equal("scsi", c.Name())
			s.Equal("hardware", string(c.Category()))
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *SCSIPublicTestSuite) TestCollect() {
	const lsscsiOut = `[0:0:0:0]    disk    ATA      ST500DM002-1BD14 KC48  /dev/sda
[5:0:0:0]    disk    LSI      MR9240-8i        2.13  /dev/sdb
[6:0:0:0]    cd/dvd  NECVMWar VMware IDE CDR10 1.00  /dev/sr0

malformed
[7:0:0:0]   only  three  fields
`

	tests := []struct {
		name         string
		variant      string
		exec         func(*testing.T) source.Runner
		validateFunc func(any, error)
	}{
		{
			name:    "linux: a line over 64 KiB keeps the devices after it",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{
					lsscsiLine: strings.Repeat(
						"x",
						70000,
					) + "\n[0:0:0:0]    disk    ATA      ST500DM002-1BD14 KC48  /dev/sda\n",
				}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Equal("/dev/sda", info.Devices["0:0:0:0"].Device)
			},
		},
		{
			name:    "linux: happy path parses lsscsi output",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{lsscsiLine: lsscsiOut}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Require().Len(info.Devices, 3)

				d := info.Devices["0:0:0:0"]
				s.Equal("0:0:0:0", d.SCSIAddr)
				s.Equal("disk", d.Type)
				s.Equal("ATA", d.Vendor)
				s.Equal("ST500DM002-1BD14", d.Name)
				s.Equal("KC48", d.Revision)
				s.Equal("/dev/sda", d.Device)

				d = info.Devices["5:0:0:0"]
				s.Equal("LSI", d.Vendor)
				s.Equal("MR9240-8i", d.Name)
				s.Equal("2.13", d.Revision)

				// Vendor + model with a space between them.
				d = info.Devices["6:0:0:0"]
				s.Equal("cd/dvd", d.Type)
				s.Equal("NECVMWar", d.Vendor)
				s.Equal("VMware IDE CDR10", d.Name)
				s.Equal("1.00", d.Revision)
				s.Equal("/dev/sr0", d.Device)
			},
		},
		{
			name:    "linux: missing lsscsi binary yields empty info, no error",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{lsscsiLine: fmt.Errorf("exec: %w", exec.ErrNotFound)},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Empty(info.Devices)
			},
		},
		{
			name:    "linux: a failed run is an error",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Err: map[string]error{
						lsscsiLine: errors.New("exit status 1: permission denied"),
					},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().Error(err)
				s.Contains(err.Error(), "permission denied")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: no commands yields empty info",
			variant: "linux",
			exec:    func(t *testing.T) source.Runner { return sourcetest.Commands{}.Runner(t) },
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Empty(info.Devices)
			},
		},
		{
			name:    "linux: empty output yields empty info",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{Out: map[string]string{lsscsiLine: ""}}.Runner(t)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Empty(info.Devices)
			},
		},
		{
			name:    "linux: minimum 5-field row (no name) still parses",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{lsscsiLine: "[0:0:0:0] disk ATA KC48 /dev/sda\n"},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Require().Len(info.Devices, 1)
				d := info.Devices["0:0:0:0"]
				s.Equal("disk", d.Type)
				s.Equal("ATA", d.Vendor)
				s.Empty(d.Name) // no tokens between transport and revision
				s.Equal("KC48", d.Revision)
				s.Equal("/dev/sda", d.Device)
			},
		},
		{
			name:    "linux: row with empty brackets is skipped",
			variant: "linux",
			exec: func(t *testing.T) source.Runner {
				return sourcetest.Commands{
					Out: map[string]string{lsscsiLine: "[] disk ATA KC48 /dev/sda\n"},
				}.Runner(
					t,
				)
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info, ok := got.(*scsi.Info)
				s.Require().True(ok)
				s.Empty(info.Devices)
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
				c = scsi.NewWith(
					source.Sources{
						Family: family.Debian,
						Exec:   tt.exec(s.T()),
						FS:     sourcetest.FS(s.T(), nil),
					},
				)
			case "darwin":
				c = scsi.NewWith(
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
