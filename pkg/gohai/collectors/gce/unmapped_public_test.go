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

package gce_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/gce"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of gce is one JSON document, /?recursive=true, which has the
// instance and the project. The keys of the fixture come from the
// predefined metadata keys:
// https://docs.cloud.google.com/compute/docs/metadata/predefined-metadata-keys.
// The page names each key as a path, such as cpu-platform. The recursive
// document names it in camelCase, such as cpuPlatform, and a directory of
// a list, such as licenses/, is an array of objects. A key of attributes,
// guestAttributes or partnerAttributes is data: the fixture has one
// example. The values are examples.
const (
	baseURL   = "http://metadata.google.internal./computeMetadata/v1"
	instance  = "/?recursive=true.instance."
	project   = "/?recursive=true.project."
	nic       = instance + "networkInterfaces[]."
	disk      = instance + "disks[]."
	account   = instance + "serviceAccounts.default."
	attribute = "a metadata attribute that a user sets: the collector keeps no attributes, which can hold secrets"
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		instance + "id":                           "id",
		instance + "name":                         "name",
		instance + "hostname":                     "hostname",
		instance + "cpuPlatform":                  "cpu_platform",
		instance + "machineType":                  "type",
		instance + "image":                        "image_id",
		instance + "description":                  "description",
		instance + "tags[]":                       "tags[]",
		instance + "scheduling.preemptible":       "preemptible",
		instance + "scheduling.automaticRestart":  "automatic_restart",
		instance + "scheduling.onHostMaintenance": "on_host_maintenance",
		instance + "maintenanceEvent":             "maintenance_event",
		instance + "zone":                         "zone",
		instance + "licenses[].id":                "licenses[]",
		instance + "virtualClock.driftToken":      "virtual_clock_drift_token",
		project + "projectId":                     "project_uid",
		project + "numericProjectId":              "numeric_project_id",
		disk + "deviceName":                       "disks[].device_name",
		disk + "index":                            "disks[].index",
		disk + "interface":                        "disks[].interface",
		disk + "mode":                             "disks[].mode",
		disk + "type":                             "disks[].type",
		nic + "accessConfigs[].externalIp":        "network_interfaces[].access_configs[].external_ip",
		nic + "accessConfigs[].type":              "network_interfaces[].access_configs[].type",
		nic + "dnsServers[]":                      "network_interfaces[].dns_servers[]",
		nic + "forwardedIps[]":                    "network_interfaces[].forwarded_ips[]",
		nic + "gateway":                           "network_interfaces[].gateway",
		nic + "ip":                                "network_interfaces[].ip",
		nic + "ipAliases[]":                       "network_interfaces[].ip_aliases[]",
		nic + "mac":                               "network_interfaces[].mac",
		nic + "mtu":                               "network_interfaces[].mtu",
		nic + "network":                           "network_interfaces[].network",
		nic + "subnetmask":                        "network_interfaces[].subnetmask",
		nic + "targetInstanceIps[]":               "network_interfaces[].target_instance_ips[]",
		account + "aliases[]":                     "service_accounts[].aliases[]",
		account + "email":                         "service_accounts[].email",
		account + "scopes[]":                      "service_accounts[].scopes[]",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		instance + "attributes.enable-osconfig":                       attribute,
		instance + "attributes.physical_host_topology":                attribute,
		project + "attributes.disable-legacy-endpoints":               attribute,
		project + "attributes.enable-guest-attributes":                attribute,
		project + "attributes.enable-os-inventory":                    attribute,
		project + "attributes.enable-osconfig":                        attribute,
		project + "attributes.enable-oslogin":                         attribute,
		project + "attributes.enable-windows-ssh":                     attribute,
		project + "attributes.google-compute-default-data-protection": attribute,
		project + "attributes.google-compute-default-region":          attribute,
		project + "attributes.google-compute-default-zone":            attribute,
		project + "attributes.osconfig-poll-interval":                 attribute,
		project + "attributes.ssh-keys":                               attribute,
		project + "attributes.sshKeys":                                attribute,
		project + "attributes.vmdnssetting":                           attribute,
		instance + "gceWorkloadCertificates.configStatus":             "deprecated: the status of the workload certificates, not a fact of the host",
		instance + "gceWorkloadCertificates.trustAnchors":             "deprecated: the CA certificates of the workload identities, not a fact of the host",
		instance + "gceWorkloadCertificates.workloadIdentities":       "secret: the private keys of the workload identities",
		instance + "guestAttributes.example-namespace.example-key":    "a value that a program on the guest writes, not a fact of the host",
		instance + "partnerAttributes.example-namespace.example-key":  "a value that a partner sets for its integration, not a fact of the host",
		instance + "legacyEndpointAccess.0.1":                         "whether the retired v0.1 endpoint answers, not a fact of the host",
		instance + "legacyEndpointAccess.v1beta1":                     "whether the retired v1beta1 endpoint answers, not a fact of the host",
		instance + "preempted":                                        "changes when Compute Engine preempts the instance; preemptible is the fact",
		account + "identity":                                          "secret: an identity token of the service account",
		account + "token":                                             "secret: an access token of the service account",
		nic + "forwardedIpv6s[]":                                      "to map in phase 2: network_interfaces[].forwarded_ipv6s[]",
		nic + "gatewayIpv6":                                           "to map in phase 2: network_interfaces[].gateway_ipv6",
		nic + "ipv6":                                                  "to map in phase 2: network_interfaces[].ipv6",
		nic + "ipv6s[]":                                               "to map in phase 2: network_interfaces[].ipv6s[]",
		nic + "physicalNicId":                                         "to map in phase 2: network_interfaces[].physical_nic_id",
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
			name:    "the documented recursive document decides each key",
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
			c := gce.NewWith(source.Sources{
				HTTP:   sourcetest.HTTP(bodies),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), collector.PriorResults{
				"dmi": &dmi.Info{Product: &dmi.Product{Name: "Google Compute Engine"}},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
