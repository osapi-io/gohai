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

// Package azure collects Azure instance metadata from the link-local
// metadata server at http://169.254.169.254/metadata/instance. The
// collector returns nil with no error when the endpoint is not
// reachable. That is the signal that the host isn't running on Azure.
package azure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// ProviderName is the canonical cloud identifier this collector
// populates. Consumers switching on Facts.Cloud().Name match against
// gohai.CloudAzure, which re-exports this constant.
const ProviderName = "azure"

// metadataBaseURL is Azure's link-local metadata endpoint.
const metadataBaseURL = "http://169.254.169.254"

// metadataPath is the Azure instance metadata path.
const metadataPath = "/metadata/instance"

// metadataTimeout matches Ohai's 6s read timeout in mixin/azure_metadata.rb.
const metadataTimeout = 6 * time.Second

// supportedAPIVersions mirrors Ohai's AZURE_SUPPORTED_VERSIONS
// array. When negotiating the best available version we intersect
// Azure's newest-versions response with this list and pick the
// latest. When negotiation fails, we fall back to the last entry.
var supportedAPIVersions = []string{
	"2018-10-01", "2019-02-01", "2019-03-11", "2019-04-30", "2019-06-01",
	"2019-06-04", "2019-08-01", "2019-08-15", "2019-11-01", "2020-06-01",
	"2020-07-15", "2020-09-01", "2020-10-01", "2020-12-01", "2021-01-01",
	"2021-02-01", "2021-03-01", "2021-05-01", "2021-10-01", "2021-11-01",
	"2021-11-15", "2021-12-13", "2023-07-01", "2023-11-15",
}

// metadataHeaderKey / metadataHeaderValue is Azure's required
// anti-SSRF header. Matches Ohai's Metadata: true behavior.
const (
	metadataHeaderKey   = "Metadata"
	metadataHeaderValue = "true"
)

// waagentPath is the canonical Azure Linux Agent binary path.
// Existence of this file is Ohai's has_waagent? signal on Linux.
const waagentPath = "/usr/sbin/waagent"

// waagentUsrBinPath is where some images install the Azure Linux Agent.
const waagentUsrBinPath = "/usr/bin/waagent"

// dhclientLeasesPath is the ISC dhclient leases file Ohai scans for
// Azure's DHCP option 245 (a private Azure signal). Matches Ohai's
// has_dhcp_option_245?.
const dhclientLeasesPath = "/var/lib/dhcp/dhclient.eth0.leases"

// dmiChassisAssetTag is the SMBIOS chassis asset tag of each Azure VM.
// cloud-init's DataSourceAzure detects Azure by it. It finds a VM with
// no Azure Linux Agent and no dhclient lease, such as a cloud-init or
// systemd-networkd image. A local Hyper-V VM has the same sys_vendor,
// "Microsoft Corporation", but not this tag, so the vendor alone is not
// a signal.
const dmiChassisAssetTag = "7783-7084-3265-9085-8269-3286-77"

// dhcpOption245Signature is the exact string Azure's DHCP lease
// contains when that option is set. Found in files written by ISC
// dhclient when the server returns DHCP option 245.
const dhcpOption245Signature = "unknown-245"

