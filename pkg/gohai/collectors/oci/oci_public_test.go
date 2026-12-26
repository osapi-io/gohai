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
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/oci"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

func ociPrior() collector.FactReader {
	return &gohai.Facts{
		DMI: &dmi.Info{Chassis: &dmi.Chassis{AssetTag: "OracleCloud.com"}},
	}
}

const instanceResponse = `{
  "id": "ocid1.instance.oc1.phx.xxx",
  "displayName": "prod-1",
  "hostname": "prod-1",
  "shape": "VM.Standard.E4.Flex",
  "shapeConfig": {"ocpus": 2.0, "memoryInGBs": 16.0, "maxVnicAttachments": 2, "gpus": 0},
  "image": "ocid1.image.oc1.phx.yyy",
  "region": "phx",
  "canonicalRegionName": "us-phoenix-1",
  "availabilityDomain": "pPrU:PHX-AD-1",
  "ociAdName": "phx-ad-1",
  "faultDomain": "FAULT-DOMAIN-1",
  "compartmentId": "ocid1.compartment.oc1..zzz",
  "tenantId": "ocid1.tenancy.oc1..www",
  "state": "RUNNING",
  "timeCreated": 1713000000000,
  "metadata": {
    "ssh_authorized_keys": "ssh-rsa AAAAexample1 alice@example.com\nssh-ed25519 AAAAexample2 bob@example.com\n",
    "user_data": "I2Nsb3VkLWNvbmZpZw==",
    "owner": "sre"
  },
  "freeformTags": {"env": "prod"},
  "definedTags": {"Operations": {"CostCenter": "42"}, "Oracle-Tags": {"CreatedBy": "ops"}},
  "regionInfo": {"realmKey": "oc1", "regionKey": "PHX", "regionIdentifier": "us-phoenix-1"},
  "agentConfig": {
    "managementDisabled": false,
    "monitoringDisabled": true,
    "allPluginsDisabled": false,
    "pluginsConfig": [
      {"name": "Compute Instance Monitoring", "desiredState": "ENABLED"},
      {"name": "Bastion", "desiredState": "DISABLED"}
    ]
  },
  "availabilityConfig": {"isLiveMigrationPreferred": true, "recoveryAction": "RESTORE_INSTANCE"},
  "instancePoolId": "ocid1.instancepool.oc1.phx.pool1",
  "dedicatedVmHostId": "ocid1.dedicatedvmhost.oc1.phx.host1",
  "launchOptions": {
    "bootVolumeType": "PARAVIRTUALIZED",
    "firmware": "UEFI_64",
    "networkType": "PARAVIRTUALIZED",
    "remoteDataVolumeType": "PARAVIRTUALIZED",
    "isConsistentVolumeNamingEnabled": true,
    "isPvEncryptionInTransitEnabled": true
  },
  "sourceDetails": {
    "sourceType": "image",
    "imageId": "ocid1.image.oc1.phx.src",
    "bootVolumeSizeInGBs": 50,
    "kmsKeyId": "ocid1.key.oc1.phx.k1"
  },
  "platformConfig": {"type": "AMD_VM", "isSecureBootEnabled": true, "isMeasuredBootEnabled": false}
}`

const vnicsResponse = `[
  {
    "vnicId": "ocid1.vnic.oc1.phx.aaa",
    "privateIp": "10.0.1.5",
    "secondaryPrivateIps": ["10.0.1.6"],
    "secondaryPrivateIpCidrs": ["10.0.1.6/32"],
    "ipv6Addresses": ["2001:db8::5"],
    "ipv6AddressCidrs": ["2001:db8::5/128"],
    "macAddr": "02:00:17:01:02:03",
    "subnetCidrBlock": "10.0.1.0/24",
    "subnetCidrBlocks": ["10.0.1.0/24"],
    "ipv6SubnetCidrBlock": "2001:db8::/64",
    "ipv6SubnetCidrBlocks": ["2001:db8::/64"],
    "nicIndex": 0,
    "vlanTag": 2000,
    "virtualRouterIp": "10.0.1.1",
    "ipv6VirtualRouterIp": "2001:db8::1"
  }
]`

