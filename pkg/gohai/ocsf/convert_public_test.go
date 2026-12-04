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

package ocsf_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/avfs/avfs/vfs/osfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/alibaba"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/azure"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cpu"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/digitalocean"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ec2"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/gce"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostname"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostnamectl"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/initd"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/kernel"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/linode"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/machineid"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/memory"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/network"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/oci"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/openstack"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/osrelease"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/platform"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/scaleway"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/timezone"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/uptime"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/virtualization"
	"github.com/osapi-io/gohai/pkg/gohai/ocsf"
)

type ConvertPublicTestSuite struct {
	suite.Suite
}

func TestConvertPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ConvertPublicTestSuite))
}

func (s *ConvertPublicTestSuite) TestFromFacts() {
	// collected is the CollectTime of each row: a fixed time, so a row that
	// checks the event time compares with a value that does not move.
	collected := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		facts        *gohai.Facts
		validateFunc func(*ocsf.InventoryInfo)
	}{
		{
			name: "nil facts give a nil event",
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Nil(event)
			},
		},
		{
			name: "empty facts produces valid event envelope",
			facts: &gohai.Facts{
				CollectTime: collected,
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal(ocsf.ClassUIDInventoryInfo, event.ClassUID)
				s.Equal(ocsf.CategoryUIDDiscovery, event.CategoryUID)
				s.Equal(ocsf.TypeUIDCollect, event.TypeUID)
				s.Equal(ocsf.ActivityIDCollect, event.ActivityID)
				s.Equal(ocsf.SeverityIDInfo, event.SeverityID)
				s.Equal("Device Inventory Info", event.ClassName)
				s.Equal(collected.UnixMilli(), event.Time)
				s.NotNil(event.Metadata)
				s.Equal("1.8.0", event.Metadata.Version)
				s.Equal("gohai", event.Metadata.Product.Name)
				s.Equal("osapi-io", event.Metadata.Product.VendorName)
				s.NotNil(event.Device)
				s.Nil(event.Cloud)
			},
		},
		{
			name: "hostname maps to device",
			facts: &gohai.Facts{
				CollectTime: collected,
				Hostname: &hostname.Info{
					Name:   "web-01",
					Domain: "example.com",
					FQDN:   "web-01.example.com",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("web-01", event.Device.Hostname)
				s.Equal("example.com", event.Device.Domain)
				s.Equal("web-01.example.com", event.Device.FQDN)
			},
		},
		{
			name: "platform maps to device.os",
			facts: &gohai.Facts{
				CollectTime: collected,
				Platform: &platform.Info{
					OS:              "linux",
					Name:            "Ubuntu",
					Version:         "22.04",
					Family:          "debian",
					CPUArchitecture: "amd64",
					Build:           "SMP",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.NotNil(event.Device.OS)
				s.Equal("Ubuntu", event.Device.OS.Name)
				s.Equal("22.04", event.Device.OS.Version)
				s.Equal("linux", event.Device.OS.Type)
				s.Equal(200, event.Device.OS.TypeID)
				s.Equal("debian", event.Device.OS.Family)
				s.Equal("amd64", event.Device.OS.CPUArchitecture)
				s.Equal("SMP", event.Device.OS.Build)
			},
		},
		{
			name: "darwin os type_id",
			facts: &gohai.Facts{
				CollectTime: collected,
				Platform:    &platform.Info{OS: "darwin"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal(300, event.Device.OS.TypeID)
			},
		},
		{
			name: "cpu and memory map to device.hw_info",
			facts: &gohai.Facts{
				CollectTime: collected,
				CPU: &cpu.Info{
					Count:     8,
					Cores:     4,
					ModelName: "Intel Xeon",
					Speed:     3200,
					Sockets:   1,
					VendorID:  "GenuineIntel",
					Family:    "6",
					ModelID:   "85",
					Stepping:  7,
					Flags:     []string{"aes", "avx2"},
					Vulnerabilities: map[string]string{
						"spectre_v2": "Mitigation: Retpolines",
					},
				},
				Memory: &memory.Info{
					Total: 16384000000,
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				hw := event.Device.HWInfo
				s.NotNil(hw)
				s.Equal(8, hw.CPUCount)
				s.Equal(4, hw.CPUCores)
				s.Equal("Intel Xeon", hw.CPUType)
				s.InDelta(3200, hw.CPUSpeed, 0.01)
				s.Equal(1, hw.CPUSockets)
				s.Equal("GenuineIntel", hw.CPUVendorID)
				s.Equal("6", hw.CPUFamily)
				s.Equal("85", hw.CPUModelID)
				s.Equal(int32(7), hw.CPUStepping)
				s.Equal([]string{"aes", "avx2"}, hw.CPUFlags)
				s.Equal(
					map[string]string{"spectre_v2": "Mitigation: Retpolines"},
					hw.CPUVulnerabilities,
				)
				s.Equal(uint64(15625), hw.RAMSize) // 16384000000 bytes in MB
			},
		},
		{
			name: "kernel maps to device.os kernel fields",
			facts: &gohai.Facts{
				CollectTime: collected,
				Platform:    &platform.Info{OS: "linux"},
				Kernel: &kernel.Info{
					Name:    "Linux",
					Release: "5.15.0-76-generic",
					Version: "SMP PREEMPT_DYNAMIC",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("5.15.0-76-generic", event.Device.OS.KernelRelease)
				s.Equal("Linux", event.Device.OS.KernelName)
				s.Equal("SMP PREEMPT_DYNAMIC", event.Device.OS.KernelVersion)
			},
		},
		{
			name: "network interfaces map to device.network_interfaces",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network: &network.Info{
					DefaultInterface: "eth0",
					Interfaces: []network.Interface{
						{
							Name:   "eth0",
							MAC:    "00:11:22:33:44:55",
							MTU:    1500,
							Speed:  "1000Mb/s",
							Driver: "virtio_net",
							Flags:  []string{"up", "broadcast"},
							Addresses: []network.Address{
								{Addr: "10.0.0.5", Family: "inet"},
							},
						},
					},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Len(event.Device.NetworkInterfaces, 1)
				ni := event.Device.NetworkInterfaces[0]
				s.Equal("eth0", ni.Name)
				s.Equal("00:11:22:33:44:55", ni.MAC)
				s.Equal(1500, ni.MTU)
				s.Equal("1000Mb/s", ni.Speed)
				s.Equal("virtio_net", ni.Driver)
				s.Equal([]string{"up", "broadcast"}, ni.Flags)
				s.Equal("10.0.0.5", ni.IP)
				s.Equal("10.0.0.5", event.Device.IP)
			},
		},
		{
			name: "extension fields populated",
			facts: &gohai.Facts{
				CollectTime: collected,
				MachineID:   &machineid.Info{ID: "abc-123"},
				Uptime:      &uptime.Info{BootTime: 1700000000, Seconds: 86400},
				Timezone:    &timezone.Info{Name: "America/New_York", Offset: -18000},
				Virtualization: &virtualization.Info{
					System:  "docker",
					Role:    "host",
					Systems: map[string]string{"docker": "host"},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				d := event.Device
				s.Equal("abc-123", d.MachineID)
				s.Equal(int64(1700000000000), d.BootTime) // ms
				s.Equal(uint64(86400), d.UptimeSeconds)
				s.Equal("America/New_York", d.TimezoneName)
				s.Equal(-18000, d.TimezoneOffset)
				s.Equal("docker", d.Hypervisor)
				s.Equal("host", d.VirtRole)
				s.Equal(map[string]string{"docker": "host"}, d.VirtSystems)
			},
		},
		{
			name: "when two clouds are set, ec2 wins, in the order of buildCloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				EC2:         &ec2.Info{Region: "us-east-1"},
				GCE:         &gce.Info{Region: "us-central1"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Require().NotNil(event.Cloud)
				s.Equal("AWS", event.Cloud.Provider)
				s.Equal("us-east-1", event.Cloud.Region)
			},
		},
		{
			name: "ec2 maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				EC2: &ec2.Info{
					Region:         "us-east-1",
					Zone:           "us-east-1a",
					AccountUID:     "123456789012",
					CloudPartition: "aws",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.NotNil(event.Cloud)
				s.Equal("AWS", event.Cloud.Provider)
				s.Equal("us-east-1", event.Cloud.Region)
				s.Equal("us-east-1a", event.Cloud.Zone)
				s.Equal("123456789012", event.Cloud.Account.UID)
				s.Equal("aws", event.Cloud.CloudPartition)
			},
		},
		{
			name: "gce maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				GCE: &gce.Info{
					Region:     "us-central1",
					Zone:       "us-central1-a",
					ProjectUID: "my-project",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("GCP", event.Cloud.Provider)
				s.Equal("my-project", event.Cloud.ProjectUID)
			},
		},
		{
			name: "azure maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				Azure: &azure.Info{
					Region:         "eastus",
					Zone:           "1",
					AccountUID:     "sub-123",
					CloudPartition: "AzureCloud",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("Azure", event.Cloud.Provider)
				s.Equal("eastus", event.Cloud.Region)
				s.Equal("sub-123", event.Cloud.Account.UID)
				s.Equal("AzureCloud", event.Cloud.CloudPartition)
			},
		},
		{
			name: "oci maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				OCI: &oci.Info{
					Region:     "us-ashburn-1",
					Zone:       "AD-1",
					AccountUID: "ocid1.tenancy",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("OCI", event.Cloud.Provider)
				s.Equal("ocid1.tenancy", event.Cloud.Account.UID)
			},
		},
		{
			name: "alibaba maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				Alibaba: &alibaba.Info{
					Region:     "cn-hangzhou",
					Zone:       "cn-hangzhou-a",
					AccountUID: "ali-123",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("Alibaba Cloud", event.Cloud.Provider)
				s.Equal("ali-123", event.Cloud.Account.UID)
			},
		},
		{
			name: "digital_ocean maps to cloud",
			facts: &gohai.Facts{
				CollectTime:  collected,
				DigitalOcean: &digitalocean.Info{Region: "nyc3"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("DigitalOcean", event.Cloud.Provider)
				s.Equal("nyc3", event.Cloud.Region)
			},
		},
		{
			name: "openstack maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				OpenStack:   &openstack.Info{Zone: "nova", ProjectUID: "proj-123"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("OpenStack", event.Cloud.Provider)
				s.Equal("proj-123", event.Cloud.ProjectUID)
			},
		},
		{
			name: "scaleway maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				Scaleway: &scaleway.Info{
					Zone:       "fr-par-1",
					AccountUID: "org-123",
					ProjectUID: "proj-456",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("Scaleway", event.Cloud.Provider)
				s.Equal("org-123", event.Cloud.Account.UID)
				s.Equal("proj-456", event.Cloud.ProjectUID)
			},
		},
		{
			name: "linode maps to cloud",
			facts: &gohai.Facts{
				CollectTime: collected,
				Linode:      &linode.Info{PublicIP: "203.0.113.5"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Require().NotNil(event.Cloud)
				s.Equal("Linode", event.Cloud.Provider)
			},
		},
		{
			name: "an interface reports its global address, not a link-local one before it",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network: &network.Info{
					Interfaces: []network.Interface{
						{
							Name: "eth0",
							Addresses: []network.Address{
								{Addr: "fe80::1", Family: "inet6"},
								{Addr: "10.0.0.7", Family: "inet"},
							},
						},
					},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("10.0.0.7", event.Device.NetworkInterfaces[0].IP)
			},
		},
		{
			name: "dmi maps to hw_info",
			facts: &gohai.Facts{
				CollectTime: collected,
				DMI: &dmi.Info{
					BIOS: &dmi.BIOS{Manufacturer: "Dell", Ver: "2.18", Date: "2023-01-15"},
					Product: &dmi.Product{
						SerialNumber: "SN123",
						UUID:         "uuid-456",
						VendorName:   "Dell Inc.",
					},
					Chassis: &dmi.Chassis{Type: "Rack Mount"},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				hw := event.Device.HWInfo
				s.Equal("Dell", hw.BIOSManufacturer)
				s.Equal("2.18", hw.BIOSVer)
				s.Equal("2023-01-15", hw.BIOSDate)
				s.Equal("SN123", hw.SerialNumber)
				s.Equal("uuid-456", hw.UUID)
				s.Equal("Dell Inc.", hw.VendorName)
				s.Equal("Rack Mount", hw.Chassis)
			},
		},
		{
			name: "os_release maps to device.os extension fields",
			facts: &gohai.Facts{
				CollectTime: collected,
				Platform:    &platform.Info{OS: "linux"},
				OSRelease: &osrelease.Info{
					ID:              "ubuntu",
					VersionID:       "22.04",
					VersionCodename: "jammy",
					VariantID:       "server",
					Name:            "Ubuntu",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("ubuntu", event.Device.OS.DistributionID)
				s.Equal("22.04", event.Device.OS.VersionID)
				s.Equal("jammy", event.Device.OS.VersionCodename)
				s.Equal("server", event.Device.OS.VariantID)
			},
		},
		{
			name: "hostnamectl cpe_name maps to device.os",
			facts: &gohai.Facts{
				CollectTime: collected,
				Platform:    &platform.Info{OS: "linux"},
				Hostnamectl: &hostnamectl.Info{
					OperatingSystemCPEName: "cpe:/o:canonical:ubuntu:22.04",
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("cpe:/o:canonical:ubuntu:22.04", event.Device.OS.CPEName)
			},
		},
		{
			name: "init maps to device extension field",
			facts: &gohai.Facts{
				CollectTime: collected,
				Init:        &initd.Info{Name: "systemd"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("systemd", event.Device.InitSystem)
			},
		},
		{
			name:  "windows os type_id",
			facts: &gohai.Facts{CollectTime: collected, Platform: &platform.Info{OS: "windows"}},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal(100, event.Device.OS.TypeID)
			},
		},
		{
			name:  "unknown os type_id",
			facts: &gohai.Facts{CollectTime: collected, Platform: &platform.Info{OS: "freebsd"}},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal(0, event.Device.OS.TypeID)
			},
		},
		{
			name: "network without default interface returns empty primary IP",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network: &network.Info{
					Interfaces: []network.Interface{
						{
							Name:      "lo",
							Addresses: []network.Address{{Addr: "127.0.0.1", Family: "inet"}},
						},
					},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Empty(event.Device.IP)
			},
		},
		{
			name: "os_release fills name when platform name is empty",
			facts: &gohai.Facts{
				CollectTime: collected,
				Platform:    &platform.Info{OS: "linux"},
				OSRelease:   &osrelease.Info{Name: "Alpine Linux"},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("Alpine Linux", event.Device.OS.Name)
			},
		},
		{
			name: "nil network returns nil interfaces",
			facts: &gohai.Facts{
				CollectTime: collected,
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Nil(event.Device.NetworkInterfaces)
			},
		},
		{
			name: "empty network interfaces returns nil",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network:     &network.Info{Interfaces: []network.Interface{}},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Nil(event.Device.NetworkInterfaces)
			},
		},
		{
			name: "findPrimaryIP with no inet match returns empty",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network: &network.Info{
					DefaultInterface: "eth0",
					Interfaces: []network.Interface{
						{
							Name:      "eth0",
							Addresses: []network.Address{{Addr: "fe80::1", Family: "inet6"}},
						},
					},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Empty(event.Device.IP)
			},
		},
		{
			name: "interface without addresses still maps",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network: &network.Info{
					Interfaces: []network.Interface{
						{Name: "eth0", MAC: "aa:bb:cc:dd:ee:ff"},
					},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Len(event.Device.NetworkInterfaces, 1)
				s.Empty(event.Device.NetworkInterfaces[0].IP)
			},
		},
		{
			name: "encapsulation maps to network interface type",
			facts: &gohai.Facts{
				CollectTime: collected,
				Network: &network.Info{
					Interfaces: []network.Interface{
						{Name: "eth0", Encapsulation: "Ethernet"},
					},
				},
			},
			validateFunc: func(event *ocsf.InventoryInfo) {
				s.Equal("Ethernet", event.Device.NetworkInterfaces[0].Type)
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(ocsf.FromFacts(tc.facts))
		})
	}
}