// Info is the Azure view: identity, placement, OS, and network,
// merged into the flat struct pattern.
type Info struct {
	// Identity.
	ID                string `json:"id"                            doc:"The VM UUID."`
	Name              string `json:"name,omitempty"                doc:"The VM name."`
	Type              string `json:"type,omitempty"                doc:"The VM SKU, for example Standard_D2s_v3."`
	ResourceID        string `json:"resource_id,omitempty"         doc:"The full ARM resource ID."`
	ResourceGroupName string `json:"resource_group_name,omitempty" doc:"The resource group name."`
	VMScaleSetName    string `json:"vm_scale_set_name,omitempty"   doc:"The VMSS name, if the VM is part of a VMSS."`
	VMScaleSetID      string `json:"vm_scale_set_id,omitempty"     doc:"The ARM resource ID of the VMSS, if the VM is part of a VMSS with flexible orchestration."`
	Priority          string `json:"priority,omitempty"            doc:"Regular, Low or Spot."`
	EvictionPolicy    string `json:"eviction_policy,omitempty"     doc:"The spot eviction policy."`

	// Placement.
	Region                 string `json:"region,omitempty"                    doc:"The Azure region, for example eastus."`
	Zone                   string `json:"zone,omitempty"                      doc:"The availability zone, for example 1."`
	PhysicalZone           string `json:"physical_zone,omitempty"             doc:"The physical zone of the VM, for example useast-AZ01."`
	PlacementGroupID       string `json:"placement_group_id,omitempty"        doc:"The placement group."`
	PlatformFaultDomain    string `json:"platform_fault_domain,omitempty"     doc:"The fault domain index."`
	PlatformSubFaultDomain *int   `json:"platform_sub_fault_domain,omitempty" doc:"The sub fault domain index, if the VM has one."`
	PlatformUpdateDomain   string `json:"platform_update_domain,omitempty"    doc:"The update domain index."`

	// Account.
	AccountUID     string `json:"account_uid,omitempty"     doc:"The Azure subscription UUID."`
	CloudPartition string `json:"cloud_partition,omitempty" doc:"For example AzurePublicCloud or AzureUSGovernment."`

	// Image.
	Offer          string          `json:"offer,omitempty"           doc:"The Marketplace offer."`
	Publisher      string          `json:"publisher,omitempty"       doc:"The Marketplace publisher."`
	SKU            string          `json:"sku,omitempty"             doc:"The Marketplace SKU."`
	Version        string          `json:"version,omitempty"         doc:"The Marketplace image version."`
	LicenseType    string          `json:"license_type,omitempty"    doc:"The BYO license type."`
	OSType         string          `json:"os_type,omitempty"         doc:"Linux or Windows."`
	Provider       string          `json:"provider,omitempty"        doc:"The Azure RP, usually Microsoft.Compute."`
	Plan           *Plan           `json:"plan,omitempty"            doc:"The Marketplace plan."`
	StorageProfile *StorageProfile `json:"storage_profile,omitempty" doc:"The OS disk, the data disks, the image reference and the resource disk of the VM."`

	// Free-form data.
	Tags                     string `json:"tags,omitempty"                           doc:"A list of key:value tags, with a semicolon between tags."`
	TagsList                 []Tag  `json:"tags_list,omitempty"                      doc:"The parsed tags."`
	IsHostCompatibilityLayer bool   `json:"is_host_compatibility_layer_vm,omitempty" doc:"Shows if the VM is a compatibility-layer VM."`

	// Security.
	SecurityProfile *SecurityProfile `json:"security_profile,omitempty" doc:"The security type, and the secure boot, vTPM and encryption flags."`
	PublicKeys      []PublicKey      `json:"public_keys,omitempty"      doc:"The SSH keys that the profile attaches."`

	// Dedicated host assignment (Azure Dedicated Hosts feature).
	Host      *Host      `json:"host,omitempty"       doc:"The Azure Dedicated Host that the VM is pinned to ({id}). Empty on VMs on pooled hosts."`
	HostGroup *HostGroup `json:"host_group,omitempty" doc:"The Azure Dedicated Host Group that contains the host."`

	// OS-level profile (computer name, admin user).
	OSProfile *OSProfile `json:"os_profile,omitempty" doc:"The OS provisioning settings (admin_username, computer_name, disable_password_authentication)."`

	// Feature toggles (e.g. hibernation).
	AdditionalCapabilities *AdditionalCapabilities `json:"additional_capabilities,omitempty" doc:"The feature switches (hibernation_enabled). The values are Azure string booleans ('true' or 'false')."`

	// Non-standard Azure region placement (Azure Arc, edge zones,
	// Azure Local). Empty on standard Azure VMs.
	ExtendedLocation *ExtendedLocation `json:"extended_location,omitempty" doc:"A special placement ({name, type}) for edge zones, Azure Arc or Azure Local."`

	// Network. Interfaces is keyed by MAC to match Ohai's
	// metadata.network.interfaces[<mac>] shape. The Public/Local
	// top-level lists are aggregated across all interfaces.
	Interfaces map[string]Interface `json:"interfaces,omitempty"  doc:"The VNICs, with the MAC address as the key. The shape is the same as Ohai's metadata.network.interfaces, by MAC address."`
	PublicIPv4 []string             `json:"public_ipv4,omitempty" doc:"The public IPv4 address of each network interface."`
	LocalIPv4  []string             `json:"local_ipv4,omitempty"  doc:"The private IPv4 address of each network interface."`
	PublicIPv6 []string             `json:"public_ipv6,omitempty" doc:"The public IPv6 address of each network interface."`
	LocalIPv6  []string             `json:"local_ipv6,omitempty"  doc:"The private IPv6 address of each network interface."`
}

