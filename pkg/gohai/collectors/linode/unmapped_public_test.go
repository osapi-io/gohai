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

package linode_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/linode"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// Linode has no metadata service that the collector reads. Its source is
// ip -o -4 addr show on a Linode: a line for each IPv4 address, with the
// index and the name of the link, the family, the address with its prefix
// length, the broadcast, the scope, the label, and the two lifetimes
// (ip-address(8), https://man7.org/linux/man-pages/man8/ip-address.8.html).
// The dmi fact of the row says that the host is a Linode, so the apt
// sources, its other signal, are not read. The fixture has example
// addresses: eth0, the public address, and its alias eth0:1, the private.
const unmappedIPLine = "ip -o -4 addr show"

var (
	unmappedSource = []string{
		"index", "ifname", "family", "local", "brd", "scope", "label", "valid_lft", "preferred_lft",
	}

	// unmappedMapped is the field of the fact that maps each key of the
	// source.
	unmappedMapped = map[string]string{
		"local": "public_ip",
	}

	// unmappedDropped is each key of the source that the fact drops, and
	// why.
	unmappedDropped = map[string]string{
		"label":         "selects the field of local: eth0 gives public_ip, and eth0:1 private_ip",
		"index":         "the index of the link, which the network collector has",
		"ifname":        "the name of the link; label tells eth0 from its alias",
		"family":        "inet, the only family that -4 lists",
		"brd":           "the broadcast of the subnet, which the network collector has",
		"scope":         "global for each address of a link of the host",
		"valid_lft":     "changes as the lease of the address runs",
		"preferred_lft": "changes as the lease of the address runs",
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
		fixture      string
		validateFunc func(any, error)
	}{
		{
			name:    "each field of the documented ip line is mapped or dropped",
			fixture: "testdata/documented/ip-addr-show",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Contains(fact, "private_ip")
				s.Empty(unmapped.Problems(unmappedSource, fact, unmappedMapped, unmappedDropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			out, err := os.ReadFile(tt.fixture)
			s.Require().NoError(err)
			c := linode.NewWith(source.Sources{
				Family: family.Debian,
				FS:     sourcetest.FS(s.T(), nil),
				Exec: sourcetest.Commands{
					Out: map[string]string{unmappedIPLine: string(out)},
				}.Runner(
					s.T(),
				),
			})
			prior := collector.PriorResults{
				"dmi": &dmi.Info{Product: &dmi.Product{VendorName: "Linode"}},
			}
			tt.validateFunc(c.Collect(context.Background(), prior))
		})
	}
}
