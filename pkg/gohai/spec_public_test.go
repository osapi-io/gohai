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

package gohai_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collector/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type SpecPublicTestSuite struct {
	suite.Suite
}

func TestSpecPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SpecPublicTestSuite))
}

func (s *SpecPublicTestSuite) TestCollectors() {
	specs, err := gohai.Collectors()
	s.Require().NoError(err)
	byName := map[string]gohai.CollectorSpec{}
	for _, c := range specs {
		byName[c.Name] = c
	}
	// failSources is readlog.Sources that fails from call n on.
	failSources := func(
		n int,
	) func(string) (source.Sources, *readlog.Log, error) {
		calls := 0

		return func(
			platform string,
		) (source.Sources, *readlog.Log, error) {
			calls++
			if calls >= n {
				return source.Sources{}, nil, errors.New("no empty host")
			}

			return readlog.Sources(platform)
		}
	}

	tests := []struct {
		name         string
		setup        func() func()
		validateFunc func()
	}{
		{
			name: "an empty host that cannot be made for the probe is an error",
			setup: func() func() {
				return gohai.SetReadlogSourcesFn(failSources(1))
			},
			validateFunc: func() {
				got, err := gohai.Collectors()
				s.Nil(got)
				s.EqualError(err, "build the collector list: no empty host")
			},
		},
		{
			name: "an empty host that cannot be made for a platform is an error",
			setup: func() func() {
				return gohai.SetReadlogSourcesFn(failSources(2))
			},
			validateFunc: func() {
				got, err := gohai.Collectors()
				s.Nil(got)
				s.EqualError(err, "build the collector list: no empty host")
			},
		},
		{
			name: "a collector that panics on the empty host is an error",
			setup: func() func() {
				m := mocks.NewMockCollector(gomock.NewController(s.T()))
				m.EXPECT().Name().Return("panics").AnyTimes()
				m.EXPECT().Category().Return(collector.CategoryMisc).AnyTimes()
				m.EXPECT().DefaultEnabled().Return(false).AnyTimes()
				m.EXPECT().Dependencies().Return(nil).AnyTimes()
				m.EXPECT().
					Collect(gomock.Any(), gomock.Any()).
					DoAndReturn(func(context.Context, collector.PriorResults) (any, error) {
						panic("no host")
					}).
					AnyTimes()
				restore := gohai.SetReadlogSourcesFn(readlog.Sources)
				restoreBuiltins := gohai.SetBuiltinCollectorsFn(
					func(source.Sources) []collector.Collector {
						return []collector.Collector{m}
					},
				)

				return func() {
					restoreBuiltins()
					restore()
				}
			},
			validateFunc: func() {
				got, err := gohai.Collectors()
				s.Nil(got)
				s.EqualError(
					err,
					"build the collector list: collector panics panicked: no host",
				)
			},
		},
		{
			name: "one spec for each registered collector, with the reads of each platform",
			validateFunc: func() {
				reg, err := gohai.NewRegistry()
				s.Require().NoError(err)
				s.Len(specs, len(reg.Names()))
				for _, c := range specs {
					s.Run(c.Name, func() {
						s.Len(c.Reads, len(gohai.SpecPlatforms()))
					})
				}
			},
		},
		{
			name: "each call returns its own deep copy of the list",
			validateFunc: func() {
				first, err := gohai.Collectors()
				s.Require().NoError(err)
				var dep, field, read int
				for i, c := range first {
					if len(c.Dependencies) > 0 {
						dep = i
					}
					if len(c.Fields) > 0 {
						field = i
					}
					if len(c.Reads) > 0 && len(c.Reads[0].Files) > 0 &&
						len(c.Reads[0].Commands) > 0 {
						read = i
					}
				}
				name := first[0].Name
				depName := first[dep].Dependencies[0]
				fieldName := first[field].Fields[0].Name
				platform := first[read].Reads[0].Platform
				file := first[read].Reads[0].Files[0]
				command := first[read].Reads[0].Commands[0]
				first[0] = gohai.CollectorSpec{Name: "changed"}
				first[dep].Dependencies[0] = "changed"
				first[field].Fields[0].Name = "changed"
				first[read].Reads[0].Platform = "changed"
				first[read].Reads[0].Files[0] = "changed"
				first[read].Reads[0].Commands[0] = "changed"

				next, err := gohai.Collectors()
				s.Require().NoError(err)
				s.Equal(name, next[0].Name)
				s.Equal(depName, next[dep].Dependencies[0])
				s.Equal(fieldName, next[field].Fields[0].Name)
				s.Equal(platform, next[read].Reads[0].Platform)
				s.Equal(file, next[read].Reads[0].Files[0])
				s.Equal(command, next[read].Reads[0].Commands[0])
			},
		},
		{
			name: "the list is built once, whatever the number of calls",
			validateFunc: func() {
				_, err := gohai.Collectors()
				s.Require().NoError(err)
				before := gohai.SpecBuilds()
				_, err = gohai.Collectors()
				s.Require().NoError(err)
				_, err = gohai.Collectors()
				s.Require().NoError(err)
				s.Equal(before, gohai.SpecBuilds())
			},
		},
		{
			name: "dns: its constructor, package, fields and reads",
			validateFunc: func() {
				dns := byName["dns"]
				s.Equal("dns.NewWith(src)", dns.Constructor)
				s.Equal("github.com/osapi-io/gohai/pkg/gohai/collectors/dns", dns.Package)
				s.Empty(dns.Network)
				s.Contains(dns.Fields, gohai.Field{Name: "nameservers", Type: "[]string"})
				s.Equal("debian", dns.Reads[0].Platform)
				s.Contains(dns.Reads[0].Files, "/etc/resolv.conf")
				s.Contains(dns.Reads[0].Commands, "resolvectl dns")
				s.Equal("darwin", dns.Reads[2].Platform)
				s.Contains(dns.Reads[2].Commands, "scutil --dns")
			},
		},
		{
			name: "ec2 reads the network, linode only the host, and alibaba depends on dmi",
			validateFunc: func() {
				ec2 := byName["ec2"]
				s.Equal("ec2.NewWith(src)", ec2.Constructor)
				s.Equal("the metadata service of ec2, over HTTP", ec2.Network)
				linode := byName["linode"]
				s.Equal("linode.NewWith(src)", linode.Constructor)
				s.Empty(linode.Network)
				s.NotEmpty(linode.Reads[0].Files)
				s.Equal([]string{"dmi"}, byName["alibaba"].Dependencies)
			},
		},
		{
			name: "a field is named by its JSON tag, else by its Go name",
			validateFunc: func() {
				type t struct {
					Tagged   string `json:"tagged,omitempty"`
					Untagged string
				}
				rt := reflect.TypeFor[t]()
				s.Equal("tagged", gohai.JSONName(rt.Field(0)))
				s.Equal("Untagged", gohai.JSONName(rt.Field(1)))
			},
		},
		{
			name: "each term of a spec has a name, what it does and when",
			validateFunc: func() {
				terms := gohai.CollectorTerms()
				s.NotEmpty(terms)
				for _, t := range terms {
					s.Run(t.Name, func() {
						s.NotEmpty(t.Name)
						s.NotEmpty(t.Does)
						s.NotEmpty(t.When)
					})
				}
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				defer tt.setup()()
			}
			tt.validateFunc()
		})
	}
}

