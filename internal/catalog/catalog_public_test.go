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
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ssh"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

type CatalogPublicTestSuite struct {
	suite.Suite
}

func TestCatalogPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CatalogPublicTestSuite))
}

func (s *CatalogPublicTestSuite) TestSpecs() {
	specs, err := catalog.Specs()
	s.Require().NoError(err)
	byName := map[string]catalog.Spec{}
	for _, c := range specs {
		byName[c.Name] = c
	}

	tests := []struct {
		name         string
		validateFunc func()
	}{
		{
			name: "one spec for each built-in collector, with the reads of each platform",
			validateFunc: func() {
				s.Len(specs, len(catalog.NewRegistry().Names()))
				for _, c := range specs {
					s.Run(c.Name, func() {
						s.Len(c.Reads, len(catalog.Platforms()))
					})
				}
			},
		},
		{
			name: "each call returns its own deep copy of the list",
			validateFunc: func() {
				first, err := catalog.Specs()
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
				first[0] = catalog.Spec{Name: "changed"}
				first[dep].Dependencies[0] = "changed"
				first[field].Fields[0].Name = "changed"
				first[read].Reads[0].Platform = "changed"
				first[read].Reads[0].Files[0] = "changed"
				first[read].Reads[0].Commands[0] = "changed"

				next, err := catalog.Specs()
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
			name: "dns: its constructor, package, fields and reads",
			validateFunc: func() {
				dns := byName["dns"]
				s.Equal("dns.NewWith(src)", dns.Constructor)
				s.Equal("github.com/osapi-io/gohai/pkg/gohai/collectors/dns", dns.Package)
				s.Empty(dns.Network)
				s.Contains(dns.Fields, catalog.Field{Name: "nameservers", Type: "[]string"})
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
				s.Equal("tagged", catalog.JSONName(rt.Field(0)))
				s.Equal("Untagged", catalog.JSONName(rt.Field(1)))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc()
		})
	}
}

func (s *CatalogPublicTestSuite) TestBuildSpecs() {
	// failHost is readlog.Sources that fails from call n on.
	failHost := func(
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
	// panics is a list of one collector that panics on each host.
	panics := func(src source.Sources) []collector.Collector {
		return []collector.Collector{collector.New(
			"acme.panics",
			collector.CategoryMisc,
			func(context.Context, source.Sources, collector.PriorResults) (*struct{}, error) {
				panic("no host")
			},
		).NewWith(src)}
	}

	// declares is a list of one built-in collector that declares the reads
	// of a host with content: ssh, which reads the authorized keys in each
	// home.
	declares := func(src source.Sources) []collector.Collector {
		return []collector.Collector{ssh.NewWith(src)}
	}

	tests := []struct {
		name         string
		list         func(source.Sources) []collector.Collector
		host         func(string) (source.Sources, *readlog.Log, error)
		validateFunc func([]catalog.Spec, error)
	}{
		{
			name: "a collector adds the reads of a host with content to the reads that the list measures",
			list: declares,
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Require().NoError(err)
				s.Require().Len(got, 1)
				s.Equal(catalog.Reads{
					Platform: "debian",
					Files: []string{
						"/etc/passwd",
						"/etc/ssh/ssh_host_ecdsa_key.pub",
						"/etc/ssh/ssh_host_ed25519_key.pub",
						"/etc/ssh/ssh_host_rsa_key.pub",
						"~/.ssh/authorized_keys",
						"~/.ssh/authorized_keys2",
					},
					Commands: []string{"getent passwd", "sshd -T"},
				}, got[0].Reads[0])
			},
		},
		{
			name: "an empty host that cannot be made for the probe is an error",
			list: catalog.Builtins,
			host: failHost(1),
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.EqualError(err, "build the collector list: no empty host")
			},
		},
		{
			name: "an empty host that cannot be made for a platform is an error",
			list: catalog.Builtins,
			host: failHost(2),
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.EqualError(err, "build the collector list: no empty host")
			},
		},
		{
			name: "a collector that panics on the empty host is an error",
			list: panics,
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.EqualError(
					err,
					"build the collector list: collector acme.panics panicked: no host",
				)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(catalog.BuildSpecs(tt.list, tt.host))
		})
	}
}