// Plan is the marketplace plan associated with the VM image (if any).
type Plan struct {
	Name      string `json:"name,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Product   string `json:"product,omitempty"`
}

// StorageProfile is a condensed view of the VM's storage layout.
type StorageProfile struct {
	OSDisk    *Disk  `json:"os_disk,omitempty"`
	DataDisks []Disk `json:"data_disks,omitempty"`
	// ImageReference is the image of the VM that offer, publisher, sku
	// and version do not give: an image ID or a gallery image.
	ImageReference *ImageReference `json:"image_reference,omitempty"`
	// ResourceDiskSizeKB is the size of the local temp disk, in kB. It is
	// 0 when the VM has no temp disk.
	ResourceDiskSizeKB *int64 `json:"resource_disk_size_kb,omitempty"`
}

// ImageReference is the image of the VM. Azure gives one source: the
// platform, the marketplace, a community gallery or a direct shared
// gallery.
type ImageReference struct {
	// ID is the resource ID of the image.
	ID string `json:"id,omitempty"`
	// CommunityGalleryImageID is the resource ID of the community gallery
	// image.
	CommunityGalleryImageID string `json:"community_gallery_image_id,omitempty"`
	// SharedGalleryImageID is the resource ID of the direct shared gallery
	// image.
	SharedGalleryImageID string `json:"shared_gallery_image_id,omitempty"`
	// ExactVersion is the version of the community or direct shared
	// gallery image, for example 1.0.0.
	ExactVersion string `json:"exact_version,omitempty"`
}

// Disk is one OS or data disk.
type Disk struct {
	Name              string       `json:"name,omitempty"`
	DiskSizeGB        string       `json:"disk_size_gb,omitempty"`
	Caching           string       `json:"caching,omitempty"`
	CreateOption      string       `json:"create_option,omitempty"`
	WriteAccelEnabled string       `json:"write_accelerator_enabled,omitempty"`
	ManagedDisk       *ManagedDisk `json:"managed_disk,omitempty"`
	LUN               *int         `json:"lun,omitempty"` // data disks only
	// DiffDiskOption is the ephemeral disk option of the OS disk, for
	// example Local.
	DiffDiskOption string `json:"diff_disk_option,omitempty"`
	// EncryptionEnabled is true when the OS disk has Azure Disk
	// Encryption. It is nil when IMDS does not give it, because false is a
	// setting.
	EncryptionEnabled *bool `json:"encryption_enabled,omitempty"`
	// ImageURI is the URI of the source user image VHD of the disk.
	ImageURI string `json:"image_uri,omitempty"`
	// VHDURI is the URI of the VHD of the disk.
	VHDURI string `json:"vhd_uri,omitempty"`
	// BytesPerSecondThrottle is the read and write quota of a data disk,
	// in bytes per second. Azure gives it only for an Ultra Disk.
	BytesPerSecondThrottle *int64 `json:"bytes_per_second_throttle,omitempty"`
	// DiskCapacityBytes is the size of a data disk, in bytes. Azure gives
	// it only for an Ultra Disk.
	DiskCapacityBytes *int64 `json:"disk_capacity_bytes,omitempty"`
	// IsSharedDisk is true when resources share the data disk. Azure gives
	// it only for an Ultra Disk.
	IsSharedDisk *bool `json:"is_shared_disk,omitempty"`
	// IsUltraDisk is true when the data disk is an Ultra Disk.
	IsUltraDisk *bool `json:"is_ultra_disk,omitempty"`
	// OpsPerSecondThrottle is the read and write quota of a data disk, in
	// IOPS. Azure gives it only for an Ultra Disk.
	OpsPerSecondThrottle *int64 `json:"ops_per_second_throttle,omitempty"`
}

// ManagedDisk is the storage tier for a managed disk.
type ManagedDisk struct {
	ID                 string `json:"id,omitempty"`
	StorageAccountType string `json:"storage_account_type,omitempty"`
}

// Tag is one parsed key=value from the tagsList array.
type Tag struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SecurityProfile carries the VM's security posture flags.
type SecurityProfile struct {
	SecureBootEnabled string `json:"secure_boot_enabled,omitempty"`
	VirtualTPMEnabled string `json:"virtual_tpm_enabled,omitempty"`
	EncryptionAtHost  string `json:"encryption_at_host,omitempty"`
	// SecurityType is TrustedLaunch or ConfidentialVM.
	SecurityType string `json:"security_type,omitempty"`
}

// PublicKey is one SSH key attached to the VM via Azure's profile.
type PublicKey struct {
	KeyData string `json:"key_data"`
	Path    string `json:"path,omitempty"`
}

// Host is the Azure Dedicated Host a VM is pinned to, when present.
// Empty on standard pooled-host VMs.
type Host struct {
	ID string `json:"id"`
}

// HostGroup is the Azure Dedicated Host Group containing the VM's
// host, when present.
type HostGroup struct {
	ID string `json:"id"`
}

// OSProfile mirrors Azure's compute.osProfile object: the OS
// provisioning settings applied at VM creation.
type OSProfile struct {
	AdminUsername                 string `json:"admin_username,omitempty"`
	ComputerName                  string `json:"computer_name,omitempty"`
	DisablePasswordAuthentication string `json:"disable_password_authentication,omitempty"`
}

// AdditionalCapabilities mirrors Azure's compute.additionalCapabilities.
// Values are Azure-style string booleans ("true" / "false").
type AdditionalCapabilities struct {
	HibernationEnabled string `json:"hibernation_enabled,omitempty"`
}

// ExtendedLocation describes a non-standard Azure placement (edge
// zone, Azure Arc, Azure Local). Matches Azure's
// compute.extendedLocation.
type ExtendedLocation struct {
	Name string `json:"name,omitempty"`
	Type string `json:"type,omitempty"`
}

// Interface is one attached network interface.
type Interface struct {
	MACAddress string   `json:"mac_address,omitempty"`
	IPv4       *IPAddrs `json:"ipv4,omitempty"`
	IPv6       *IPAddrs `json:"ipv6,omitempty"`
}

// IPAddrs are the per-address-family sub-objects on an Interface.
type IPAddrs struct {
	IPAddresses []IPAddress `json:"ip_addresses,omitempty"`
	Subnets     []Subnet    `json:"subnets,omitempty"`
}

// IPAddress is one private/public pair on an interface.
type IPAddress struct {
	PrivateIP string `json:"private_ip,omitempty"`
	PublicIP  string `json:"public_ip,omitempty"`
}

// Subnet is one subnet range attached to an interface.
type Subnet struct {
	Address string `json:"address,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
}

