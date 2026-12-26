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
	"encoding/json"
	"maps"
	"regexp"
	"slices"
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

// mappingTable is the data rows of the tables of md, each as its cells:
// each row that is not a header or the separator under it.
func mappingTable(
	md string,
) [][]string {
	lines := strings.Split(md, "\n")
	var rows [][]string
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") || separatorRE.MatchString(l) {
			continue
		}
		if i+1 < len(lines) && separatorRE.MatchString(strings.TrimSpace(lines[i+1])) {
			continue
		}
		cells := strings.Split(strings.Trim(l, "|"), "|")
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		rows = append(rows, cells)
	}

	return rows
}

// statedCount is a count that a page states about field-mapping.md: the
// page, the pattern of the statement, and the tier that it counts, or ""
// for each row.
type statedCount struct {
	page    string
	pattern string
	tier    string
}

// statedCounts are the counts of field-mapping.md that the pages state.
var statedCounts = []statedCount{
	{"schemas/README.md", `\((\d+) rows\)`, ""},
	{"schemas/README.md", `\*\*OCSF\*\* \((\d+) fields\)`, "T1"},
	{"schemas/README.md", `Conventions\*\* \((\d+) fields\)`, "T2"},
	{"schemas/README.md", `\*\*gohai convention\*\* \((\d+) fields\)`, "T3"},
	{"CONTRIBUTING.md", `It has (\d+) rows\.`, ""},
	{"docs/collectors/README.md", `gives\s+the\s+names\s+of\s+(\d+)\s+fields`, "T1"},
	{"docs/collectors/README.md", `This\s+applies\s+to\s+(\d+)\s+fields`, "T2"},
	{"docs/collectors/README.md", `names\s+of\s+the\s+other\s+(\d+)\s+fields`, "T3"},
}

// schemaNode is a property of a $defs entry of the JSON schema: a reference
// to an entry, an array of its items, or a map of its values.
type schemaNode struct {
	Ref                  string          `json:"$ref"`
	Items                *schemaNode     `json:"items"`
	AdditionalProperties json.RawMessage `json:"additionalProperties"`
}

// defPaths are the paths of each $defs entry that a collector's fact
// reaches, by walking $ref from each property of Facts whose entry ends in
// Info, the fact of a collector. A property joins its parent with ".", and
// an item of an array or a value of a map adds "[]", as the Collector
// column of field-mapping.md names a struct, such as openstack.devices[].
func defPaths(
	defs map[string]map[string]schemaNode,
) map[string][]string {
	paths := map[string][]string{}
	var walk func(def string, path string, seen []string)
	var follow func(n schemaNode, path string, seen []string)
	follow = func(n schemaNode, path string, seen []string) {
		if def, ok := strings.CutPrefix(n.Ref, "#/$defs/"); ok && !slices.Contains(seen, def) {
			walk(def, path, seen)
		}
		if n.Items != nil {
			follow(*n.Items, path+"[]", seen)
		}
		var value schemaNode
		if json.Unmarshal(n.AdditionalProperties, &value) == nil {
			follow(value, path+"[]", seen)
		}
	}
	walk = func(def string, path string, seen []string) {
		paths[def] = append(paths[def], path)
		for _, p := range slices.Sorted(maps.Keys(defs[def])) {
			follow(defs[def][p], path+"."+p, append(slices.Clone(seen), def))
		}
	}
	for _, c := range slices.Sorted(maps.Keys(defs["Facts"])) {
		if strings.HasSuffix(defs["Facts"][c].Ref, "Info") {
			follow(defs["Facts"][c], c, nil)
		}
	}

	return paths
}