func (s *CatalogPublicTestSuite) TestCloneSpecs() {
	got, err := catalog.CloneSpecs([]catalog.Spec{{Name: "a"}}, errors.New("no empty host"))
	s.Nil(got)
	s.EqualError(err, "no empty host")
}

func (s *CatalogPublicTestSuite) TestUnion() {
	tests := []struct {
		name         string
		a            []string
		b            []string
		validateFunc func([]string)
	}{
		{
			name: "a read in both lists is in the union one time, and the union is sorted",
			a:    []string{"/proc/stat", "/proc/cpuinfo"},
			b:    []string{"/sys/devices/system/cpu", "/proc/cpuinfo"},
			validateFunc: func(got []string) {
				s.Equal([]string{"/proc/cpuinfo", "/proc/stat", "/sys/devices/system/cpu"}, got)
			},
		},
		{
			name: "two empty lists are an empty list, not nil",
			validateFunc: func(got []string) {
				s.NotNil(got)
				s.Empty(got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(catalog.Union(tt.a, tt.b))
		})
	}
}

func (s *CatalogPublicTestSuite) TestHasHTTP() {
	tests := []struct {
		name         string
		c            any
		validateFunc func(bool)
	}{
		{
			name:         "a value that is not a pointer to a struct has no HTTP field",
			c:            42,
			validateFunc: func(got bool) { s.False(got) },
		},
		{
			name:         "a collector with no HTTP field reads only the host",
			c:            catalog.Builtins(source.Sources{Family: family.Debian})[0],
			validateFunc: func(got bool) { s.False(got) },
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(catalog.HasHTTP(tt.c))
		})
	}
}

func (s *CatalogPublicTestSuite) TestRegistry() {
	reg := catalog.NewRegistry()
	tests := []struct {
		name         string
		validateFunc func()
	}{
		{
			name: "has the built-in collectors, sorted",
			validateFunc: func() {
				s.Contains(reg.Names(), "platform")
				s.True(slices.IsSorted(reg.Names()))
			},
		},
		{
			name: "the names in a category",
			validateFunc: func() {
				s.Contains(reg.NamesInCategory("cloud"), "gce")
				s.Contains(reg.NamesInCategory("hardware"), "dmi")
				s.Empty(reg.NamesInCategory("nope"))
			},
		},
		{
			name: "the category of a collector",
			validateFunc: func() {
				s.Equal("cloud", reg.CategoryOf("gce"))
				s.Equal("hardware", reg.CategoryOf("dmi"))
				s.Empty(reg.CategoryOf("nope"))
			},
		},
		{
			name: "a registered extension is in it, with its category",
			validateFunc: func() {
				ext := collector.New(
					"acme.raid",
					collector.CategoryHardware,
					func(context.Context, source.Sources, collector.PriorResults) (*struct{}, error) {
						return nil, nil
					},
				)
				defer catalog.SetExtensionsFn(func() []collector.Extension {
					return []collector.Extension{ext}
				})()
				got := catalog.NewRegistry()
				s.Contains(got.Names(), "acme.raid")
				s.Contains(got.NamesInCategory("hardware"), "acme.raid")
				s.Equal("hardware", got.CategoryOf("acme.raid"))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc()
		})
	}
}

// TestEmptyHostFacts runs every collector that reads the host, not a cloud
// metadata service, on an empty host of each platform, and checks the facts
// against the schema that validate embeds.
func (s *CatalogPublicTestSuite) TestEmptyHostFacts() {
	specs, err := catalog.Specs()
	s.Require().NoError(err)
	names := []string{}
	for _, c := range specs {
		if c.Network == "" {
			names = append(names, c.Name)
		}
	}
	for _, platform := range []string{family.Debian, family.RHEL, family.Darwin} {
		s.Run(platform, func() {
			src, _, err := readlog.Sources(platform)
			s.Require().NoError(err)
			g, err := gohai.New(gohai.WithSources(src), gohai.WithCollectors(names...))
			s.Require().NoError(err)
			facts, err := g.Collect(context.Background())
			s.Require().NoError(err)
			b, err := json.Marshal(facts)
			s.Require().NoError(err)
			s.NoError(validate.JSON(b))
		})
	}
}