// raw mirrors Azure's JSON response shape.
type raw struct {
	Compute *rawCompute `json:"compute"`
	Network *rawNetwork `json:"network"`
}

type rawCompute struct {
	AdditionalCapabilities   *rawAdditionalCapabilities `json:"additionalCapabilities"`
	AzEnvironment            string                     `json:"azEnvironment"`
	EvictionPolicy           string                     `json:"evictionPolicy"`
	ExtendedLocation         *rawExtendedLocation       `json:"extendedLocation"`
	Host                     *rawHost                   `json:"host"`
	HostGroup                *rawHostGroup              `json:"hostGroup"`
	IsHostCompatibilityLayer string                     `json:"isHostCompatibilityLayerVm"`
	LicenseType              string                     `json:"licenseType"`
	Location                 string                     `json:"location"`
	Name                     string                     `json:"name"`
	Offer                    string                     `json:"offer"`
	OSProfile                *rawOSProfile              `json:"osProfile"`
	OSType                   string                     `json:"osType"`
	PhysicalZone             string                     `json:"physicalZone"`
	PlacementGroupID         string                     `json:"placementGroupId"`
	Plan                     *Plan                      `json:"plan"`
	PlatformFaultDomain      string                     `json:"platformFaultDomain"`
	PlatformSubFaultDomain   string                     `json:"platformSubFaultDomain"`
	PlatformUpdateDomain     string                     `json:"platformUpdateDomain"`
	Priority                 string                     `json:"priority"`
	Provider                 string                     `json:"provider"`
	PublicKeys               []rawPublicKey             `json:"publicKeys"`
	Publisher                string                     `json:"publisher"`
	ResourceGroupName        string                     `json:"resourceGroupName"`
	ResourceID               string                     `json:"resourceId"`
	SecurityProfile          *rawSecurityProfile        `json:"securityProfile"`
	SKU                      string                     `json:"sku"`
	StorageProfile           *rawStorageProfile         `json:"storageProfile"`
	SubscriptionID           string                     `json:"subscriptionId"`
	Tags                     string                     `json:"tags"`
	TagsList                 []Tag                      `json:"tagsList"`
	Version                  string                     `json:"version"`
	VMID                     string                     `json:"vmId"`
	VMScaleSetName           string                     `json:"vmScaleSetName"`
	VMSize                   string                     `json:"vmSize"`
	VirtualMachineScaleSet   rawResource                `json:"virtualMachineScaleSet"`
	Zone                     string                     `json:"zone"`
}