const volumesResponse = `[
  {"id": "ocid1.volumeattachment.oc1.phx.bbb", "attachmentType": "paravirtualized", "displayName": "boot", "volumeId": "ocid1.volume.oc1.phx.ccc", "lifecycleState": "ATTACHED", "device": "/dev/oracleoci/oraclevdb"},
  {
    "id": "ocid1.volumeattachment.oc1.phx.ddd",
    "attachmentType": "iscsi",
    "volumeId": "ocid1.volume.oc1.phx.eee",
    "ipv4": "192.0.2.10",
    "iqn": "iqn.2015-12.com.example:volume",
    "port": 3260,
    "multipathDevices": [
      {"ipv4": "192.0.2.11", "iqn": "iqn.2015-12.com.example:volume", "port": 3260},
      {"ipv4": "192.0.2.12", "iqn": "iqn.2015-12.com.example:volume", "port": 3260}
    ]
  }
]`

type OCIPublicTestSuite struct {
	suite.Suite
}

func TestOCIPublicTestSuite(t *testing.T) {
	suite.Run(t, new(OCIPublicTestSuite))
}

func (s *OCIPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		c            collector.Collector
		validateFunc func(collector.Collector)
	}{
		{
			name: "New: its name, category, default and dependencies",
			c:    oci.Key.NewWith(source.Sources{}),
			validateFunc: func(c collector.Collector) {
				s.Equal("oci", c.Name())
				s.Equal("cloud", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Equal([]string{"dmi"}, c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.c)
		})
	}
}

// handlerFunc wires an httptest router that matches OCI's three
// endpoints. Missing paths return 404 so tests exercise the
// tolerate-missing branches.
func handler(
	instance, vnics, volumes string,
	gotAuth *string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*gotAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/instance":
			if instance == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(instance))
		case "/vnics":
			if vnics == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(vnics))
		case "/allVolumeAttachments":
			if volumes == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(volumes))
		default:
			http.NotFound(w, r)
		}
	}
}

// failOn answers path with a 500, the instance with instance, and every
// other path with "[]".
func failOn(
	path string,
	instance string,
) http.HandlerFunc {
	return statusOn(path, http.StatusInternalServerError, instance)
}

// statusOn answers path with status, the instance with instance, and
// every other path with "[]".
func statusOn(
	path string,
	status int,
	instance string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case path:
			w.WriteHeader(status)
		case "/instance":
			_, _ = w.Write([]byte(instance))
		default:
			_, _ = w.Write([]byte("[]"))
		}
	}
}

