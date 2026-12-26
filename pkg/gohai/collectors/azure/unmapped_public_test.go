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
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/azure"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of azure is the JSON document of /metadata/instance, at the
// api-version that the collector negotiates. The fixture does not answer
// the negotiation, so the collector reads the last version that it knows,
// 2023-11-15, the first that gives physicalZone. The keys of the fixture
// come from the documentation of the Instance Metadata Service:
// https://learn.microsoft.com/en-us/azure/virtual-machines/instance-metadata-service.
// The page says that each primitive of the document is a string, as
// isHostCompatibilityLayerVm and lun are in its sample. The page documents
// tagsList, the tags as a list, with tags. The values are examples.
const (
	baseURL   = "http://169.254.169.254"
	compute   = "/metadata/instance?api-version=2023-11-15.compute."
	storage   = compute + "storageProfile."
	osDisk    = storage + "osDisk."
	dataDisk  = storage + "dataDisks[]."
	image     = storage + "imageReference."
	nic       = "/metadata/instance?api-version=2023-11-15.network.interface[]."
	iface     = "interfaces.00005E005301."
	keyVault  = "the location of a key of the disk's encryption in Key Vault, not a fact of the host"
	sameImage = "the same image as offer, publisher, sku and version of compute"
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		compute + "additionalCapabilities.hibernationEnabled": "additional_capabilities.hibernation_enabled",
		compute + "azEnvironment":                             "cloud_partition",
		compute + "evictionPolicy":                            "eviction_policy",
		compute + "extendedLocation.name":                     "extended_location.name",
		compute + "extendedLocation.type":                     "extended_location.type",
		compute + "host.id":                                   "host.id",
		compute + "hostGroup.id":                              "host_group.id",
		compute + "isHostCompatibilityLayerVm":                "is_host_compatibility_layer_vm",
		compute + "licenseType":                               "license_type",
		compute + "location":                                  "region",
		compute + "name":                                      "name",
		compute + "offer":                                     "offer",
		compute + "osProfile.adminUsername":                   "os_profile.admin_username",
		compute + "osProfile.computerName":                    "os_profile.computer_name",
		compute + "osProfile.disablePasswordAuthentication":   "os_profile.disable_password_authentication",
		compute + "osType":                                    "os_type",
		compute + "physicalZone":                              "physical_zone",
		compute + "placementGroupId":                          "placement_group_id",
		compute + "plan.name":                                 "plan.name",
		compute + "plan.product":                              "plan.product",
		compute + "plan.publisher":                            "plan.publisher",
		compute + "platformFaultDomain":                       "platform_fault_domain",
		compute + "platformSubFaultDomain":                    "platform_sub_fault_domain",
		compute + "platformUpdateDomain":                      "platform_update_domain",
		compute + "priority":                                  "priority",
		compute + "publicKeys[].keyData":                      "public_keys[].key_data",
		compute + "publicKeys[].path":                         "public_keys[].path",
		compute + "publisher":                                 "publisher",
		compute + "resourceGroupName":                         "resource_group_name",
		compute + "resourceId":                                "resource_id",
		compute + "securityProfile.encryptionAtHost":          "security_profile.encryption_at_host",
		compute + "securityProfile.secureBootEnabled":         "security_profile.secure_boot_enabled",
		compute + "securityProfile.securityType":              "security_profile.security_type",
		compute + "securityProfile.virtualTpmEnabled":         "security_profile.virtual_tpm_enabled",
		compute + "sku":                                       "sku",
		compute + "subscriptionId":                            "account_uid",
		compute + "tags":                                      "tags",
		compute + "tagsList[].name":                           "tags_list[].name",
		compute + "tagsList[].value":                          "tags_list[].value",
		compute + "version":                                   "version",
		compute + "virtualMachineScaleSet.id":                 "vm_scale_set_id",
		compute + "vmId":                                      "id",
		compute + "vmScaleSetName":                            "vm_scale_set_name",
		compute + "vmSize":                                    "type",
		compute + "zone":                                      "zone",
		storage + "resourceDisk.size":                         "storage_profile.resource_disk_size_kb",
		image + "communityGalleryImageId":                     "storage_profile.image_reference.community_gallery_image_id",
		image + "exactVersion":                                "storage_profile.image_reference.exact_version",
		image + "id":                                          "storage_profile.image_reference.id",
		image + "sharedGalleryImageId":                        "storage_profile.image_reference.shared_gallery_image_id",
		osDisk + "caching":                                    "storage_profile.os_disk.caching",
		osDisk + "createOption":                               "storage_profile.os_disk.create_option",
		osDisk + "diffDiskSettings.option":                    "storage_profile.os_disk.diff_disk_option",
		osDisk + "diskSizeGB":                                 "storage_profile.os_disk.disk_size_gb",
		osDisk + "encryptionSettings.enabled":                 "storage_profile.os_disk.encryption_enabled",
		osDisk + "image.uri":                                  "storage_profile.os_disk.image_uri",
		osDisk + "managedDisk.id":                             "storage_profile.os_disk.managed_disk.id",
		osDisk + "managedDisk.storageAccountType":             "storage_profile.os_disk.managed_disk.storage_account_type",
		osDisk + "name":                                       "storage_profile.os_disk.name",
		osDisk + "vhd.uri":                                    "storage_profile.os_disk.vhd_uri",
		osDisk + "writeAcceleratorEnabled":                    "storage_profile.os_disk.write_accelerator_enabled",
		dataDisk + "bytesPerSecondThrottle":                   "storage_profile.data_disks[].bytes_per_second_throttle",
		dataDisk + "caching":                                  "storage_profile.data_disks[].caching",
		dataDisk + "createOption":                             "storage_profile.data_disks[].create_option",
		dataDisk + "diskCapacityBytes":                        "storage_profile.data_disks[].disk_capacity_bytes",
		dataDisk + "diskSizeGB":                               "storage_profile.data_disks[].disk_size_gb",
		dataDisk + "image.uri":                                "storage_profile.data_disks[].image_uri",
		dataDisk + "isSharedDisk":                             "storage_profile.data_disks[].is_shared_disk",
		dataDisk + "isUltraDisk":                              "storage_profile.data_disks[].is_ultra_disk",
		dataDisk + "lun":                                      "storage_profile.data_disks[].lun",
		dataDisk + "managedDisk.id":                           "storage_profile.data_disks[].managed_disk.id",
		dataDisk + "managedDisk.storageAccountType":           "storage_profile.data_disks[].managed_disk.storage_account_type",
		dataDisk + "name":                                     "storage_profile.data_disks[].name",
		dataDisk + "opsPerSecondThrottle":                     "storage_profile.data_disks[].ops_per_second_throttle",
		dataDisk + "vhd.uri":                                  "storage_profile.data_disks[].vhd_uri",
		dataDisk + "writeAcceleratorEnabled":                  "storage_profile.data_disks[].write_accelerator_enabled",
		nic + "ipv4.ipAddress[].privateIpAddress":             iface + "ipv4.ip_addresses[].private_ip",
		nic + "ipv4.ipAddress[].publicIpAddress":              iface + "ipv4.ip_addresses[].public_ip",
		nic + "ipv4.subnet[].address":                         iface + "ipv4.subnets[].address",
		nic + "ipv4.subnet[].prefix":                          iface + "ipv4.subnets[].prefix",
		nic + "ipv6.ipAddress[].privateIpAddress":             iface + "ipv6.ip_addresses[].private_ip",
		nic + "macAddress":                                    iface + "mac_address",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		compute + "userData": "data that the provider passes to software in the guest, not a label of the resource",
		image + "offer":      sameImage,
		image + "publisher":  sameImage,
		image + "sku":        sameImage,
		image + "version":    sameImage,
		osDisk + "encryptionSettings.diskEncryptionKey.secretUrl":      keyVault,
		osDisk + "encryptionSettings.diskEncryptionKey.sourceVault.id": keyVault,
		osDisk + "encryptionSettings.keyEncryptionKey.keyUrl":          keyVault,
		osDisk + "encryptionSettings.keyEncryptionKey.sourceVault.id":  keyVault,
		osDisk + "osType": "the same value as osType of compute",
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
			name:    "the documented instance document decides each key",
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
			c := azure.Key.NewWith(source.Sources{
				FS:     sourcetest.FS(s.T(), nil),
				HTTP:   sourcetest.HTTP(bodies),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), &gohai.Facts{
				DMI: &dmi.Info{
					Chassis: &dmi.Chassis{AssetTag: "7783-7084-3265-9085-8269-3286-77"},
				},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