// confExtension is an extension that reads a file of the host and has a
// transport, so its spec has reads and a network.
type confExtension struct {
	gohai.Extension[raidInfo]
	FS   avfs.VFS
	HTTP http.RoundTripper
}

// Category is hardware.
func (c *confExtension) Category() collector.Category {
	return collector.CategoryHardware
}

// Collect reads /etc/acme/raid.conf.
func (c *confExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	_, _ = c.FS.ReadFile("/etc/acme/raid.conf") //nolint:errcheck // only the read counts.

	return nil, nil
}

// valueExtension is an extension that is not a pointer.
type valueExtension struct {
	gohai.Extension[raidInfo]
}

// Category is misc.
func (valueExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Collect gives no fact.
func (valueExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return nil, nil
}

// countExtension is an extension whose fact is not a struct.
type countExtension struct {
	gohai.Extension[int]
}

// Category is misc.
func (*countExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Collect gives no fact.
func (*countExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return nil, nil
}

func (s *SpecPublicTestSuite) TestExtensionSpecs() {
	builtins, err := gohai.Collectors()
	s.Require().NoError(err)
	conf := &confExtension{Extension: gohai.NewExtension[raidInfo]("acme.raid-conf")}
	tests := []struct {
		name         string
		ext          gohai.ExtensionCollector
		setup        func() func()
		validateFunc func([]gohai.CollectorSpec, error)
	}{
		{
			name: "an extension's spec follows the built-ins, with its fields and reads",
			ext:  conf,
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				s.Require().Len(specs, len(builtins)+1)
				got := specs[len(specs)-1]
				s.Equal("acme.raid-conf", got.Name)
				s.Equal("hardware", got.Category)
				s.True(got.DefaultEnabled)
				s.True(got.Extension)
				s.Empty(got.Constructor)
				s.Equal("github.com/osapi-io/gohai/pkg/gohai_test", got.Package)
				s.Equal([]gohai.Field{
					{Name: "disks", Type: "int"},
					{Name: "platform", Type: "string"},
					{Name: "ratio", Type: "float64"},
				}, got.Fields)
				s.Equal("the metadata service of acme.raid-conf, over HTTP", got.Network)
				s.Len(got.Reads, len(gohai.SpecPlatforms()))
				for _, r := range got.Reads {
					s.Contains(r.Files, "/etc/acme/raid.conf", r.Platform)
				}
				s.Nil(conf.FS, "the spec reads through a copy, so the extension keeps its sources")
			},
		},
		{
			name: "an extension that depends on a built-in names it",
			ext: newRaidExtension(
				"acme.raid",
				giving(nil, nil),
				"platform",
			),
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				got := specs[len(specs)-1]
				s.Equal([]string{"platform"}, got.Dependencies)
				s.Empty(got.Network)
			},
		},
		{
			name: "an extension that is not a pointer has a spec",
			ext:  valueExtension{Extension: gohai.NewExtension[raidInfo]("acme.value")},
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				s.Equal("acme.value", specs[len(specs)-1].Name)
			},
		},
		{
			name: "an extension whose fact is not a struct has no fields",
			ext:  &countExtension{Extension: gohai.NewExtension[int]("acme.count")},
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Require().NoError(err)
				s.Nil(specs[len(specs)-1].Fields)
			},
		},
		{
			name: "an extension that panics on the empty host is an error",
			ext: newRaidExtension("acme.raid", func(collector.PriorResults) (any, error) {
				panic("no controller")
			}),
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Nil(specs)
				s.EqualError(
					err,
					`build the spec of extension "acme.raid": collector acme.raid panicked: no controller`,
				)
			},
		},
		{
			name: "an empty host that cannot be made for an extension is an error",
			ext:  conf,
			setup: func() func() {
				calls := 0

				return gohai.SetReadlogSourcesFn(func(
					platform string,
				) (source.Sources, *readlog.Log, error) {
					calls++
					// The probe, then each platform of each built-in, come
					// first.
					if calls > 1+len(builtins)*len(gohai.SpecPlatforms()) {
						return source.Sources{}, nil, errors.New("no empty host")
					}

					return readlog.Sources(platform)
				})
			},
			validateFunc: func(specs []gohai.CollectorSpec, err error) {
				s.Nil(specs)
				s.EqualError(
					err,
					`build the spec of extension "acme.raid-conf": no empty host`,
				)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				defer tt.setup()()
			}
			tt.validateFunc(gohai.Collectors(gohai.WithExtension(tt.ext)))
		})
	}
}
