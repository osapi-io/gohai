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

package oci_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/oci"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of oci is three JSON documents of the metadata service: the
// instance, its VNICs and its volume attachments. The keys of the fixture
// come from the documentation of the instance metadata:
// https://docs.oracle.com/en-us/iaas/Content/Compute/Tasks/gettingmetadata.htm.
// The page writes each path with a "/" at its end, and the fixture has the
// paths that the collector reads. The page documents /volumeAttachments/,
// not /allVolumeAttachments, which the collector reads: the fixture serves
// /allVolumeAttachments with the documented item of /volumeAttachments/. A
// key of metadata, freeformTags or definedTags is data: the fixture has one
// example. The values are examples.
const (
	baseURL  = "http://169.254.169.254/opc/v2"
	instance = "/instance."
	vnic     = "/vnics[]."
	volume   = "/allVolumeAttachments[]."
	attached = "volume_attachments.ocid1.volumeattachment.oc1.iad.example0001."
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		instance + "agentConfig.allPluginsDisabled":            "agent_config.are_all_plugins_disabled",
		instance + "agentConfig.managementDisabled":            "agent_config.is_management_disabled",
		instance + "agentConfig.monitoringDisabled":            "agent_config.is_monitoring_disabled",
		instance + "availabilityDomain":                        "zone",
		instance + "canonicalRegionName":                       "canonical_region_name",
		instance + "compartmentId":                             "compartment_id",
		instance + "definedTags.example-namespace.example-tag": "defined_tags.example-namespace.example-tag",
		instance + "displayName":                               "name",
		instance + "faultDomain":                               "fault_domain",
		instance + "freeformTags.example-tag":                  "freeform_tags.example-tag",
		instance + "hostname":                                  "hostname",
		instance + "id":                                        "id",
		instance + "image":                                     "image_id",
		instance + "region":                                    "region",
		instance + "regionInfo.realmDomainComponent":           "region_info.realm_domain_component",
		instance + "regionInfo.realmKey":                       "region_info.realm_key",
		instance + "regionInfo.regionIdentifier":               "region_info.region_identifier",
		instance + "regionInfo.regionKey":                      "region_info.region_key",
		instance + "shape":                                     "type",
		instance + "shapeConfig.maxVnicAttachments":            "shape_config.max_vnic_attachments",
		instance + "shapeConfig.memoryInGBs":                   "shape_config.memory_in_gbs",
		instance + "shapeConfig.networkingBandwidthInGbps":     "shape_config.networking_bandwidth_in_gbps",
		instance + "shapeConfig.ocpus":                         "shape_config.ocpus",
		instance + "state":                                     "state",
		instance + "timeCreated":                               "time_created",
		vnic + "macAddr":                                       "vnics[].mac_addr",
		vnic + "nicIndex":                                      "vnics[].nic_index",
		vnic + "privateIp":                                     "vnics[].private_ip",
		vnic + "subnetCidrBlock":                               "vnics[].subnet_cidr_block",
		vnic + "virtualRouterIp":                               "vnics[].virtual_router_ip",
		vnic + "vlanTag":                                       "vnics[].vlan_tag",
		vnic + "vnicId":                                        "vnics[].vnic_id",
		volume + "id":                                          attached + "id",
		volume + "ipv4":                                        attached + "ipv4",
		volume + "iqn":                                         attached + "iqn",
		volume + "port":                                        attached + "port",
		volume + "volumeId":                                    attached + "volume_id",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		instance + "metadata.user_data":                       "secret: the cloud-init user data, which can hold credentials",
		instance + "metadata.example-key":                     "a metadata key that a user sets, which can hold secrets",
		instance + "metadata.ssh_authorized_keys":             "to map in phase 2: public_keys[]",
		instance + "ociAdName":                                "to map in phase 2: ad_name",
		instance + "agentConfig.pluginsConfig[].name":         "to map in phase 2: agent_config.plugins[].name",
		instance + "agentConfig.pluginsConfig[].desiredState": "to map in phase 2: agent_config.plugins[].desired_state",
		vnic + "ipv6Addresses[]":                              "to map in phase 2: vnics[].ipv6_addresses[]",
		vnic + "ipv6AddressCidrs[]":                           "to map in phase 2: vnics[].ipv6_address_cidrs[]",
		vnic + "ipv6SubnetCidrBlock":                          "to map in phase 2: vnics[].ipv6_subnet_cidr_block",
		vnic + "ipv6SubnetCidrBlocks[]":                       "to map in phase 2: vnics[].ipv6_subnet_cidr_blocks[]",
		vnic + "ipv6VirtualRouterIp":                          "to map in phase 2: vnics[].ipv6_virtual_router_ip",
		vnic + "secondaryPrivateIps[]":                        "to map in phase 2: vnics[].secondary_private_ips[]",
		vnic + "secondaryPrivateIpCidrs[]":                    "to map in phase 2: vnics[].secondary_private_ip_cidrs[]",
		vnic + "subnetCidrBlocks[]":                           "to map in phase 2: vnics[].subnet_cidr_blocks[]",
		volume + "instanceId":                                 "the same value as id of /instance",
		volume + "multipathDevices[].ipv4":                    "to map in phase 2: " + attached + "multipath_devices[].ipv4",
		volume + "multipathDevices[].iqn":                     "to map in phase 2: " + attached + "multipath_devices[].iqn",
		volume + "multipathDevices[].port":                    "to map in phase 2: " + attached + "multipath_devices[].port",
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
			name:    "the documented documents decide each key",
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
			c := oci.NewWith(source.Sources{
				HTTP:   sourcetest.HTTP(bodies),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), collector.PriorResults{
				"dmi": &dmi.Info{Chassis: &dmi.Chassis{AssetTag: "OracleCloud.com"}},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
