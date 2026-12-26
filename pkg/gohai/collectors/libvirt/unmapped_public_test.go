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

package libvirt_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/libvirt"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of libvirt is four virsh commands on qemu:///system: uri,
// version, list --all, and dominfo for each domain. virsh(1)
// (https://libvirt.org/manpages/virsh.html) gives the lines of version,
// the columns of list and its states. It names no field of dominfo, so the
// dominfo fixture has the fields of the example in libvirt.go. The values
// are examples.
var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		"uri":                   "uri",
		"version.Using library": "version",
		"list[].Name":           "domains[].name",
		"list[].State":          "domains[].state",
		"dominfo.UUID":          "domains[].uuid",
		"dominfo.CPU(s)":        "domains[].vcpus",
		"dominfo.Max memory":    "domains[].max_memory",
		"dominfo.Autostart":     "domains[].autostart",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		"version.Compiled against library": "the libvirt that virsh was built with, not the one that runs",
		"version.Using API":                "the driver of the connection and its version, QEMU's for qemu:///system",
		"version.Running hypervisor":       "to map in phase 2: hypervisor_version",
		"list[].Id":                        "changes on each start of the domain, - when it is off",
		"dominfo.Id":                       "changes on each start of the domain, - when it is off",
		"dominfo.Name":                     "the same as the Name of virsh list",
		"dominfo.OS Type":                  "the kind of guest, hvm for each QEMU domain",
		"dominfo.State":                    "the same as the State of virsh list",
		"dominfo.Used memory":              "changes as the domain runs",
		"dominfo.Persistent":               "to map in phase 2: domains[].persistent",
		"dominfo.Managed save":             "changes when the domain saves its state",
	}
)

type UnmappedPublicTestSuite struct {
	suite.Suite
}

func TestUnmappedPublicTestSuite(t *testing.T) {
	suite.Run(t, new(UnmappedPublicTestSuite))
}

func (s *UnmappedPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		dir          string
		validateFunc func(source []string, got any, err error)
	}{
		{
			name: "each documented line and column of virsh is mapped or dropped",
			dir:  "testdata/documented/",
			validateFunc: func(source []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(source, fact, mapped, dropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			read := func(name string) string {
				b, err := os.ReadFile(tt.dir + name)
				s.Require().NoError(err)

				return string(b)
			}
			uri, version, list, dominfo := read(
				"uri",
			), read(
				"version",
			), read(
				"list",
			), read(
				"dominfo",
			)
			lines := strings.Split(strings.TrimSpace(list), "\n")
			header, row := strings.Fields(lines[0]), strings.Fields(lines[2])
			domain := map[string]any{}
			for i, k := range header {
				domain[k] = row[i]
			}
			keys, err := unmapped.Keys(map[string]any{
				"uri":     strings.TrimSpace(uri),
				"version": fields(version),
				"list":    []any{domain},
				"dominfo": fields(dominfo),
			})
			s.Require().NoError(err)
			virsh := "virsh -c qemu:///system "
			c := libvirt.Key.NewWith(source.Sources{
				Family: family.Debian,
				Exec: sourcetest.Commands{Out: map[string]string{
					virsh + "uri":               uri,
					virsh + "version":           version,
					virsh + "list --all":        list,
					virsh + "dominfo " + row[1]: dominfo,
				}}.Runner(s.T()),
			})
			got, err := c.Collect(context.Background(), nil)
			tt.validateFunc(keys, got, err)
		})
	}
}

// fields are the "key: value" lines of out, by key.
func fields(
	out string,
) map[string]any {
	m := map[string]any{}
	for l := range strings.Lines(out) {
		k, v, _ := strings.Cut(l, ":")
		m[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}

	return m
}
