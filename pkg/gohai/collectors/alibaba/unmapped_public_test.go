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

package alibaba_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/alibaba"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of alibaba is the metadata service of ECS: the tree under
// /2016-01-01/meta-data/, which the collector walks. The fixture,
// testdata/documented/metadata.json, has each path that this page of the
// Alibaba Cloud documentation lists, with example values, not the values of
// an instance:
//
//   - https://www.alibabacloud.com/help/en/ecs/user-guide/view-instance-metadata
//
// A key of the fixture is a path, and its value is the body of the path. A
// JSON body is a JSON value, so each of its keys is a key of the source. A
// path segment that is data, such as a MAC, a disk serial, a tag key or a
// role name, has one example. The page lists no user-data.

// metadataBaseURL is the address of the metadata service, with the version
// of its API.
const metadataBaseURL = "http://100.100.100.200/2016-01-01"

// The prefixes of the keys of the source and of the fact.
const (
	md      = "/meta-data/"
	eni     = md + "network/interfaces/macs/00:00:5e:00:53:01/"
	role    = md + "ram/security-credentials/example-role."
	eniFact = "network_interfaces.00:00:5e:00:53:01."
)

// The reasons that more than one key of the source shares.
const (
	roleSecret = "secret: the temporary credentials of the RAM role of the instance, which the walk does not read"
	regionSvc  = "not a fact of the host: the address of a Windows service of the region"
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		md + "disks/bp1example0000001/id":                  "disks.bp1example0000001.id",
		md + "disks/bp1example0000001/name":                "disks.bp1example0000001.name",
		md + "dns-conf/nameservers":                        "dns_nameservers[]",
		md + "eipv4":                                       "public_ipv4",
		md + "public-ipv4":                                 "public_ipv4",
		md + "public-keys/skp-example0000001/openssh-key":  "public_keys[]",
		md + "hostname":                                    "hostname",
		md + "image-id":                                    "image_id",
		md + "image/market-place/charge-type":              "marketplace.charge_type",
		md + "image/market-place/product-code":             "marketplace.product_code",
		md + "instance-id":                                 "id",
		md + "instance/instance-name":                      "name",
		md + "instance/instance-type":                      "type",
		md + "instance/instance-type-spec/max-connections": "max_connections",
		md + "instance/instance-type-spec/max-netpps":      "max_packets_per_second",
		md + "instance/max-netbw-egress":                   "max_bandwidth_egress",
		md + "instance/spot/termination-time":              "spot_termination_time",
		md + "instance/virtualization-solution":            "virtualization_solution",
		md + "instance/virtualization-solution-version":    "virtualization_solution_version",
		md + "mac":                              "mac",
		md + "network-type":                     "network_type",
		md + "ntp-conf/ntp-servers":             "ntp_servers[]",
		md + "owner-account-id":                 "account_uid",
		md + "private-ipv4":                     "private_ipv4",
		md + "region-id":                        "region",
		md + "serial-number":                    "serial_number",
		md + "source-address":                   "source_address",
		md + "tags/instance/cost-center":        "tags.cost-center",
		md + "vpc-cidr-block":                   "vpc_cidr_block",
		md + "vpc-id":                           "vpc_id",
		md + "vswitch-cidr-block":               "vswitch_cidr_block",
		md + "vswitch-id":                       "vswitch_id",
		md + "zone-id":                          "zone",
		eni + "gateway":                         eniFact + "gateway",
		eni + "ipv4-associations/198.51.100.20": eniFact + "ipv4_associations.198.51.100.20",
		eni + "ipv4-prefixes":                   eniFact + "ipv4_prefixes[]",
		eni + "ipv6-gateway":                    eniFact + "ipv6_gateway",
		eni + "ipv6-prefixes":                   eniFact + "ipv6_prefixes[]",
		eni + "ipv6s":                           eniFact + "ipv6s[]",
		eni + "netmask":                         eniFact + "netmask",
		eni + "network-interface-id":            eniFact + "network_interface_id",
		eni + "primary-ip-address":              eniFact + "primary_ip_address",
		eni + "private-ipv4s":                   eniFact + "private_ipv4s[]",
		eni + "vpc-cidr-block":                  eniFact + "vpc_cidr_block",
		eni + "vpc-id":                          eniFact + "vpc_id",
		eni + "vpc-ipv6-cidr-blocks":            eniFact + "vpc_ipv6_cidr_blocks[]",
		eni + "vswitch-cidr-block":              eniFact + "vswitch_cidr_block",
		eni + "vswitch-id":                      eniFact + "vswitch_id",
		eni + "vswitch-ipv6-cidr-block":         eniFact + "vswitch_ipv6_cidr_block",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		md + "kms-server":                   regionSvc,
		md + "wsus-server/wu-server":        regionSvc,
		md + "wsus-server/wu-status-server": regionSvc,
		role + "AccessKeyId":                roleSecret,
		role + "AccessKeySecret":            roleSecret,
		role + "Code":                       roleSecret,
		role + "Expiration":                 roleSecret,
		role + "LastUpdated":                roleSecret,
		role + "SecurityToken":              roleSecret,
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
			name:    "the documented tree decides each key of the metadata service",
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
			raw, err := os.ReadFile(tt.fixture)
			s.Require().NoError(err)
			var paths map[string]any
			s.Require().NoError(json.Unmarshal(raw, &paths))
			leaves := make(map[string]string, len(paths))
			for path, v := range paths {
				body, ok := v.(string)
				if !ok {
					out, err := json.Marshal(v)
					s.Require().NoError(err)
					body = string(out)
				}
				leaves[metadataBaseURL+path] = body
			}
			keys, err := unmapped.Keys(raw)
			s.Require().NoError(err)
			c := alibaba.Key.NewWith(source.Sources{
				HTTP:   sourcetest.Tree(leaves),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), &gohai.Facts{
				DMI: &dmi.Info{Product: &dmi.Product{VendorName: "Alibaba Cloud"}},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