type rawHost struct {
	ID string `json:"id"`
}

// rawResource is an object of IMDS that has only the ID of a resource.
type rawResource struct {
	ID string `json:"id"`
}

// rawURI is an object of IMDS that has only a URI.
type rawURI struct {
	URI string `json:"uri"`
}

type rawHostGroup struct {
	ID string `json:"id"`
}

type rawOSProfile struct {
	AdminUsername                 string `json:"adminUsername"`
	ComputerName                  string `json:"computerName"`
	DisablePasswordAuthentication string `json:"disablePasswordAuthentication"`
}

type rawAdditionalCapabilities struct {
	HibernationEnabled string `json:"hibernationEnabled"`
}

type rawExtendedLocation struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type rawSecurityProfile struct {
	SecureBootEnabled string `json:"secureBootEnabled"`
	VirtualTPMEnabled string `json:"virtualTpmEnabled"`
	EncryptionAtHost  string `json:"encryptionAtHost"`
	SecurityType      string `json:"securityType"`
}

type rawStorageProfile struct {
	OSDisk         *rawDisk           `json:"osDisk"`
	DataDisks      []rawDisk          `json:"dataDisks"`
	ImageReference *rawImageReference `json:"imageReference"`
	ResourceDisk   struct {
		Size string `json:"size"`
	} `json:"resourceDisk"`
}

type rawImageReference struct {
	ID                      string `json:"id"`
	CommunityGalleryImageID string `json:"communityGalleryImageId"`
	SharedGalleryImageID    string `json:"sharedGalleryImageId"`
	ExactVersion            string `json:"exactVersion"`
}

type rawDisk struct {
	Name              string          `json:"name"`
	DiskSizeGB        string          `json:"diskSizeGB"`
	Caching           string          `json:"caching"`
	CreateOption      string          `json:"createOption"`
	WriteAccelEnabled string          `json:"writeAcceleratorEnabled"`
	ManagedDisk       *rawManagedDisk `json:"managedDisk"`
	LUN               string          `json:"lun"`
	DiffDiskSettings  struct {
		Option string `json:"option"`
	} `json:"diffDiskSettings"`
	EncryptionSettings struct {
		Enabled string `json:"enabled"`
	} `json:"encryptionSettings"`
	Image                  rawURI `json:"image"`
	VHD                    rawURI `json:"vhd"`
	BytesPerSecondThrottle string `json:"bytesPerSecondThrottle"`
	DiskCapacityBytes      string `json:"diskCapacityBytes"`
	IsSharedDisk           string `json:"isSharedDisk"`
	IsUltraDisk            string `json:"isUltraDisk"`
	OpsPerSecondThrottle   string `json:"opsPerSecondThrottle"`
}

type rawManagedDisk struct {
	ID                 string `json:"id"`
	StorageAccountType string `json:"storageAccountType"`
}

type rawPublicKey struct {
	KeyData string `json:"keyData"`
	Path    string `json:"path"`
}

type rawNetwork struct {
	Interface []rawInterface `json:"interface"`
}

type rawInterface struct {
	MACAddress string    `json:"macAddress"`
	IPv4       rawIPInfo `json:"ipv4"`
	IPv6       rawIPInfo `json:"ipv6"`
}

type rawIPInfo struct {
	IPAddress []rawIPAddress `json:"ipAddress"`
	Subnet    []rawSubnet    `json:"subnet"`
}

type rawIPAddress struct {
	PrivateIPAddress string `json:"privateIpAddress"`
	PublicIPAddress  string `json:"publicIpAddress"`
}

type rawSubnet struct {
	Address string `json:"address"`
	Prefix  string `json:"prefix"`
}

// metadata fetches Azure's single-JSON metadata response.
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// FS is the filesystem that the waagent binary and the dhclient leases
	// are read from.
	FS avfs.VFS
}