// mappingProblems are the problems of field-mapping.md, md, against the
// JSON schema of the facts and the pages that state its counts, by path:
//   - a property of a $defs entry with no row of the entry's own struct, a
//     row whose Collector column is a path of the entry (defPaths) and
//     whose current or chosen JSON name is the property, that gaps does
//     not list;
//   - a listed gap that is not such a property, because it has its row now;
//   - a row with no Tier or no Citation;
//   - a count that a page states and that the rows do not give.
func mappingProblems(
	schema []byte,
	md string,
	pages map[string]string,
	gaps []string,
) []string {
	var problems []string
	var doc struct {
		Defs map[string]struct {
			Properties map[string]schemaNode `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(schema, &doc); err != nil {
		return []string{"the schema does not decode: " + err.Error()}
	}
	rows := mappingTable(md)
	names := map[string]map[string]bool{}
	tiers := map[string]int{}
	for _, r := range rows {
		if len(r) < 8 || r[3] == "" || r[7] == "" {
			problems = append(problems, "the row "+strings.Join(r[:min(2, len(r))], " ")+
				" has no Tier or no Citation")
		}
		if len(r) < 5 {
			continue
		}
		if names[r[0]] == nil {
			names[r[0]] = map[string]bool{}
		}
		names[r[0]][strings.Trim(r[2], "`")] = true
		names[r[0]][strings.Trim(r[4], "`")] = true
		tiers[r[3]]++
	}
	defs := map[string]map[string]schemaNode{}
	for name, d := range doc.Defs {
		defs[name] = d.Properties
	}
	missing := map[string]bool{}
	for def, paths := range defPaths(defs) {
		for p := range defs[def] {
			if !slices.ContainsFunc(paths, func(path string) bool { return names[path][p] }) {
				missing[def+"."+p] = true
			}
		}
	}
	for _, g := range gaps {
		if !missing[g] {
			problems = append(
				problems,
				"the gap "+g+" is not a property with no row: remove it from the list",
			)
		}
		delete(missing, g)
	}
	for _, m := range slices.Sorted(maps.Keys(missing)) {
		problems = append(problems, "the property "+m+" has no row")
	}
	for _, sc := range statedCounts {
		want := len(rows)
		if sc.tier != "" {
			want = tiers[sc.tier]
		}
		m := regexp.MustCompile(sc.pattern).FindStringSubmatch(pages[sc.page])
		if m == nil || m[1] != strconv.Itoa(want) {
			problems = append(
				problems,
				sc.page+" does not state "+strconv.Itoa(want)+" for "+sc.pattern,
			)
		}
	}
	slices.Sort(problems)

	return problems
}

// mappingGaps are the properties of the schema that had no row of
// field-mapping.md before the check of each property. The list only
// shrinks: a property that gets its row leaves it, and a new property has
// its row.
var mappingGaps = []string{
	"ApparmorInfo.profiles",
	"ApparmorInfo.status",
	"ApparmorProfile.mode",
	"ApparmorProfile.name",
	"AzureDisk.managed_disk",
	"AzureInfo.additional_capabilities",
	"AzureInfo.extended_location",
	"AzureInfo.host",
	"AzureInfo.host_group",
	"AzureInfo.os_profile",
	"AzureInfo.plan",
	"AzureInfo.public_keys",
	"AzureInfo.security_profile",
	"AzureInfo.storage_profile",
	"AzureInterface.ipv4",
	"AzureInterface.ipv6",
	"CacertificatesCertificate.enabled",
	"CacertificatesCertificate.fingerprint",
	"CacertificatesCertificate.name",
	"CacertificatesCertificate.not_after",
	"CacertificatesCertificate.path",
	"CacertificatesCertificate.source",
	"CacertificatesCertificate.subject",
	"CacertificatesInfo.certificates",
	"DnsInfo.global",
	"DockerContainer.created",
	"DockerContainer.env_names",
	"DockerContainer.health",
	"DockerContainer.mounts",
	"DockerContainer.networks",
	"DockerContainer.ports",
	"DockerMount.destination",
	"DockerMount.read_only",
	"DockerMount.source",
	"DockerMount.type",
	"DockerNetwork.gateway",
	"DockerNetwork.name",
	"DockerNetwork.ip_address",
	"DockerPort.container_port",
	"DockerPort.host_ip",
	"DockerPort.host_port",
	"HostnamectlInfo.transient_hostname",
	"MdadmArray.failed_disks",
	"MdadmArray.faulty",
	"MdadmArray.journal",
	"MdadmArray.working_disks",
	"NetworkAddress.peer",
	"NetworkRoute.type",
	"OciInfo.agent_config",
	"OciInfo.availability_config",
	"OciInfo.launch_options",
	"OciInfo.region_info",
	"OciInfo.shape_config",
	"OciInfo.source_details",
	"PackagesPackage.versions",
	"PciDevice.svendor_id",
	"ScsiDevice.vendor",
	"SelinuxInfo.modules",
	"ServicesService.description",
	"ServicesService.kind",
	"ServicesService.loaded",
	"ServicesService.unit_file_state",
	"ShardInfo.inputs",
	"TcQDisc.stats",
	"TcStats.backlog_bytes",
	"TcStats.backlog_packets",
	"TcStats.dropped",
	"TcStats.overlimits",
	"TcStats.requeues",
	"TcStats.sent_bytes",
	"TcStats.sent_packets",
}

func (s *ConvertPublicTestSuite) TestFieldMappingRows() {
	repo := osfs.New()
	// root is the root of the repository, from this package.
	root := repo.Join("..", "..", "..")
	read := func(path string) string {
		b, err := repo.ReadFile(repo.Join(root, path))
		s.Require().NoError(err)

		return string(b)
	}
	pages := map[string]string{}
	for _, sc := range statedCounts {
		pages[sc.page] = read(sc.page)
	}
	// A schema of one collector, foo, with two fields, and the pages that
	// state the counts of a file of one row, for the rows of each problem.
	schema := []byte(`{"$defs": {"Facts": {"properties": {` +
		`"foo": {"$ref": "#/$defs/FooInfo"}, "_timings": {"$ref": "#/$defs/Timings"}}},` +
		`"FooInfo": {"properties": {"a": {}, "b": {}}}, "Timings": {"properties": {"c": {}}}}}`)
	// nested is a schema whose fact has a struct, FooItem, in an array and in
	// a map, and nestedRows has a row of FooItem for b only.
	nested := []byte(`{"$defs": {"Facts": {"properties": {"foo": {"$ref": "#/$defs/FooInfo"}}},` +
		`"FooInfo": {"properties": {"a": {},` +
		`"items": {"type": "array", "items": {"$ref": "#/$defs/FooItem"}},` +
		`"by_name": {"type": "object", "additionalProperties": {"$ref": "#/$defs/FooItem"}}}},` +
		`"FooItem": {"properties": {"a": {}, "b": {}}}}}`)
	nestedRows := "| foo | A | `a` | T3 | `a` | no | src | cit |\n" +
		"| foo | Items | `items` | T3 | `items` | no | src | cit |\n" +
		"| foo | ByName | `by_name` | T3 | `by_name` | no | src | cit |\n"
	// noRow are the problems of a property with no row, of got.
	noRow := func(got []string) []string {
		return slices.DeleteFunc(slices.Clone(got), func(p string) bool {
			return !strings.HasSuffix(p, " has no row")
		})
	}
	row := "| foo | A | `a` | T3 | `a` | no | No OCSF/OTel equivalent | Convention, foo `a` |"
	table := "| Collector | Go Field | Current JSON | Tier | Chosen JSON | Changed? | Source | Citation |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- |\n"
	onePage := map[string]string{
		"schemas/README.md": "(1 rows) **OCSF** (0 fields) Conventions** (0 fields) " +
			"**gohai convention** (1 fields)",
		"CONTRIBUTING.md": "It has 1 rows.",
		"docs/collectors/README.md": "gives the names of 0 fields. This applies to 0 fields. " +
			"the names of the other 1 fields",
	}

	tests := []struct {
		name         string
		schema       []byte
		md           string
		pages        map[string]string
		gaps         []string
		validateFunc func([]string)
	}{
		{
			name:   "the schema, field-mapping.md and the pages of the repository have no problem",
			schema: []byte(read("pkg/gohai/validate/gohai.schema.json")),
			md:     read("schemas/field-mapping.md"),
			pages:  pages,
			gaps:   mappingGaps,
			validateFunc: func(got []string) {
				s.Empty(got)
			},
		},
		{
			name:   "a property of a collector with no row is a problem, and one of Timings is not",
			schema: schema,
			md:     table + row,
			pages:  onePage,
			validateFunc: func(got []string) {
				s.Equal([]string{"the property FooInfo.b has no row"}, got)
			},
		},
		{
			name:   "a property of a nested struct with only a row of the same name in another struct is a problem",
			schema: nested,
			md:     table + nestedRows + "| foo.items[] | B | `b` | T3 | `b` | no | src | cit |",
			validateFunc: func(got []string) {
				s.Equal([]string{"the property FooItem.a has no row"}, noRow(got))
			},
		},
		{
			name:   "a nested struct that a map reaches is matched by its path, and its removed rows are problems",
			schema: nested,
			md:     table + nestedRows,
			validateFunc: func(got []string) {
				s.Equal([]string{
					"the property FooItem.a has no row",
					"the property FooItem.b has no row",
				}, noRow(got))
			},
		},
		{
			name:   "a row of the struct by its map path matches its property",
			schema: nested,
			md:     table + nestedRows + "| foo.by_name[] | A | `a` | T3 | `a` | no | src | cit |\n" + "| foo.by_name[] | B | `b` | T3 | `b` | no | src | cit |",
			validateFunc: func(got []string) {
				s.Empty(noRow(got))
			},
		},
		{
			name:   "a listed gap that has its row is a problem",
			schema: schema,
			md:     table + row,
			pages:  onePage,
			gaps:   []string{"FooInfo.a", "FooInfo.b"},
			validateFunc: func(got []string) {
				s.Equal([]string{
					"the gap FooInfo.a is not a property with no row: remove it from the list",
				}, got)
			},
		},
		{
			name:   "a row with no Tier or no Citation is a problem",
			schema: schema,
			md: table + "| foo | A | `a` |  | `a` | no | src |  |\n| foo | B | `b` | T3 | `b` | no | src |  |\n" +
				"| foo | C |",
			pages: map[string]string{
				"schemas/README.md": "(3 rows) **OCSF** (0 fields) Conventions** (0 fields) " +
					"**gohai convention** (1 fields)",
				"CONTRIBUTING.md": "It has 3 rows.",
				"docs/collectors/README.md": "gives the names of 0 fields. This applies to 0 fields. " +
					"the names of the other 1 fields",
			},
			validateFunc: func(got []string) {
				s.Equal([]string{
					"the row foo A has no Tier or no Citation",
					"the row foo B has no Tier or no Citation",
					"the row foo C has no Tier or no Citation",
				}, got)
			},
		},
		{
			name:   "a count that a page states and the rows do not give is a problem",
			schema: schema,
			md:     table + row + "\n| foo | B | `b` | T3 | `b` | no | src | Convention, foo `b` |",
			pages:  onePage,
			validateFunc: func(got []string) {
				s.Len(got, 4)
				s.Contains(got, "CONTRIBUTING.md does not state 2 for It has (\\d+) rows\\.")
			},
		},
		{
			name:   "a schema that does not decode is a problem",
			schema: []byte("{"),
			validateFunc: func(got []string) {
				s.Len(got, 1)
				s.Contains(got[0], "the schema does not decode")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(mappingProblems(tt.schema, tt.md, tt.pages, tt.gaps))
		})
	}
}