func (s *OCIPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		family       string // the host's family; zero is debian
		prior        collector.FactReader
		instance     string
		vnics        string
		volumes      string
		handler      http.HandlerFunc // overrides the default when set
		closed       bool
		cancelOn     string // a path whose request cancels the collection
		validateFunc func(any, bool, string, error)
	}{
		{
			name:  "a dmi fact that is not a *dmi.Info is an error",
			prior: priorOf(s.T(), map[string]any{"dmi": "not a fact"}),
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Nil(out)
				s.EqualError(err, "read the fact of dmi: a string, not a *dmi.Info")
			},
		},
		{
			name:     "macOS with no dmi fact is not OCI: no request",
			family:   family.Darwin,
			prior:    &gohai.Facts{},
			instance: instanceResponse,
			validateFunc: func(out any, httpCalled bool, _ string, err error) {
				s.Require().NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "happy path populates all three sections",
			instance: instanceResponse,
			vnics:    vnicsResponse,
			volumes:  volumesResponse,
			validateFunc: func(out any, _ bool, gotAuth string, err error) {
				s.Require().NoError(err)
				info, ok := out.(*oci.Info)
				s.Require().True(ok)
				s.Equal("Bearer Oracle", gotAuth)
				s.Require().NotNil(info)
				s.Equal("ocid1.instance.oc1.phx.xxx", info.ID)
				s.Equal("VM.Standard.E4.Flex", info.Type)
				s.Require().NotNil(info.ShapeConfig)
				s.InDelta(2.0, info.ShapeConfig.OCPUs, 0.01)
				s.Equal("us-phoenix-1", info.CanonicalRegionName)
				s.Require().NotNil(info.RegionInfo)
				s.Equal("PHX", info.RegionInfo.RegionKey)
				s.Equal("phx-ad-1", info.ADName)
				s.Equal([]oci.VNIC{{
					VNICID:                  "ocid1.vnic.oc1.phx.aaa",
					PrivateIP:               "10.0.1.5",
					VLANTag:                 new(2000),
					MACAddr:                 "02:00:17:01:02:03",
					VirtualRouterIP:         "10.0.1.1",
					SubnetCIDRBlock:         "10.0.1.0/24",
					NICIndex:                new(0),
					SecondaryPrivateIPs:     []string{"10.0.1.6"},
					SecondaryPrivateIPCIDRs: []string{"10.0.1.6/32"},
					SubnetCIDRBlocks:        []string{"10.0.1.0/24"},
					IPv6Addresses:           []string{"2001:db8::5"},
					IPv6AddressCIDRs:        []string{"2001:db8::5/128"},
					IPv6SubnetCIDRBlock:     "2001:db8::/64",
					IPv6SubnetCIDRBlocks:    []string{"2001:db8::/64"},
					IPv6VirtualRouterIP:     "2001:db8::1",
				}}, info.VNICs)
				s.Require().Len(info.VolumeAttachments, 2)
				va, ok := info.VolumeAttachments["ocid1.volumeattachment.oc1.phx.bbb"]
				s.Require().True(ok)
				s.Equal("ATTACHED", va.LifecycleState)
				s.Empty(va.MultipathDevices)
				s.Equal([]oci.MultipathDevice{
					{IPv4: "192.0.2.11", IQN: "iqn.2015-12.com.example:volume", Port: 3260},
					{IPv4: "192.0.2.12", IQN: "iqn.2015-12.com.example:volume", Port: 3260},
				}, info.VolumeAttachments["ocid1.volumeattachment.oc1.phx.ddd"].MultipathDevices)

				// New typed fields from Ohai blind compute dump.
				s.Require().NotNil(info.AgentConfig)
				s.False(info.AgentConfig.IsManagementDisabled)
				s.True(info.AgentConfig.IsMonitoringDisabled)
				s.False(info.AgentConfig.AllPluginsDisabled)
				s.Equal([]oci.AgentPlugin{
					{Name: "Compute Instance Monitoring", DesiredState: "ENABLED"},
					{Name: "Bastion", DesiredState: "DISABLED"},
				}, info.AgentConfig.Plugins)
				s.Require().NotNil(info.AvailabilityConfig)
				s.True(info.AvailabilityConfig.IsLiveMigrationPreferred)
				s.Equal("RESTORE_INSTANCE", info.AvailabilityConfig.RecoveryAction)
				s.Equal("ocid1.instancepool.oc1.phx.pool1", info.InstancePoolID)
				s.Equal("ocid1.dedicatedvmhost.oc1.phx.host1", info.DedicatedVMHostID)
				s.Require().NotNil(info.LaunchOptions)
				s.Equal("PARAVIRTUALIZED", info.LaunchOptions.BootVolumeType)
				s.Equal("UEFI_64", info.LaunchOptions.Firmware)
				// Each line of ssh_authorized_keys is a key.
				s.Equal([]string{
					"ssh-rsa AAAAexample1 alice@example.com",
					"ssh-ed25519 AAAAexample2 bob@example.com",
				}, info.PublicKeys)
				// The other keys of the instance metadata and user_data are
				// data for software in the guest. The facts leave them out.
				facts, err := json.Marshal(info)
				s.Require().NoError(err)
				s.NotContains(string(facts), "I2Nsb3VkLWNvbmZpZw==")
				s.NotContains(string(facts), `"owner"`)
				s.True(info.LaunchOptions.IsPVEncryptionInTransitEnabled)
				s.Require().NotNil(info.SourceDetails)
				s.Equal("image", info.SourceDetails.SourceType)
				s.Equal(50, info.SourceDetails.BootVolumeSizeInGBs)
				yes, no := true, false
				s.Equal(&oci.PlatformConfig{
					Type:                  "AMD_VM",
					IsSecureBootEnabled:   &yes,
					IsMeasuredBootEnabled: &no,
				}, info.PlatformConfig)
				s.Equal(map[string]map[string]string{
					"Operations":  {"CostCenter": "42"},
					"Oracle-Tags": {"CreatedBy": "ops"},
				}, info.DefinedTags)
			},
		},
		{
			name:     "a VNIC keeps a nic index and a VLAN tag of 0, and has none with no key",
			instance: instanceResponse,
			vnics: `[
  {"vnicId": "ocid1.vnic.oc1.phx.zero", "nicIndex": 0, "vlanTag": 0},
  {"vnicId": "ocid1.vnic.oc1.phx.one", "nicIndex": 1, "vlanTag": 100},
  {"vnicId": "ocid1.vnic.oc1.phx.none"}
]`,
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				info, ok := out.(*oci.Info)
				s.Require().True(ok)
				s.Equal([]oci.VNIC{
					{VNICID: "ocid1.vnic.oc1.phx.zero", NICIndex: new(0), VLANTag: new(0)},
					{VNICID: "ocid1.vnic.oc1.phx.one", NICIndex: new(1), VLANTag: new(100)},
					{VNICID: "ocid1.vnic.oc1.phx.none"},
				}, info.VNICs)
				facts, err := json.Marshal(info.VNICs)
				s.Require().NoError(err)
				s.Contains(string(facts), `"vlan_tag":0,`)
				s.Contains(string(facts), `"nic_index":0}`)
			},
		},
		{
			name:     "missing vnics and volumes tolerated",
			instance: instanceResponse,
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				info, ok := out.(*oci.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Empty(info.VNICs)
				s.Empty(info.VolumeAttachments)
			},
		},
		{
			name: "dmi says not OCI short-circuits",
			prior: &gohai.Facts{
				DMI: &dmi.Info{Chassis: &dmi.Chassis{AssetTag: "Something Else"}},
			},
			validateFunc: func(out any, httpCalled bool, _ string, err error) {
				s.Require().NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "dmi with no chassis table is not OCI, and is not probed",
			prior: &gohai.Facts{DMI: &dmi.Info{}},
			validateFunc: func(out any, httpCalled bool, _ string, err error) {
				s.Require().NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "no dmi in prior fails open",
			prior:    &gohai.Facts{},
			instance: instanceResponse,
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				info, ok := out.(*oci.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("VM.Standard.E4.Flex", info.Type)
			},
		},
		{
			name:    "no dmi in prior: a 403 on the instance is another service, not OCI",
			prior:   &gohai.Facts{},
			handler: statusOn("/instance", http.StatusForbidden, ""),
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:    "no dmi in prior: a 500 on the instance is still an error",
			prior:   &gohai.Facts{},
			handler: failOn("/instance", ""),
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().EqualError(err, "oci: unexpected status 500 from /instance")
				s.Exactly(nil, out)
			},
		},
		{
			name:    "dmi says OCI: a 403 on the instance is an error",
			handler: statusOn("/instance", http.StatusForbidden, ""),
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().EqualError(err, "oci: unexpected status 403 from /instance")
				s.Exactly(nil, out)
			},
		},
		{
			name: "404 on instance drops silently",
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "volumes with empty id are skipped",
			instance: instanceResponse,
			volumes:  `[{"id": "", "lifecycleState": "ATTACHED"}, {"id": "ocid1.va.oc1.bbb", "lifecycleState": "ATTACHED"}]`,
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				info, ok := out.(*oci.Info)
				s.Require().True(ok)
				s.Require().Len(info.VolumeAttachments, 1)
				_, found := info.VolumeAttachments["ocid1.va.oc1.bbb"]
				s.True(found)
			},
		},
		{
			name:    "a 500 on the instance is an error",
			handler: failOn("/instance", ""),
			validateFunc: func(got any, _ bool, _ string, err error) {
				s.Require().EqualError(err, "oci: unexpected status 500 from /instance")
				s.Nil(got)
			},
		},
		{
			name:   "connection refused drops silently",
			closed: true,
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "malformed instance JSON surfaces error",
			instance: "not json",
			validateFunc: func(got any, _ bool, _ string, err error) {
				s.Require().ErrorContains(err, "oci: decode /instance")
				s.Nil(got)
			},
		},
		{
			name:     "malformed vnics JSON is an error",
			instance: instanceResponse,
			vnics:    "not json",
			validateFunc: func(got any, _ bool, _ string, err error) {
				s.Require().ErrorContains(err, "oci: decode /vnics")
				s.Nil(got)
			},
		},
		{
			name:     "a 500 on /vnics is an error",
			instance: instanceResponse,
			handler:  failOn("/vnics", instanceResponse),
			validateFunc: func(got any, _ bool, _ string, err error) {
				s.Require().EqualError(err, "oci: unexpected status 500 from /vnics")
				s.Nil(got)
			},
		},
		{
			name:     "malformed volumes JSON is an error",
			instance: instanceResponse,
			volumes:  "not json",
			validateFunc: func(got any, _ bool, _ string, err error) {
				s.Require().ErrorContains(err, "oci: decode /allVolumeAttachments")
				s.Nil(got)
			},
		},
		{
			name:     "a 500 on /allVolumeAttachments is an error",
			instance: instanceResponse,
			handler:  failOn("/allVolumeAttachments", instanceResponse),
			validateFunc: func(got any, _ bool, _ string, err error) {
				s.Require().EqualError(err, "oci: unexpected status 500 from /allVolumeAttachments")
				s.Nil(got)
			},
		},
		{
			name:     "cancelled while vnics is read: the cancellation is the error",
			instance: instanceResponse,
			vnics:    "[]",
			volumes:  "[]",
			cancelOn: "/vnics",
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "cancelled while allVolumeAttachments is read: the cancellation is the error",
			instance: instanceResponse,
			vnics:    "[]",
			volumes:  "[]",
			cancelOn: "/allVolumeAttachments",
			validateFunc: func(out any, _ bool, _ string, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, out)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var gotAuth string
			h := tt.handler
			if h == nil {
				h = handler(tt.instance, tt.vnics, tt.volumes, &gotAuth)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var httpCalled bool
			// The collector asks for /opc/v2/...; the handler serves the paths
			// under it.
			srv := httptest.NewServer(http.StripPrefix("/opc/v2", http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					httpCalled = true
					if tt.cancelOn != "" && r.URL.Path == tt.cancelOn {
						cancel()
						<-r.Context().Done()
						return
					}
					h(w, r)
				},
			)))
			if tt.closed {
				srv.Close()
			} else {
				defer srv.Close()
			}

			c := oci.Key.NewWith(source.Sources{
				HTTP:   sourcetest.Server(srv.URL),
				Family: cmp.Or(tt.family, family.Debian),
			})

			prior := tt.prior
			if prior == nil {
				prior = ociPrior()
			}
			out, err := c.Collect(ctx, prior)

			tt.validateFunc(out, httpCalled, gotAuth, err)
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
