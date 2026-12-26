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
	"2021-11-15", "2021-12-13", "2023-07-01",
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
	ID                string `json:"id"`
	Name              string `json:"name,omitempty"`
	Type              string `json:"type,omitempty"`
	ResourceID        string `json:"resource_id,omitempty"`
	ResourceGroupName string `json:"resource_group_name,omitempty"`
	VMScaleSetName    string `json:"vm_scale_set_name,omitempty"`
	Priority          string `json:"priority,omitempty"`
	EvictionPolicy    string `json:"eviction_policy,omitempty"`

	// Placement.
	Region               string `json:"region,omitempty"`
	Zone                 string `json:"zone,omitempty"`
	PlacementGroupID     string `json:"placement_group_id,omitempty"`
	PlatformFaultDomain  string `json:"platform_fault_domain,omitempty"`
	PlatformUpdateDomain string `json:"platform_update_domain,omitempty"`

	// Account.
	AccountUID     string `json:"account_uid,omitempty"`
	CloudPartition string `json:"cloud_partition,omitempty"`

	// Image.
	Offer          string          `json:"offer,omitempty"`
	Publisher      string          `json:"publisher,omitempty"`
	SKU            string          `json:"sku,omitempty"`
	Version        string          `json:"version,omitempty"`
	LicenseType    string          `json:"license_type,omitempty"`
	OSType         string          `json:"os_type,omitempty"`
	Provider       string          `json:"provider,omitempty"`
	Plan           *Plan           `json:"plan,omitempty"`
	StorageProfile *StorageProfile `json:"storage_profile,omitempty"`

	// Free-form data.
	Tags                     string `json:"tags,omitempty"`
	TagsList                 []Tag  `json:"tags_list,omitempty"`
	IsHostCompatibilityLayer bool   `json:"is_host_compatibility_layer_vm,omitempty"`

	// Security.
	SecurityProfile *SecurityProfile `json:"security_profile,omitempty"`
	PublicKeys      []PublicKey      `json:"public_keys,omitempty"`

	// Dedicated host assignment (Azure Dedicated Hosts feature).
	Host      *Host      `json:"host,omitempty"`
	HostGroup *HostGroup `json:"host_group,omitempty"`

	// OS-level profile (computer name, admin user).
	OSProfile *OSProfile `json:"os_profile,omitempty"`

	// Feature toggles (e.g. hibernation).
	AdditionalCapabilities *AdditionalCapabilities `json:"additional_capabilities,omitempty"`

	// Non-standard Azure region placement (Azure Arc, edge zones,
	// Azure Local). Empty on standard Azure VMs.
	ExtendedLocation *ExtendedLocation `json:"extended_location,omitempty"`

	// Network. Interfaces is keyed by MAC to match Ohai's
	// metadata.network.interfaces[<mac>] shape. The Public/Local
	// top-level lists are aggregated across all interfaces.
	Interfaces map[string]Interface `json:"interfaces,omitempty"`
	PublicIPv4 []string             `json:"public_ipv4,omitempty"`
	LocalIPv4  []string             `json:"local_ipv4,omitempty"`
	PublicIPv6 []string             `json:"public_ipv6,omitempty"`
	LocalIPv6  []string             `json:"local_ipv6,omitempty"`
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
}

// Disk is one OS or data disk.
type Disk struct {
	Name              string       `json:"name,omitempty"`
	DiskSizeGB        string       `json:"disk_size_gb,omitempty"`
	Caching           string       `json:"caching,omitempty"`
	CreateOption      string       `json:"create_option,omitempty"`
	WriteAccelEnabled string       `json:"write_accelerator_enabled,omitempty"`
	ManagedDisk       *ManagedDisk `json:"managed_disk,omitempty"`
	LUN               int          `json:"lun,omitempty"` // data disks only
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
	PlacementGroupID         string                     `json:"placementGroupId"`
	Plan                     *Plan                      `json:"plan"`
	PlatformFaultDomain      string                     `json:"platformFaultDomain"`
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
	Zone                     string                     `json:"zone"`
}

type rawHost struct {
	ID string `json:"id"`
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
}

type rawStorageProfile struct {
	OSDisk    *rawDisk  `json:"osDisk"`
	DataDisks []rawDisk `json:"dataDisks"`
}

type rawDisk struct {
	Name              string          `json:"name"`
	DiskSizeGB        string          `json:"diskSizeGB"`
	Caching           string          `json:"caching"`
	CreateOption      string          `json:"createOption"`
	WriteAccelEnabled string          `json:"writeAcceleratorEnabled"`
	ManagedDisk       *rawManagedDisk `json:"managedDisk"`
	LUN               string          `json:"lun"`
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

// New returns the azure collector on the real host.
func New() collector.Collector {
	return NewWith(source.Sources{})
}

// NewWith returns the azure collector reading the host through src. It reads
// the metadata service through src.HTTP, so a fake host can answer it. A
// zero src.HTTP is the shared transport.
func NewWith(
	src source.Sources,
) collector.Collector {
	return wire.Wire(&metadata{}, src)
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

// Name returns "azure".
func (*metadata) Name() string { return "azure" }

// Category returns "cloud".
func (*metadata) Category() collector.Category { return collector.CategoryCloud }

// DefaultEnabled returns false, because cloud collectors are opt-in.
func (*metadata) DefaultEnabled() bool { return false }

// Privilege returns NoPrivilege: it reads nothing that only root can read.
func (*metadata) Privilege() collector.Privilege { return collector.NoPrivilege() }

// Dependencies declares dmi, for the chassis asset tag that each Azure
// VM has.
func (*metadata) Dependencies() []string { return []string{"dmi"} }

// Collect gates the fetch on the Azure detection signals (the DMI
// chassis asset tag, the waagent binary, or DHCP option 245). Negotiates an api-version with the
// metadata service (matches Ohai's handshake), then fetches the
// instance document. Returns (nil, nil) when no detection signal
// fires or the endpoint is unreachable.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.PriorResults,
) (any, error) {
	if !onAzure(c.FS, prior) {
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
	prior collector.PriorResults,
) bool {
	if info, ok := collector.GetDep[*dmi.Info](prior, "dmi"); ok && info != nil &&
		info.Chassis != nil && info.Chassis.AssetTag == dmiChassisAssetTag {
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
		info.Priority = r.Compute.Priority
		info.EvictionPolicy = r.Compute.EvictionPolicy
		info.Region = r.Compute.Location
		info.Zone = r.Compute.Zone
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

// convertDisk is the Disk of r. A lun that does not parse is an error.
func convertDisk(
	r rawDisk,
) (Disk, error) {
	lun, err := parseInt("lun", r.LUN)
	d := Disk{
		Name:              r.Name,
		DiskSizeGB:        r.DiskSizeGB,
		Caching:           r.Caching,
		CreateOption:      r.CreateOption,
		WriteAccelEnabled: r.WriteAccelEnabled,
		LUN:               lun,
	}
	if r.ManagedDisk != nil {
		md := ManagedDisk(*r.ManagedDisk)
		d.ManagedDisk = &md
	}
	return d, err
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

// parseInt reads the number key of IMDS, which JSON gives as a string. An
// empty string is a value that does not apply, and is 0.
func parseInt(
	key string,
	s string,
) (int, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("read azure metadata %s: %w", key, err)
	}
	return v, nil
}
