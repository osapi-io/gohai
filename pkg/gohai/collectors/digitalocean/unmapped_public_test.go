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

package digitalocean_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/digitalocean"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of digitalocean is the JSON document /metadata/v1.json of the
// metadata service. The keys of the fixture come from the documentation of
// the Droplet's metadata:
// https://docs.digitalocean.com/reference/api/metadata/droplet-properties/
// and, for the keys of each interface,
// https://docs.digitalocean.com/reference/api/metadata/network-interfaces/.
// The values are examples. The pages of the paths name the leaf of an
// address "address", and the JSON document names it "ip_address", as
// gohai and Ohai read it. The page documents ipv6 and anchor_ipv4 on the
// public interface. user_data is a different endpoint, not a key of
// v1.json.
const (
	baseURL = "http://169.254.169.254"
	doc     = "/metadata/v1.json."
	public  = doc + "interfaces.public[]."
	private = doc + "interfaces.private[]."
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		doc + "droplet_id":                  "id",
		doc + "hostname":                    "hostname",
		doc + "region":                      "region",
		doc + "public_keys[]":               "public_keys[]",
		doc + "tags[]":                      "tags[]",
		doc + "features.dhcp_enabled":       "features[]",
		doc + "floating_ip.ipv4.ip_address": "floating_ip",
		doc + "reserved_ip.ipv4.ip_address": "reserved_ip",
		doc + "dns.nameservers[]":           "ipv4_nameservers[]",
		public + "mac":                      "interfaces[].mac",
		public + "type":                     "interfaces[].type",
		public + "ipv4.ip_address":          "interfaces[].ipv4",
		public + "ipv4.netmask":             "interfaces[].ipv4_netmask",
		public + "ipv4.gateway":             "interfaces[].ipv4_gateway",
		public + "ipv6.ip_address":          "interfaces[].ipv6",
		public + "ipv6.cidr":                "interfaces[].ipv6_cidr",
		public + "ipv6.gateway":             "interfaces[].ipv6_gateway",
		public + "anchor_ipv4.ip_address":   "interfaces[].anchor_ipv4",
		private + "mac":                     "interfaces[].mac",
		private + "type":                    "interfaces[].type",
		private + "ipv4.ip_address":         "interfaces[].ipv4",
		private + "ipv4.netmask":            "interfaces[].ipv4_netmask",
		private + "ipv4.gateway":            "interfaces[].ipv4_gateway",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		doc + "vendor_data":             "secret: the cloud-init vendor data, which can hold credentials",
		doc + "floating_ip.ipv4.active": "to map in phase 2: floating_ip_active",
		doc + "reserved_ip.ipv4.active": "to map in phase 2: reserved_ip_active",
		public + "anchor_ipv4.netmask":  "to map in phase 2: interfaces[].anchor_ipv4_netmask",
		public + "anchor_ipv4.gateway":  "to map in phase 2: interfaces[].anchor_ipv4_gateway",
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
		validateFunc func(keys []string, got any, err error)
	}{
		{
			name:    "the documented v1.json decides each key",
			fixture: "testdata/documented/metadata.json",
			validateFunc: func(keys []string, got any, err error) {
				s.Require().NoError(err)
				fact, err := unmapped.Keys(got)
				s.Require().NoError(err)
				s.Empty(unmapped.Problems(keys, fact, mapped, dropped))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			out, err := os.ReadFile(tt.fixture)
			s.Require().NoError(err)
			keys, err := unmapped.Keys(out)
			s.Require().NoError(err)
			var paths map[string]json.RawMessage
			s.Require().NoError(json.Unmarshal(out, &paths))
			bodies := map[string]string{}
			for path, body := range paths {
				// A string is a text body; any other value is a JSON body.
				var text string
				if json.Unmarshal(body, &text) != nil {
					text = string(body)
				}
				bodies[baseURL+path] = text
			}
			c := digitalocean.NewWith(source.Sources{
				HTTP:   sourcetest.HTTP(bodies),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), collector.PriorResults{
				"dmi": &dmi.Info{BIOS: &dmi.BIOS{Manufacturer: "DigitalOcean"}},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
