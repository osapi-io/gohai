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

package azure_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/azure"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

const cannedResponse = `{
  "compute": {
    "vmId": "abcd-1234",
    "name": "web-1",
    "vmSize": "Standard_D2s_v3",
    "resourceId": "/subscriptions/xxx/resourceGroups/rg/providers/Microsoft.Compute/virtualMachines/web-1",
    "resourceGroupName": "rg",
    "location": "eastus",
    "zone": "1",
    "subscriptionId": "sub-uuid",
    "azEnvironment": "AzurePublicCloud",
    "offer": "UbuntuServer",
    "publisher": "Canonical",
    "sku": "22_04-lts-gen2",
    "version": "22.04.202311010",
    "osType": "Linux",
    "provider": "Microsoft.Compute",
    "licenseType": "Windows_Server",
    "priority": "Spot",
    "evictionPolicy": "Deallocate",
    "placementGroupId": "pg-xxx",
    "platformFaultDomain": "0",
    "platformSubFaultDomain": "0",
    "platformUpdateDomain": "1",
    "vmScaleSetName": "vmss",
    "virtualMachineScaleSet": {"id": "/subscriptions/xxx/resourceGroups/rg/providers/Microsoft.Compute/virtualMachineScaleSets/vmss"},
    "tags": "env:prod;owner:sre",
    "tagsList": [{"name": "env", "value": "prod"}],
    "userData": "dXNlcg==",
    "customData": "Y3VzdG9t",
    "isHostCompatibilityLayerVm": "true",
    "plan": {"name": "p", "publisher": "pub", "product": "prod"},
    "securityProfile": {
      "secureBootEnabled": "true",
      "virtualTpmEnabled": "false",
      "encryptionAtHost": "true",
      "securityType": "TrustedLaunch"
    },
    "publicKeys": [{"keyData": "ssh-rsa AAAA", "path": "/home/azureuser/.ssh/authorized_keys"}],
    "storageProfile": {
      "imageReference": {
        "id": "",
        "offer": "UbuntuServer",
        "publisher": "Canonical",
        "sku": "22_04-lts-gen2",
        "version": "22.04.202311010",
        "communityGalleryImageId": "/CommunityGalleries/example/Images/ubuntu/Versions/1.0.0",
        "sharedGalleryImageId": "",
        "exactVersion": "1.0.0"
      },
      "osDisk": {
        "name": "osdisk",
        "diskSizeGB": "30",
        "caching": "ReadWrite",
        "createOption": "FromImage",
        "diffDiskSettings": {"option": "Local"},
        "encryptionSettings": {"enabled": "true", "diskEncryptionKey": {"secretUrl": "https://vault.example.com/secrets/s"}},
        "image": {"uri": ""},
        "vhd": {"uri": "https://example.com/vhds/osdisk.vhd"},
        "writeAcceleratorEnabled": "false",
        "managedDisk": {"id": "/disks/osdisk", "storageAccountType": "Premium_LRS"}
      },
      "dataDisks": [{
        "name": "data0",
        "diskSizeGB": "100",
        "caching": "None",
        "createOption": "Empty",
        "writeAcceleratorEnabled": "false",
        "lun": "2",
        "bytesPerSecondThrottle": "100000000",
        "diskCapacityBytes": "107374182400",
        "image": {"uri": "https://example.com/images/data0.vhd"},
        "isSharedDisk": "false",
        "isUltraDisk": "true",
        "opsPerSecondThrottle": "5000",
        "vhd": {"uri": ""},
        "managedDisk": {"id": "/disks/data0", "storageAccountType": "Standard_LRS"}
      }],
      "resourceDisk": {"size": "16384"}
    },
    "host": {"id": "/hosts/host-1"},
    "hostGroup": {"id": "/hostgroups/hg-1"},
    "osProfile": {
      "adminUsername": "azureuser",
      "computerName": "web-1",
      "disablePasswordAuthentication": "true"
    },
    "additionalCapabilities": {"hibernationEnabled": "true"},
    "extendedLocation": {"name": "losangeles", "type": "EdgeZone"}
  },
  "network": {
    "interface": [{
      "macAddress": "000D3A1122AA",
      "ipv4": {
        "ipAddress": [{"privateIpAddress": "10.0.0.4", "publicIpAddress": "20.1.2.3"}],
        "subnet": [{"address": "10.0.0.0", "prefix": "24"}]
      },
      "ipv6": {
        "ipAddress": [{"privateIpAddress": "fd00::4", "publicIpAddress": "2603::1"}],
        "subnet": [{"address": "fd00::", "prefix": "64"}]
      }
    }]
  }
}`

