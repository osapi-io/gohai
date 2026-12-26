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

package collector_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// raidInfo is the fact of the test extension.
type raidInfo struct {
	Disks  int    `json:"disks"`
	Family string `json:"family,omitempty"`
}

// named is a key that names the collector called name, for a dependency.
func named(
	name string,
) collector.Extension {
	return collector.New[raidInfo](name, collector.CategoryMisc, nil)
}

func (s *ExtensionPublicTestSuite) TestIsExtensionName() {
	tests := []struct {
		name         string
		in           string
		validateFunc func(bool)
	}{
		{
			name:         "a vendor and a name is an extension name",
			in:           "acme.raid",
			validateFunc: func(ok bool) { s.True(ok) },
		},
		{
			name:         "a vendor and a name with a hyphen and an underscore is an extension name",
			in:           "acme-corp.raid_array",
			validateFunc: func(ok bool) { s.True(ok) },
		},
		{
			name:         "a built-in name has no vendor",
			in:           "kernel_modules",
			validateFunc: func(ok bool) { s.False(ok) },
		},
		{
			name:         "an upper case letter is not in an extension name",
			in:           "Acme.raid",
			validateFunc: func(ok bool) { s.False(ok) },
		},
		{
			name:         "two dots are not an extension name",
			in:           "acme.raid.disks",
			validateFunc: func(ok bool) { s.False(ok) },
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(collector.IsExtensionName(tt.in))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestNew() {
	two := func(
		context.Context,
		source.Sources,
		collector.FactReader,
	) (*raidInfo, error) {
		return &raidInfo{Disks: 2}, nil
	}
	tests := []struct {
		name         string
		of           *collector.Of[raidInfo]
		validateFunc func(*collector.Of[raidInfo])
	}{
		{
			name: "an extension runs by default, with no dependencies, under its name",
			of:   collector.New("acme.raid", collector.CategoryHardware, two),
			validateFunc: func(o *collector.Of[raidInfo]) {
				s.Equal("acme.raid", o.Name())
				s.Equal(reflect.TypeFor[raidInfo](), o.FactType())
				collector.Seal(o)
				c := o.NewWith(source.Sources{Family: family.Debian})
				s.Equal("acme.raid", c.Name())
				s.Equal(collector.CategoryHardware, c.Category())
				s.True(c.DefaultEnabled())
				s.Empty(c.Dependencies())
				out, err := c.Collect(context.Background(), nil)
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 2}, out)
			},
		},
		{
			name: "a nil key names no collector, so New refuses it as not registered",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				two,
				collector.DependsOn(nil, (*collector.Of[raidInfo])(nil)),
			),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c := o.NewWith(source.Sources{Family: family.Debian})
				s.Equal([]string{"", ""}, c.Dependencies())
			},
		},
		{
			name: "OptIn and DependsOn change the default and the dependencies",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				two,
				collector.OptIn(),
				collector.DependsOn(named("dmi")),
			),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c := o.NewWith(source.Sources{Family: family.Debian})
				s.False(c.DefaultEnabled())
				s.Equal([]string{"dmi"}, c.Dependencies())
				c.Dependencies()[0] = "changed"
				s.Equal([]string{"dmi"}, c.Dependencies())
			},
		},
		{
			name: "ContentReads gives the reads of a host with content for each platform",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				two,
				collector.ContentReads(func(platform string) collector.Reads {
					return collector.Reads{
						Commands: []string{"mdadm --detail <device> " + platform},
					}
				}),
			),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c, ok := o.NewWith(source.Sources{Family: family.Debian}).(collector.ContentReader)
				s.Require().True(ok)
				s.Equal(
					collector.Reads{Commands: []string{"mdadm --detail <device> rhel"}},
					c.ContentReads(family.RHEL),
				)
			},
		},
		{
			name: "with no ContentReads, an extension reads nothing more on a host with content",
			of:   collector.New("acme.raid", collector.CategoryHardware, two),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c, ok := o.NewWith(source.Sources{Family: family.Debian}).(collector.ContentReader)
				s.Require().True(ok)
				s.Equal(collector.Reads{}, c.ContentReads(family.Debian))
			},
		},
		{
			name: "Network says what the extension reads over the network",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				two,
				collector.Network("the API of the RAID controller, over HTTPS"),
			),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c, ok := o.NewWith(source.Sources{Family: family.Debian}).(interface{ Network() string })
				s.Require().True(ok)
				s.Equal("the API of the RAID controller, over HTTPS", c.Network())
			},
		},
		{
			name: "with no Network, an extension reads only the host",
			of:   collector.New("acme.raid", collector.CategoryHardware, two),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c, ok := o.NewWith(source.Sources{Family: family.Debian}).(interface{ Network() string })
				s.Require().True(ok)
				s.Empty(c.Network())
			},
		},
		{
			name: "the collect function reads the sources of NewWith, with the family",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				func(
					_ context.Context,
					src source.Sources,
					_ collector.FactReader,
				) (*raidInfo, error) {
					b, err := src.FS.ReadFile("/etc/raid")
					if err != nil {
						return nil, err
					}

					return &raidInfo{Disks: len(b), Family: src.Family}, nil
				},
			),
			validateFunc: func(o *collector.Of[raidInfo]) {
				fs := sourcetest.FS(s.T(), map[string]string{"/etc/raid": "abc"})
				c := o.NewWith(source.Sources{FS: fs, Family: family.RHEL})
				v, ok := c.(interface{ Validate() error })
				s.Require().True(ok)
				s.NoError(v.Validate())
				out, err := c.Collect(context.Background(), nil)
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 3, Family: family.RHEL}, out)
			},
		},
		{
			name: "no fact is a nil result, not a nil *T",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				func(context.Context, source.Sources, collector.FactReader) (*raidInfo, error) {
					return nil, nil
				},
			),
			validateFunc: func(o *collector.Of[raidInfo]) {
				out, err := o.NewWith(source.Sources{Family: family.Debian}).
					Collect(context.Background(), nil)
				s.NoError(err)
				s.Nil(out)
			},
		},
		{
			name: "a nil collect function is an error of Validate and of the run",
			of:   collector.New[raidInfo]("acme.raid", collector.CategoryHardware, nil),
			validateFunc: func(o *collector.Of[raidInfo]) {
				c := o.NewWith(source.Sources{Family: family.Debian})
				v, ok := c.(interface{ Validate() error })
				s.Require().True(ok)
				s.EqualError(v.Validate(), "no collect function")
				out, err := c.Collect(context.Background(), nil)
				s.EqualError(err, "no collect function")
				s.Nil(out)
			},
		},
		{
			name: "the zero Of has no collect function, an error of the run",
			of:   &collector.Of[raidInfo]{},
			validateFunc: func(o *collector.Of[raidInfo]) {
				out, err := o.NewWith(source.Sources{Family: family.Debian}).
					Collect(context.Background(), nil)
				s.EqualError(err, "no collect function")
				s.Nil(out)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.of)
		})
	}
}