// Key is the azure collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"azure",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi, for the chassis asset tag that each Azure VM has.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of azure, over HTTP"),
)

// collect reads the fact of azure on the host of src. It reads the metadata
// service through src.HTTP, so a fake host can answer it. A zero src.HTTP is
// the shared transport.
func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	return wire.Wire(&metadata{}, src).Collect(ctx, prior)
}

// client is the metadata client of c, which reads through c.HTTP.
func (c *metadata) client() *cloudmetadata.Client {
	return cloudmetadata.New(
		metadataBaseURL,
		cloudmetadata.WithHeader(metadataHeaderKey, metadataHeaderValue),
		cloudmetadata.WithTimeout(metadataTimeout),
		cloudmetadata.WithTransport(c.HTTP),
	)
}

// Collect gates the fetch on the Azure detection signals (the DMI
// chassis asset tag, the waagent binary, or DHCP option 245). Negotiates an api-version with the
// metadata service (matches Ohai's handshake), then fetches the
// instance document. Returns (nil, nil) when no detection signal
// fires or the endpoint is unreachable.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onAzure(c.FS, d) {
		return nil, ctx.Err()
	}
	version := c.negotiateAPIVersion(ctx)
	var r raw
	if err := c.client().GetJSON(ctx, metadataPath+"?api-version="+version, &r); err != nil {
		if errors.Is(err, cloudmetadata.ErrNotAvailable) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("read azure metadata: %w", err)
	}
	return transform(r)
}

// onAzure returns true when any of these detection signals fire:
//   - dmi's chassis asset tag is Azure's (cloud-init's signal)
//   - the waagent binary is at /usr/sbin/waagent or /usr/bin/waagent
//   - /var/lib/dhcp/dhclient.eth0.leases contains "unknown-245"
//
// The last two are Ohai's has_waagent? || has_dhcp_option_245? chain.
// Windows-specific signals (C:\WindowsAzure directory, DhcpDomain
// registry key) are not implemented, because gohai is Linux/macOS primary.
func onAzure(
	fs avfs.VFS,
	info *dmi.Info,
) bool {
	if info != nil && info.Chassis != nil && info.Chassis.AssetTag == dmiChassisAssetTag {
		return true
	}
	for _, path := range []string{waagentPath, waagentUsrBinPath} {
		if _, err := fs.Stat(path); err == nil {
			return true
		}
	}
	if body, err := fs.ReadFile(dhclientLeasesPath); err == nil {
		if bytes.Contains(body, []byte(dhcpOption245Signature)) {
			return true
		}
	}
	return false
}

// negotiateAPIVersion asks Azure's metadata service which versions
// it supports and picks the latest one gohai knows. Falls back to
// the last entry of supportedAPIVersions on any failure. Matches
// Ohai's best_api_version handshake: Azure returns HTTP 400 with
// a `newest-versions` JSON body when no api-version is supplied.
func (c *metadata) negotiateAPIVersion(
	ctx context.Context,
) string {
	fallback := supportedAPIVersions[len(supportedAPIVersions)-1]
	body, status, err := c.client().RawGet(ctx, metadataPath)
	if err != nil || status != http.StatusBadRequest {
		return fallback
	}
	var probe struct {
		NewestVersions []string `json:"newest-versions"`
	}
	if json.Unmarshal(body, &probe) != nil || len(probe.NewestVersions) == 0 {
		return fallback
	}
	supported := make(map[string]struct{}, len(supportedAPIVersions))
	for _, v := range supportedAPIVersions {
		supported[v] = struct{}{}
	}
	// Intersection, sorted descending, pick first.
	matches := make([]string, 0, len(probe.NewestVersions))
	for _, v := range probe.NewestVersions {
		if _, ok := supported[v]; ok {
			matches = append(matches, v)
		}
	}
	if len(matches) == 0 {
		return fallback
	}
	return slices.Max(matches)
}

