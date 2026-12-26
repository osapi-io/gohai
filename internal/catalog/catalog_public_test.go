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
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ssh"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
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
			name: "each read of a collector on one of its host fixtures is a read that the list names",
			validateFunc: func() {
				dirs, err := filepath.Glob("../../pkg/gohai/collectors/*/testdata/*/fs")
				s.Require().NoError(err)
				s.NotEmpty(dirs)
				byPackage := map[string]catalog.Spec{}
				for _, c := range specs {
					byPackage[path.Base(c.Package)] = c
				}
				for _, fsDir := range dirs {
					dir := filepath.Dir(fsDir)
					spec := byPackage[filepath.Base(filepath.Dir(filepath.Dir(dir)))]
					s.Run(spec.Name+"/"+filepath.Base(dir), func() {
						s.Empty(unnamedReads(s.T(), spec, dir))
					})
				}
			},
		},
		{
			name: "one spec for each built-in collector, with the reads of each platform",
			validateFunc: func() {
				s.Len(specs, len(catalog.NewRegistry().Names()))
				for _, c := range specs {
					s.Run(c.Name, func() {
						s.Len(c.Reads, len(family.Listed()))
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
				s.Equal("dns.Key.NewWith(src)", dns.Constructor)
				s.Equal("github.com/osapi-io/gohai/pkg/gohai/collectors/dns", dns.Package)
				s.Empty(dns.Network)
				s.Contains(dns.Fields, catalog.Field{
					Name: "nameservers",
					Type: "[]string",
					Doc:  "The nameserver lines of /etc/resolv.conf, in order.",
				})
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
				s.Equal("ec2.Key.NewWith(src)", ec2.Constructor)
				s.Equal("the metadata service of ec2, over HTTP", ec2.Network)
				linode := byName["linode"]
				s.Equal("linode.Key.NewWith(src)", linode.Constructor)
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
	panics := []collector.Extension{collector.New(
		"acme.panics",
		collector.CategoryMisc,
		func(context.Context, source.Sources, collector.FactReader) (*struct{}, error) {
			panic("no host")
		},
	)}

	// declares is a list of one built-in collector that declares the reads
	// of a host with content: ssh, which reads the authorized keys in each
	// home.
	declares := []collector.Extension{ssh.Key}

	tests := []struct {
		name         string
		list         []collector.Extension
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
			list: catalog.Builtins(),
			host: failHost(1),
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.EqualError(err, "build the collector list: no empty host")
			},
		},
		{
			name: "an empty host that cannot be made for a platform is an error",
			list: catalog.Builtins(),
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

func (s *CatalogPublicTestSuite) TestBuiltinSpecs() {
	tests := []struct {
		name         string
		host         func(string) (source.Sources, *readlog.Log, error)
		validateFunc func([]catalog.Spec, error)
	}{
		{
			name: "a built-in has the constructor of its key and the fields of its Facts field",
			host: readlog.Sources,
			validateFunc: func(got []catalog.Spec, err error) {
				s.Require().NoError(err)
				s.Require().Len(got, 1)
				s.Equal("ssh.Key.NewWith(src)", got[0].Constructor)
				s.NotEmpty(got[0].Fields)
			},
		},
		{
			name: "an empty host that cannot be made is an error",
			host: func(string) (source.Sources, *readlog.Log, error) {
				return source.Sources{}, nil, errors.New("no empty host")
			},
			validateFunc: func(got []catalog.Spec, err error) {
				s.Nil(got)
				s.EqualError(err, "build the collector list: no empty host")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(catalog.BuiltinSpecs([]collector.Extension{ssh.Key}, tt.host))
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
					func(context.Context, source.Sources, collector.FactReader) (*struct{}, error) {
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

// unnamedReads runs the collector of spec on the host fixture in dir, and
// returns each read that the list of spec does not name for the platform of
// the fixture. A file is named by a path of the list, a directory above it,
// a pattern of the list that it matches, or ~/ for each home that the
// fixture lists. A command is named by its program.
func unnamedReads(
	t *testing.T,
	spec catalog.Spec,
	dir string,
) []string {
	src := sourcetest.Host(t, dir)
	// The family is given, as on the empty host of the list, so that the
	// read of os-release that finds it is not in the log.
	src.Family = family.FromFS(src.FS)
	logged, log := readlog.Logged(src)
	for _, k := range catalog.Builtins() {
		if k.Name() == spec.Name {
			_, err := catalog.ReadsOf(k.NewWith(logged), src.Family)
			require.NoError(t, err)
		}
	}
	platform := src.Family
	if platform != family.Debian && platform != family.Darwin {
		platform = family.RHEL
	}
	var named catalog.Reads
	for _, r := range spec.Reads {
		if r.Platform == platform {
			named = r
		}
	}
	homes := fixtureHomes(src)
	var out []string
	for _, f := range log.Files() {
		if !slices.ContainsFunc(named.Files, func(n string) bool {
			return namesFile(n, f, homes)
		}) {
			out = append(out, f)
		}
	}
	for _, cmd := range log.Commands() {
		program := strings.Fields(cmd)[0]
		if !slices.ContainsFunc(named.Commands, func(n string) bool {
			return strings.Fields(n)[0] == program
		}) {
			out = append(out, cmd)
		}
	}

	return out
}

// namesFile reports whether the read n of a list names the file f.
func namesFile(
	n string,
	f string,
	homes []string,
) bool {
	if rest, ok := strings.CutPrefix(n, "~/"); ok {
		return slices.ContainsFunc(homes, func(h string) bool {
			return namesFile(path.Join(h, rest), f, nil)
		})
	}
	if ok, err := path.Match(n, f); err == nil && ok {
		return true
	}

	return f == n || strings.HasPrefix(f, n+"/")
}

// fixtureHomes are the homes of the users that a host fixture lists: its
// getent passwd, its /etc/passwd, and its dscl on macOS.
func fixtureHomes(
	src source.Sources,
) []string {
	var homes []string
	add := func(out []byte, field int, sep string) {
		for _, line := range strings.Split(string(out), "\n") {
			f := strings.Split(line, sep)
			if sep == " " {
				f = strings.Fields(line)
			}
			if len(f) > field && f[field] != "" {
				homes = append(homes, f[field])
			}
		}
	}
	ctx := context.Background()
	if out, err := src.Exec.Execute(ctx, "getent", "passwd"); err == nil {
		add(out, 5, ":")
	}
	if out, err := src.FS.ReadFile("/etc/passwd"); err == nil {
		add(out, 5, ":")
	}
	if out, err := src.Exec.Execute(
		ctx,
		"dscl",
		".",
		"-list",
		"/Users",
		"NFSHomeDirectory",
	); err == nil {
		add(out, 1, " ")
	}

	return homes
}