func (s *ExtensionPublicTestSuite) TestFrom() {
	of := collector.New(
		"acme.raid",
		collector.CategoryHardware,
		func(context.Context, source.Sources, collector.FactReader) (*raidInfo, error) {
			return nil, nil
		},
	)
	key := func(k collector.Key) bool { return k.Name() == "acme.raid" }
	tests := []struct {
		name         string
		reader       func(*gomock.Controller) collector.FactReader
		validateFunc func(*raidInfo, error)
	}{
		{
			name:   "no facts have no fact",
			reader: func(*gomock.Controller) collector.FactReader { return nil },
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Nil(info)
			},
		},
		{
			name: "facts with no entry of the extension have no fact",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(gomock.Cond(key)).Return(nil, false)

				return m
			},
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Nil(info)
			},
		},
		{
			name: "a fact reads back typed",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(gomock.Cond(key)).Return(json.RawMessage(`{"disks":3}`), true)

				return m
			},
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 3}, info)
			},
		},
		{
			name: "a fact that is not the type of the extension is an error",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(gomock.Cond(key)).Return(json.RawMessage(`"three disks"`), true)

				return m
			},
			validateFunc: func(info *raidInfo, err error) {
				s.ErrorContains(err, "read the fact of acme.raid: json: cannot unmarshal")
				s.Nil(info)
			},
		},
		{
			name: "a *T, as a prior holds it, is the fact itself",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(gomock.Cond(key)).Return(&raidInfo{Disks: 2}, true)

				return m
			},
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 2}, info)
			},
		},
		{
			name: "a value of another type is an error",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(gomock.Cond(key)).Return(raidInfo{Disks: 2}, true)

				return m
			},
			validateFunc: func(info *raidInfo, err error) {
				s.EqualError(
					err,
					"read the fact of acme.raid: a collector_test.raidInfo, not a *collector_test.raidInfo",
				)
				s.Nil(info)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			ctrl := gomock.NewController(s.T())
			tt.validateFunc(of.From(tt.reader(ctrl)))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestDecode() {
	var e collector.Extension = collector.New(
		"acme.raid",
		collector.CategoryHardware,
		func(context.Context, source.Sources, collector.FactReader) (*raidInfo, error) {
			return nil, nil
		},
	)
	tests := []struct {
		name         string
		data         string
		validateFunc func(any, error)
	}{
		{
			name: "JSON of the fact decodes as a *T",
			data: `{"disks":3}`,
			validateFunc: func(got any, err error) {
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 3}, got)
			},
		},
		{
			name: "JSON that is not a T is an error",
			data: `"three disks"`,
			validateFunc: func(got any, err error) {
				s.ErrorContains(err, "read the fact of acme.raid: json: cannot unmarshal")
				s.Exactly(nil, got)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(e.Decode([]byte(tt.data)))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		of           *collector.Of[raidInfo]
		validateFunc func(*raidInfo, error)
	}{
		{
			name: "the fact is the *T of the collect function, on the host of src",
			of: collector.New(
				"acme.raid",
				collector.CategoryHardware,
				func(
					_ context.Context,
					src source.Sources,
					_ collector.FactReader,
				) (*raidInfo, error) {
					b, err := src.FS.ReadFile("/etc/raid")
					if err != nil {
						return nil, err
					}

					return &raidInfo{Disks: len(b), Family: src.Family}, nil
				},
			),
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 3, Family: family.RHEL}, info)
			},
		},
		{
			name: "no collect function is an error",
			of:   &collector.Of[raidInfo]{},
			validateFunc: func(info *raidInfo, err error) {
				s.EqualError(err, "no collect function")
				s.Nil(info)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := sourcetest.FS(s.T(), map[string]string{"/etc/raid": "abc"})
			tt.validateFunc(tt.of.Collect(
				context.Background(),
				source.Sources{FS: fs, Family: family.RHEL},
				nil,
			))
		})
	}
}