// transform reshapes Azure's two-section response into the flat Info,
// aggregating per-interface IP addresses into top-level lists. IMDS gives
// each primitive as a string; a flag or a number that does not parse is an
// error, and the rest of Info is kept with it.
func transform(
	r raw,
) (*Info, error) {
	info := &Info{}
	var errs []error
	if r.Compute != nil {
		info.ID = r.Compute.VMID
		info.Name = r.Compute.Name
		info.Type = r.Compute.VMSize
		info.ResourceID = r.Compute.ResourceID
		info.ResourceGroupName = r.Compute.ResourceGroupName
		info.VMScaleSetName = r.Compute.VMScaleSetName
		info.VMScaleSetID = r.Compute.VirtualMachineScaleSet.ID
		info.Priority = r.Compute.Priority
		info.EvictionPolicy = r.Compute.EvictionPolicy
		info.Region = r.Compute.Location
		info.Zone = r.Compute.Zone
		info.PhysicalZone = r.Compute.PhysicalZone
		info.PlacementGroupID = r.Compute.PlacementGroupID
		info.PlatformFaultDomain = r.Compute.PlatformFaultDomain
		info.PlatformUpdateDomain = r.Compute.PlatformUpdateDomain
		info.AccountUID = r.Compute.SubscriptionID
		info.CloudPartition = r.Compute.AzEnvironment
		info.Offer = r.Compute.Offer
		info.Publisher = r.Compute.Publisher
		info.SKU = r.Compute.SKU
		info.Version = r.Compute.Version
		info.LicenseType = r.Compute.LicenseType
		info.OSType = r.Compute.OSType
		info.Provider = r.Compute.Provider
		info.Plan = r.Compute.Plan
		info.Tags = r.Compute.Tags
		info.TagsList = r.Compute.TagsList
		var err error
		info.IsHostCompatibilityLayer, err = parseBool(
			"isHostCompatibilityLayerVm", r.Compute.IsHostCompatibilityLayer,
		)
		errs = append(errs, err)
		info.PlatformSubFaultDomain, err = parse(
			"platformSubFaultDomain", r.Compute.PlatformSubFaultDomain, strconv.Atoi,
		)
		errs = append(errs, err)

		if r.Compute.SecurityProfile != nil {
			sp := SecurityProfile(*r.Compute.SecurityProfile)
			info.SecurityProfile = &sp
		}
		if r.Compute.Host != nil {
			h := Host(*r.Compute.Host)
			info.Host = &h
		}
		if r.Compute.HostGroup != nil {
			hg := HostGroup(*r.Compute.HostGroup)
			info.HostGroup = &hg
		}
		if r.Compute.OSProfile != nil {
			op := OSProfile(*r.Compute.OSProfile)
			info.OSProfile = &op
		}
		if r.Compute.AdditionalCapabilities != nil {
			ac := AdditionalCapabilities(*r.Compute.AdditionalCapabilities)
			info.AdditionalCapabilities = &ac
		}
		if r.Compute.ExtendedLocation != nil {
			el := ExtendedLocation(*r.Compute.ExtendedLocation)
			info.ExtendedLocation = &el
		}
		for _, pk := range r.Compute.PublicKeys {
			info.PublicKeys = append(info.PublicKeys, PublicKey(pk))
		}
		if r.Compute.StorageProfile != nil {
			info.StorageProfile = &StorageProfile{}
			// The imageReference of a Marketplace image has none of these
			// keys, and the fact has no empty object for it.
			if ir := r.Compute.StorageProfile.ImageReference; ir != nil &&
				*ir != (rawImageReference{}) {
				ref := ImageReference(*ir)
				info.StorageProfile.ImageReference = &ref
			}
			info.StorageProfile.ResourceDiskSizeKB, err = parse(
				"resourceDisk.size", r.Compute.StorageProfile.ResourceDisk.Size, parseInt64,
			)
			errs = append(errs, err)
			if r.Compute.StorageProfile.OSDisk != nil {
				d, err := convertDisk(*r.Compute.StorageProfile.OSDisk)
				errs = append(errs, err)
				info.StorageProfile.OSDisk = &d
			}
			for _, rd := range r.Compute.StorageProfile.DataDisks {
				d, err := convertDisk(rd)
				errs = append(errs, err)
				info.StorageProfile.DataDisks = append(info.StorageProfile.DataDisks, d)
			}
		}
	}
	if r.Network != nil {
		info.Interfaces = make(map[string]Interface, len(r.Network.Interface))
		for _, ri := range r.Network.Interface {
			iface := Interface{MACAddress: ri.MACAddress}
			if len(ri.IPv4.IPAddress) > 0 || len(ri.IPv4.Subnet) > 0 {
				iface.IPv4 = &IPAddrs{}
				for _, a := range ri.IPv4.IPAddress {
					iface.IPv4.IPAddresses = append(iface.IPv4.IPAddresses, IPAddress{
						PrivateIP: a.PrivateIPAddress,
						PublicIP:  a.PublicIPAddress,
					})
					if a.PrivateIPAddress != "" {
						info.LocalIPv4 = append(info.LocalIPv4, a.PrivateIPAddress)
					}
					if a.PublicIPAddress != "" {
						info.PublicIPv4 = append(info.PublicIPv4, a.PublicIPAddress)
					}
				}
				for _, sn := range ri.IPv4.Subnet {
					iface.IPv4.Subnets = append(iface.IPv4.Subnets, Subnet(sn))
				}
			}
			if len(ri.IPv6.IPAddress) > 0 || len(ri.IPv6.Subnet) > 0 {
				iface.IPv6 = &IPAddrs{}
				for _, a := range ri.IPv6.IPAddress {
					iface.IPv6.IPAddresses = append(iface.IPv6.IPAddresses, IPAddress{
						PrivateIP: a.PrivateIPAddress,
						PublicIP:  a.PublicIPAddress,
					})
					if a.PrivateIPAddress != "" {
						info.LocalIPv6 = append(info.LocalIPv6, a.PrivateIPAddress)
					}
					if a.PublicIPAddress != "" {
						info.PublicIPv6 = append(info.PublicIPv6, a.PublicIPAddress)
					}
				}
				for _, sn := range ri.IPv6.Subnet {
					iface.IPv6.Subnets = append(iface.IPv6.Subnets, Subnet(sn))
				}
			}
			info.Interfaces[ri.MACAddress] = iface
		}
	}
	return info, errors.Join(errs...)
}