const negotiationBody = `{"newest-versions": ["2023-07-01", "9999-99-99"]}`

// waagent is a host with the Azure Linux Agent at its canonical path.
var waagent = map[string]string{"/usr/sbin/waagent": "#!/bin/sh\n"}

// metadata is Azure's metadata service. A request with no api-version
// is the version negotiation, and gets negotiation; a request with one
// gets instance. err fails each request. http.RoundTripper is the
// standard library's interface, so it has no generated mock. The
// http.Client calls RoundTrip on the caller's goroutine, so the test
// reads requests with no lock.
type metadata struct {
	negotiation answer
	instance    answer
	err         error
	requests    []*http.Request
}

// answer is a status and a body.
type answer struct {
	status int
	body   string
}

// RoundTrip records req and gives the canned answer.
func (m *metadata) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	m.requests = append(m.requests, req)
	if m.err != nil {
		return nil, m.err
	}
	a := m.instance
	if req.URL.Query().Get("api-version") == "" {
		a = m.negotiation
	}

	return &http.Response{
		StatusCode: a.status,
		Status:     http.StatusText(a.status),
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(a.body)),
		Request:    req,
	}, nil
}

// apiVersion is the api-version of the instance read, or "" when there
// was none.
func (m *metadata) apiVersion() string {
	for _, req := range m.requests {
		if v := req.URL.Query().Get("api-version"); v != "" {
			return v
		}
	}

	return ""
}

// azureService answers the negotiation with negotiationBody and the
// instance read with cannedResponse.
func azureService() *metadata {
	return &metadata{
		negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
		instance:    answer{status: http.StatusOK, body: cannedResponse},
	}
}

type AzurePublicTestSuite struct {
	suite.Suite
}

func TestAzurePublicTestSuite(t *testing.T) {
	suite.Run(t, new(AzurePublicTestSuite))
}