var separatorRE = regexp.MustCompile(`^\|[\s:|-]+\|$`)

// mappingRows is the number of data rows in the tables of md: each row that
// is not a header or the separator under it.
func mappingRows(
	md string,
) int {
	lines := strings.Split(md, "\n")
	rows := 0
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") || separatorRE.MatchString(l) {
			continue
		}
		if i+1 < len(lines) && separatorRE.MatchString(strings.TrimSpace(lines[i+1])) {
			continue
		}
		rows++
	}

	return rows
}

func (s *ConvertPublicTestSuite) TestFieldMappingRows() {
	repo := osfs.New()
	// schemas is the directory of field-mapping.md, from this package.
	schemas := repo.Join("..", "..", "..", "schemas")
	mapping, err := repo.ReadFile(repo.Join(schemas, "field-mapping.md"))
	s.Require().NoError(err)
	rows := strconv.Itoa(mappingRows(string(mapping)))

	tests := []struct {
		name string
		page string
		// stated finds the row count that page states.
		stated       string
		validateFunc func(m [][]byte)
	}{
		{
			name:   "schemas/README.md states the row count of field-mapping.md",
			page:   repo.Join(schemas, "README.md"),
			stated: `\((\d+) rows\)`,
			validateFunc: func(m [][]byte) {
				s.Require().NotNil(m)
				s.Equal(rows, string(m[1]))
			},
		},
		{
			name:   "CONTRIBUTING.md states the row count of field-mapping.md",
			page:   repo.Join(schemas, "..", "CONTRIBUTING.md"),
			stated: `It has (\d+) rows\.`,
			validateFunc: func(m [][]byte) {
				s.Require().NotNil(m)
				s.Equal(rows, string(m[1]))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			page, err := repo.ReadFile(tt.page)
			s.Require().NoError(err)
			re, err := regexp.Compile(tt.stated)
			s.Require().NoError(err)
			tt.validateFunc(re.FindSubmatch(page))
		})
	}
}