// convertDisk is the Disk of r. A flag or a number that does not parse is
// an error.
func convertDisk(
	r rawDisk,
) (Disk, error) {
	d := Disk{
		Name:              r.Name,
		DiskSizeGB:        r.DiskSizeGB,
		Caching:           r.Caching,
		CreateOption:      r.CreateOption,
		WriteAccelEnabled: r.WriteAccelEnabled,
		DiffDiskOption:    r.DiffDiskSettings.Option,
		ImageURI:          r.Image.URI,
		VHDURI:            r.VHD.URI,
	}
	if r.ManagedDisk != nil {
		md := ManagedDisk(*r.ManagedDisk)
		d.ManagedDisk = &md
	}
	var errs [7]error
	d.LUN, errs[0] = parse("lun", r.LUN, strconv.Atoi)
	d.EncryptionEnabled, errs[1] = parse(
		"encryptionSettings.enabled", r.EncryptionSettings.Enabled, strconv.ParseBool,
	)
	d.BytesPerSecondThrottle, errs[2] = parse(
		"bytesPerSecondThrottle", r.BytesPerSecondThrottle, parseInt64,
	)
	d.DiskCapacityBytes, errs[3] = parse("diskCapacityBytes", r.DiskCapacityBytes, parseInt64)
	d.IsSharedDisk, errs[4] = parse("isSharedDisk", r.IsSharedDisk, strconv.ParseBool)
	d.IsUltraDisk, errs[5] = parse("isUltraDisk", r.IsUltraDisk, strconv.ParseBool)
	d.OpsPerSecondThrottle, errs[6] = parse(
		"opsPerSecondThrottle", r.OpsPerSecondThrottle, parseInt64,
	)
	return d, errors.Join(errs[:]...)
}

// parseBool reads the flag key of IMDS, which JSON gives as a string. An
// empty string is a value that does not apply, and is false.
func parseBool(
	key string,
	s string,
) (bool, error) {
	if s == "" {
		return false, nil
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return false, fmt.Errorf("read azure metadata %s: %w", key, err)
	}
	return v, nil
}

// parse reads the key of IMDS, which JSON gives as a string, with conv. An
// empty string is a value that does not apply, and is nil, so a real 0 or
// false is kept.
func parse[T any](
	key string,
	s string,
	conv func(string) (T, error),
) (*T, error) {
	if s == "" {
		return nil, nil
	}
	v, err := conv(s)
	if err != nil {
		return nil, fmt.Errorf("read azure metadata %s: %w", key, err)
	}
	return &v, nil
}

// parseInt64 reads a number that can be larger than an int on a 32-bit
// platform, such as a size in bytes.
func parseInt64(
	s string,
) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}
