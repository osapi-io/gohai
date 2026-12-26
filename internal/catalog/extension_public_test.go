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

package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/platform"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// raidLevel is a struct that raidInfo embeds, so its field is a field of
// the fact, as in its JSON.
type raidLevel struct {
	Level string `json:"level"`
}

// raidInfo is the fact of the test extension: a field with a doc tag, and
// a field of an embedded struct with none.
type raidInfo struct {
	Disks int `json:"disks" doc:"The number of disks."`
	raidLevel
}

// raid is an extension that reads /proc/mdstat, after the platform
// collector, and says that it reads the API of its controller.
var raid = collector.New(
	"acme.raid",
	collector.CategoryHardware,
	func(_ context.Context, src source.Sources, _ collector.FactReader) (*raidInfo, error) {
		if _, err := src.FS.ReadFile("/proc/mdstat"); err != nil {
			return nil, fmt.Errorf("read mdstat: %w", err)
		}

		return &raidInfo{}, nil
	},
	collector.DependsOn(platform.Key),
	collector.OptIn(),
	collector.Network("the API of the RAID controller, over HTTPS"),
)

// mdadm is an extension that reads /proc/mdstat on an empty host, and
// declares what it reads on a Linux host with arrays.
var mdadm = collector.New(
	"acme.mdadm",
	collector.CategoryHardware,
	func(_ context.Context, src source.Sources, _ collector.FactReader) (*raidInfo, error) {
		_, err := src.FS.ReadFile("/proc/mdstat")

		return nil, err
	},
	collector.ContentReads(func(platform string) collector.Reads {
		if platform == family.Darwin {
			return collector.Reads{}
		}

		return collector.Reads{
			Files:    []string{"/sys/block"},
			Commands: []string{"mdadm --detail <device>"},
		}
	}),
)

// broken is an extension whose ContentReads panics.
var broken = collector.New(
	"acme.broken",
	collector.CategoryMisc,
	func(context.Context, source.Sources, collector.FactReader) (*raidInfo, error) {
		return nil, nil
	},
	collector.ContentReads(func(string) collector.Reads {
		var r *collector.Reads

		return *r
	}),
)

// count is an extension whose fact is not a struct.
var count = collector.New(
	"acme.count",
	collector.CategoryMisc,
	func(context.Context, source.Sources, collector.FactReader) (*int, error) {
		return nil, nil
	},
)

func (s *ExtensionPublicTestSuite) TestExtensionSpecs() {
	tests := []struct {
		name         string
		exts         []collector.Extension
		host         func(string) (source.Sources, *readlog.Log, error)
		validateFunc func([]catalog.Spec, error)
	}{
		{
			name: "an extension has its name, its fact type, its fields and its reads",
			exts: []collector.Extension{raid},
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Require().NoError(err)
				s.Require().Len(got, 1)
				c := got[0]
				s.Equal("acme.raid", c.Name)
				s.Equal("hardware", c.Category)
				s.False(c.DefaultEnabled)
				s.Equal([]string{"platform"}, c.Dependencies)
				s.Equal("github.com/osapi-io/gohai/internal/catalog_test", c.Package)
				s.Equal("collector.Of[catalog_test.raidInfo].NewWith(src)", c.Constructor)
				s.Equal(
					[]catalog.Field{
						{Name: "disks", Type: "int", Doc: "The number of disks."},
						{Name: "level", Type: "string"},
					},
					c.Fields,
				)
				s.Require().Len(c.Reads, len(family.Listed()))
				s.Contains(c.Reads[0].Files, "/proc/mdstat")
				s.Equal("the API of the RAID controller, over HTTPS", c.Network)
			},
		},
		{
			name: "an extension adds the reads of collector.ContentReads to those of each platform",
			exts: []collector.Extension{mdadm},
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Require().NoError(err)
				s.Require().Len(got, 1)
				s.Equal([]catalog.Reads{
					{
						Platform: family.Debian,
						Files:    []string{"/proc/mdstat", "/sys/block"},
						Commands: []string{"mdadm --detail <device>"},
					},
					{
						Platform: family.RHEL,
						Files:    []string{"/proc/mdstat", "/sys/block"},
						Commands: []string{"mdadm --detail <device>"},
					},
					{
						Platform: family.Darwin,
						Files:    []string{"/proc/mdstat"},
						Commands: []string{},
					},
				}, got[0].Reads)
			},
		},
		{
			name: "a ContentReads that panics is an error",
			exts: []collector.Extension{broken},
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.ErrorContains(
					err,
					"describe the extensions: build the collector list: collector acme.broken panicked: runtime error",
				)
			},
		},
		{
			name: "a fact that is not a struct has no fields",
			exts: []collector.Extension{count},
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Require().NoError(err)
				s.Require().Len(got, 1)
				s.Nil(got[0].Fields)
			},
		},
		{
			name: "no extension is an empty list, not nil",
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Require().NoError(err)
				s.Equal([]catalog.Spec{}, got)
			},
		},
		{
			name: "an empty host that cannot be made is an error",
			exts: []collector.Extension{raid},
			host: func(string) (source.Sources, *readlog.Log, error) {
				return source.Sources{}, nil, errors.New("no empty host")
			},
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.EqualError(
					err,
					"describe the extensions: build the collector list: no empty host",
				)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(catalog.ExtensionSpecsWith(tt.exts, tt.host))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestExtensionSpecsOfTheHost() {
	got, err := catalog.ExtensionSpecs(nil)
	s.Require().NoError(err)
	s.Empty(got)
}