func (s *AzurePublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the azure cloud collector, opt-in, after dmi",
			validateFunc: func(c collector.Collector) {
				s.Equal("azure", c.Name())
				s.Equal(collector.CategoryCloud, c.Category())
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Equal([]string{"dmi"}, c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(azure.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *AzurePublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		files        map[string]string
		prior        collector.FactReader
		meta         *metadata
		validateFunc func(any, error, *metadata)
	}{
		{
			name:  "a dmi fact that is not a *dmi.Info is an error",
			prior: priorOf(s.T(), map[string]any{"dmi": "not a fact"}),
			validateFunc: func(out any, err error, _ *metadata) {
				s.Nil(out)
				s.EqualError(err, "read the fact of dmi: a string, not a *dmi.Info")
			},
		},
		{
			name:  "api-version 2023-11-15 gives the physical zone, which 2023-07-01 does not have",
			files: waagent,
			meta: &metadata{
				negotiation: answer{
					status: http.StatusBadRequest,
					body:   `{"newest-versions": ["2023-11-15", "2023-07-01"]}`,
				},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse,
					`"zone": "1",`,
					`"zone": "1",`+"\n"+`    "physicalZone": "useast-AZ01",`,
					1,
				)},
			},
			validateFunc: func(out any, err error, m *metadata) {
				s.Require().NoError(err)
				s.Equal("2023-11-15", m.apiVersion())
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal("useast-AZ01", info.PhysicalZone)
			},
		},
		{
			name:  "happy path with waagent + successful version negotiation",
			files: waagent,
			meta:  azureService(),
			validateFunc: func(out any, err error, m *metadata) {
				s.Require().NoError(err)
				s.Equal("2023-07-01", m.apiVersion())
				s.Equal("true", m.requests[0].Header.Get("Metadata"))
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal(&azure.Info{
					ID:   "abcd-1234",
					Name: "web-1",
					Type: "Standard_D2s_v3",
					ResourceID: "/subscriptions/xxx/resourceGroups/rg/providers/" +
						"Microsoft.Compute/virtualMachines/web-1",
					ResourceGroupName: "rg",
					VMScaleSetName:    "vmss",
					VMScaleSetID: "/subscriptions/xxx/resourceGroups/rg/providers/" +
						"Microsoft.Compute/virtualMachineScaleSets/vmss",
					Priority:               "Spot",
					EvictionPolicy:         "Deallocate",
					Region:                 "eastus",
					Zone:                   "1",
					PlacementGroupID:       "pg-xxx",
					PlatformFaultDomain:    "0",
					PlatformSubFaultDomain: new(0),
					PlatformUpdateDomain:   "1",
					AccountUID:             "sub-uuid",
					CloudPartition:         "AzurePublicCloud",
					Offer:                  "UbuntuServer",
					Publisher:              "Canonical",
					SKU:                    "22_04-lts-gen2",
					Version:                "22.04.202311010",
					LicenseType:            "Windows_Server",
					OSType:                 "Linux",
					Provider:               "Microsoft.Compute",
					Plan: &azure.Plan{
						Name:      "p",
						Publisher: "pub",
						Product:   "prod",
					},
					StorageProfile: &azure.StorageProfile{
						OSDisk: &azure.Disk{
							Name: "osdisk", DiskSizeGB: "30", Caching: "ReadWrite",
							CreateOption: "FromImage", WriteAccelEnabled: "false",
							ManagedDisk: &azure.ManagedDisk{
								ID: "/disks/osdisk", StorageAccountType: "Premium_LRS",
							},
							DiffDiskOption:    "Local",
							EncryptionEnabled: new(true),
							VHDURI:            "https://example.com/vhds/osdisk.vhd",
						},
						DataDisks: []azure.Disk{{
							Name: "data0", DiskSizeGB: "100", Caching: "None",
							CreateOption: "Empty", WriteAccelEnabled: "false", LUN: new(2),
							ManagedDisk: &azure.ManagedDisk{
								ID: "/disks/data0", StorageAccountType: "Standard_LRS",
							},
							ImageURI:               "https://example.com/images/data0.vhd",
							BytesPerSecondThrottle: new(int64(100000000)),
							DiskCapacityBytes:      new(int64(107374182400)),
							IsSharedDisk:           new(false),
							IsUltraDisk:            new(true),
							OpsPerSecondThrottle:   new(int64(5000)),
						}},
						ImageReference: &azure.ImageReference{
							CommunityGalleryImageID: "/CommunityGalleries/example/Images/ubuntu/Versions/1.0.0",
							ExactVersion:            "1.0.0",
						},
						ResourceDiskSizeKB: new(int64(16384)),
					},
					Tags:                     "env:prod;owner:sre",
					TagsList:                 []azure.Tag{{Name: "env", Value: "prod"}},
					IsHostCompatibilityLayer: true,
					SecurityProfile: &azure.SecurityProfile{
						SecureBootEnabled: "true",
						VirtualTPMEnabled: "false",
						EncryptionAtHost:  "true",
						SecurityType:      "TrustedLaunch",
					},
					PublicKeys: []azure.PublicKey{
						{KeyData: "ssh-rsa AAAA", Path: "/home/azureuser/.ssh/authorized_keys"},
					},
					Host:      &azure.Host{ID: "/hosts/host-1"},
					HostGroup: &azure.HostGroup{ID: "/hostgroups/hg-1"},
					OSProfile: &azure.OSProfile{
						AdminUsername: "azureuser", ComputerName: "web-1",
						DisablePasswordAuthentication: "true",
					},
					AdditionalCapabilities: &azure.AdditionalCapabilities{
						HibernationEnabled: "true",
					},
					ExtendedLocation: &azure.ExtendedLocation{
						Name: "losangeles",
						Type: "EdgeZone",
					},
					Interfaces: map[string]azure.Interface{
						"000D3A1122AA": {
							MACAddress: "000D3A1122AA",
							IPv4: &azure.IPAddrs{
								IPAddresses: []azure.IPAddress{
									{PrivateIP: "10.0.0.4", PublicIP: "20.1.2.3"},
								},
								Subnets: []azure.Subnet{{Address: "10.0.0.0", Prefix: "24"}},
							},
							IPv6: &azure.IPAddrs{
								IPAddresses: []azure.IPAddress{
									{PrivateIP: "fd00::4", PublicIP: "2603::1"},
								},
								Subnets: []azure.Subnet{{Address: "fd00::", Prefix: "64"}},
							},
						},
					},
					PublicIPv4: []string{"20.1.2.3"},
					LocalIPv4:  []string{"10.0.0.4"},
					PublicIPv6: []string{"2603::1"},
					LocalIPv6:  []string{"fd00::4"},
				}, info)
				// userData and customData often hold secrets. The facts
				// leave them out.
				facts, err := json.Marshal(info)
				s.Require().NoError(err)
				s.NotContains(string(facts), "dXNlcg==")
				s.NotContains(string(facts), "Y3VzdG9t")
				// The disk's Key Vault URLs are not facts of the host.
				s.NotContains(string(facts), "vault.example.com")
				// A real 0 is kept.
				s.Contains(string(facts), `"platform_sub_fault_domain":0`)
				s.Contains(string(facts), `"is_shared_disk":false`)
			},
		},
		{
			name:  "waagent at /usr/bin detects Azure",
			files: map[string]string{"/usr/bin/waagent": "#!/bin/sh\n"},
			meta:  azureService(),
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal("abcd-1234", info.ID)
			},
		},
		{
			name: "the DMI chassis asset tag detects Azure with no agent and no lease",
			prior: &gohai.Facts{DMI: &dmi.Info{
				Chassis: &dmi.Chassis{AssetTag: "7783-7084-3265-9085-8269-3286-77"},
			}},
			meta: azureService(),
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal("abcd-1234", info.ID)
			},
		},
		{
			name: "another chassis asset tag does not detect",
			prior: &gohai.Facts{DMI: &dmi.Info{
				Chassis: &dmi.Chassis{AssetTag: "0000-0000"},
			}},
			meta: azureService(),
			validateFunc: func(out any, err error, m *metadata) {
				s.NoError(err)
				s.Exactly(nil, out)
				s.Empty(m.requests)
			},
		},
		{
			name: "DHCP option 245 detects Azure without waagent",
			files: map[string]string{
				"/var/lib/dhcp/dhclient.eth0.leases": "lease {\n  option unknown-245 12:34;\n}\n",
			},
			meta: azureService(),
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal("abcd-1234", info.ID)
			},
		},
		{
			name: "DHCP leases without signature does not detect",
			files: map[string]string{
				"/var/lib/dhcp/dhclient.eth0.leases": "lease { option routers 10.0.0.1; }\n",
			},
			meta: azureService(),
			validateFunc: func(out any, err error, m *metadata) {
				s.NoError(err)
				s.Exactly(nil, out)
				s.Empty(m.requests)
			},
		},
		{
			name: "no signal: no request",
			meta: azureService(),
			validateFunc: func(out any, err error, m *metadata) {
				s.NoError(err)
				s.Exactly(nil, out)
				s.Empty(m.requests)
			},
		},
		{
			name:  "a lun that is not a number is an error, and the other facts are kept",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse, `"lun": "2"`, `"lun": "two"`, 1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.ErrorContains(err, "read azure metadata lun")
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal("web-1", info.Name)
				s.Nil(info.StorageProfile.DataDisks[0].LUN)
			},
		},
		{
			name:  "a data disk at lun 0 keeps its lun of 0",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse, `"lun": "2"`, `"lun": "0"`, 1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal(new(0), info.StorageProfile.DataDisks[0].LUN)
				facts, err := json.Marshal(info.StorageProfile.DataDisks[0])
				s.Require().NoError(err)
				s.Contains(string(facts), `"lun":0`)
			},
		},
		{
			name:  "a disk with no lun, or an empty lun, has no lun",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse, `"lun": "2"`, `"lun": ""`, 1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Nil(info.StorageProfile.OSDisk.LUN)
				s.Nil(info.StorageProfile.DataDisks[0].LUN)
			},
		},
		{
			name:  "a resource disk of 0 is kept: the VM has no temp disk",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse, `"size": "16384"`, `"size": "0"`, 1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal(new(int64(0)), info.StorageProfile.ResourceDiskSizeKB)
			},
		},
		{
			name:  "an empty sub fault domain and resource disk do not apply, and have none",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.NewReplacer(
					`"platformSubFaultDomain": "0"`, `"platformSubFaultDomain": ""`,
					`"size": "16384"`, `"size": ""`,
				).Replace(cannedResponse)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Nil(info.PlatformSubFaultDomain)
				s.Nil(info.StorageProfile.ResourceDiskSizeKB)
			},
		},
		{
			name:  "a disk number that is not a number is an error, and the other facts are kept",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse,
					`"diskCapacityBytes": "107374182400"`,
					`"diskCapacityBytes": "100 GiB"`,
					1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.ErrorContains(err, "read azure metadata diskCapacityBytes")
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Nil(info.StorageProfile.DataDisks[0].DiskCapacityBytes)
				s.Equal(new(true), info.StorageProfile.DataDisks[0].IsUltraDisk)
			},
		},
		{
			name:  "an image reference with only the Marketplace keys has none",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.NewReplacer(
					`"/CommunityGalleries/example/Images/ubuntu/Versions/1.0.0"`, `""`,
					`"exactVersion": "1.0.0"`, `"exactVersion": ""`,
				).Replace(cannedResponse)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Nil(info.StorageProfile.ImageReference)
			},
		},
		{
			name:  "a flag that is not a boolean is an error, and the other facts are kept",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse,
					`"isHostCompatibilityLayerVm": "true"`,
					`"isHostCompatibilityLayerVm": "yes"`,
					1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.ErrorContains(err, "read azure metadata isHostCompatibilityLayerVm")
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Equal("web-1", info.Name)
				s.False(info.IsHostCompatibilityLayer)
			},
		},
		{
			name:  "an empty flag does not apply, and is false",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance: answer{status: http.StatusOK, body: strings.Replace(
					cannedResponse,
					`"isHostCompatibilityLayerVm": "true"`,
					`"isHostCompatibilityLayerVm": ""`,
					1,
				)},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.False(info.IsHostCompatibilityLayer)
			},
		},
		{
			name:  "version negotiation: 404 falls back to latest",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusNotFound},
				instance:    answer{status: http.StatusOK, body: cannedResponse},
			},
			validateFunc: func(out any, err error, m *metadata) {
				s.Require().NoError(err)
				s.Equal("2023-11-15", m.apiVersion())
				s.NotNil(out)
			},
		},
		{
			name:  "version negotiation: malformed JSON falls back to latest",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: "not json"},
				instance:    answer{status: http.StatusOK, body: cannedResponse},
			},
			validateFunc: func(_ any, err error, m *metadata) {
				s.NoError(err)
				s.Equal("2023-11-15", m.apiVersion())
			},
		},
		{
			name:  "version negotiation: empty newest-versions falls back",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: `{"newest-versions":[]}`},
				instance:    answer{status: http.StatusOK, body: cannedResponse},
			},
			validateFunc: func(_ any, err error, m *metadata) {
				s.NoError(err)
				s.Equal("2023-11-15", m.apiVersion())
			},
		},
		{
			name:  "version negotiation: no intersection falls back",
			files: waagent,
			meta: &metadata{
				negotiation: answer{
					status: http.StatusBadRequest,
					body:   `{"newest-versions":["2099-01-01", "2099-02-01"]}`,
				},
				instance: answer{status: http.StatusOK, body: cannedResponse},
			},
			validateFunc: func(_ any, err error, m *metadata) {
				s.NoError(err)
				s.Equal("2023-11-15", m.apiVersion())
			},
		},
		{
			name:  "version negotiation: the newest supported version, not the fallback",
			files: waagent,
			meta: &metadata{
				negotiation: answer{
					status: http.StatusBadRequest,
					body:   `{"newest-versions":["2019-11-01","2021-02-01","2099-01-01"]}`,
				},
				instance: answer{status: http.StatusOK, body: cannedResponse},
			},
			validateFunc: func(_ any, err error, m *metadata) {
				s.NoError(err)
				s.Equal("2021-02-01", m.apiVersion())
			},
		},
		{
			name:  "404 on main fetch is not Azure",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance:    answer{status: http.StatusNotFound},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "connection refused is not Azure",
			files: waagent,
			meta:  &metadata{err: errors.New("connection refused")},
			validateFunc: func(out any, err error, _ *metadata) {
				s.NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "malformed main JSON is an error",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance:    answer{status: http.StatusOK, body: "not json"},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.ErrorContains(err, "read azure metadata: ")
				s.Exactly(nil, out)
			},
		},
		{
			name:  "empty compute and network skip transform branches",
			files: waagent,
			meta: &metadata{
				negotiation: answer{status: http.StatusBadRequest, body: negotiationBody},
				instance:    answer{status: http.StatusOK, body: `{}`},
			},
			validateFunc: func(out any, err error, _ *metadata) {
				s.Require().NoError(err)
				info, ok := out.(*azure.Info)
				s.Require().True(ok)
				s.Empty(info.ID)
				s.Empty(info.Interfaces)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := azure.Key.NewWith(source.Sources{
				FS:     sourcetest.FS(s.T(), tt.files),
				Family: family.Debian,
				HTTP:   tt.meta,
			})
			out, err := c.Collect(context.Background(), tt.prior)
			tt.validateFunc(out, err, tt.meta)
		})
	}
}

// priorOf is a prior that gives the fact of each collector by its name,
// such as a value that is not the type of the collector.
func priorOf(
	t *testing.T,
	facts map[string]any,
) collector.FactReader {
	m := mocks.NewMockFactReader(gomock.NewController(t))
	m.EXPECT().
		Fact(gomock.Any()).
		DoAndReturn(func(k collector.Key) (any, bool) {
			v, ok := facts[k.Name()]

			return v, ok
		}).
		AnyTimes()

	return m
}
