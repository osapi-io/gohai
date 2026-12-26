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

// Package oci collects Oracle Cloud Infrastructure instance metadata
// from the link-local metadata server at http://169.254.169.254/opc/v2.
// The collector returns nil with no error when the endpoint is not
// reachable. That is the signal that the host isn't running on OCI.
package oci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// ProviderName is the canonical cloud identifier this collector
// populates. Consumers switching on Facts.Cloud().Name match against
// gohai.CloudOCI, which re-exports this constant.
const ProviderName = "oci"

// metadataBaseURL is OCI's link-local metadata endpoint.
const metadataBaseURL = "http://169.254.169.254/opc/v2"

// metadataTimeout matches Ohai's 6s read timeout in mixin/oci_metadata.rb.
const metadataTimeout = 6 * time.Second

// metadataAuthHeader / Value is OCI's literal Authorization header.
// It is not a JWT, only the hardcoded string their IMDSv2 expects. Matches
// Ohai's Ohai::Mixin::OciMetadata::OCI_METADATA_HEADERS.
const (
	metadataAuthHeader = "Authorization"
	metadataAuthValue  = "Bearer Oracle"
)

// dmiChassisAssetTag is the chassis.asset_tag value OCI writes.
// Matches Ohai's oci_chassis_asset_tag? regex (/OracleCloud.com/).
const dmiChassisAssetTag = "OracleCloud.com"

// Endpoint paths. Each is a separate JSON document Ohai fetches.
const (
	pathInstance = "/instance"
	pathVNICs    = "/vnics"
	pathVolumes  = "/allVolumeAttachments"
)

// Info is the OCI view. Flat shape combining fields from OCI's three
// metadata endpoints (instance, vnics, volume attachments).
type Info struct {
	// From /instance.
	ID                  string       `json:"id"                              doc:"The instance OCID."`
	Name                string       `json:"name,omitempty"                  doc:"The instance display name."`
	Hostname            string       `json:"hostname,omitempty"              doc:"The instance hostname."`
	Type                string       `json:"type,omitempty"                  doc:"The compute shape, for example VM.Standard.E4.Flex."`
	ShapeConfig         *ShapeConfig `json:"shape_config,omitempty"          doc:"The resource profile of the shape."`
	ImageID             string       `json:"image_id,omitempty"              doc:"The image OCID."`
	Region              string       `json:"region,omitempty"                doc:"The short code of the region, for example phx."`
	CanonicalRegionName string       `json:"canonical_region_name,omitempty" doc:"The full region name, for example us-phoenix-1."`
	Zone                string       `json:"zone,omitempty"                  doc:"The OCI availability domain."`
	ADName              string       `json:"ad_name,omitempty"               doc:"The name of the availability domain in its region, for example iad-ad-1."`
	FaultDomain         string       `json:"fault_domain,omitempty"          doc:"The OCI fault domain."`
	CompartmentID       string       `json:"compartment_id,omitempty"        doc:"The compartment OCID."`
	AccountUID          string       `json:"account_uid,omitempty"           doc:"The tenancy OCID."`
	State               string       `json:"state,omitempty"                 doc:"The lifecycle state, for example RUNNING."`
	TimeCreated         int64        `json:"time_created,omitempty"          doc:"The creation time, in Unix milliseconds."`
	// DefinedTags are the defined tags of the instance, by tag
	// namespace, then by tag key: {"Operations": {"CostCenter": "42"}}.
	// Each value is a string.
	DefinedTags  map[string]map[string]string `json:"defined_tags,omitempty"  doc:"The OCI defined tags, by tag namespace, then by tag key, such as {'Operations': {'CostCenter': '42'}}."`
	FreeformTags map[string]string            `json:"freeform_tags,omitempty" doc:"The OCI free-form tags."`
	RegionInfo   *RegionInfo                  `json:"region_info,omitempty"   doc:"A subrecord that identifies the geographic location."`
	PublicKeys   []string                     `json:"public_keys,omitempty"   doc:"The SSH public keys of the instance, from metadata.ssh_authorized_keys."`

	// Agent + availability + lifecycle.
	AgentConfig        *AgentConfig        `json:"agent_config,omitempty"         doc:"The Oracle Cloud Agent state: the management, monitoring and plugin switches, and the desired state of each plugin."`
	AvailabilityConfig *AvailabilityConfig `json:"availability_config,omitempty"  doc:"The recovery preferences for maintenance: live migration and the recovery action."`
	InstancePoolID     string              `json:"instance_pool_id,omitempty"     doc:"The OCID of the parent instance pool. It is empty on stand-alone VMs."`
	DedicatedVMHostID  string              `json:"dedicated_vm_host_id,omitempty" doc:"The OCID of the dedicated VM host. It is empty on shared infrastructure."`

	// Launch-time configuration (boot volume, firmware, IMDS encryption).
	LaunchOptions  *LaunchOptions  `json:"launch_options,omitempty"  doc:"The VM configuration at launch: boot volume type, firmware, network type and encryption in transit."`
	SourceDetails  *SourceDetails  `json:"source_details,omitempty"  doc:"The image or boot volume source data: source_type, image_id, boot_volume_size_in_gbs, kms_key_id."`
	PlatformConfig *PlatformConfig `json:"platform_config,omitempty" doc:"The platform configuration of the shape. Its type, such as AMD_VM or AMD_MILAN_BM, decides which other fields OCI gives."`

	// From /vnics: virtual NICs.
	VNICs []VNIC `json:"vnics,omitempty" doc:"Each virtual NIC: its private IPv4 and IPv6 addresses, its MAC, its VLAN tag, its subnets and its virtual routers."`

	// From /allVolumeAttachments. Keyed by attachment OCID to match
	// Ohai's metadata.volumes[<id>] = v shape.
	VolumeAttachments map[string]VolumeAttachment `json:"volume_attachments,omitempty" doc:"Each attached volume, with its attachment OCID as the key, as Ohai's metadata.volumes has them: its type, its volume, its device, its state and its multipath devices."`
}

// AgentConfig carries the Oracle Cloud Agent's enablement state and
// plugin toggles. Populated from compute.agentConfig.
type AgentConfig struct {
	IsManagementDisabled bool `json:"is_management_disabled,omitempty"`
	IsMonitoringDisabled bool `json:"is_monitoring_disabled,omitempty"`
	AllPluginsDisabled   bool `json:"are_all_plugins_disabled,omitempty"`
	// Plugins is each plugin of the agent that the instance configures.
	Plugins []AgentPlugin `json:"plugins,omitempty"`
}

// AgentPlugin is one plugin of the Oracle Cloud Agent, from
// compute.agentConfig.pluginsConfig.
type AgentPlugin struct {
	// Name is the name of the plugin, for example Compute Instance
	// Monitoring.
	Name string `json:"name,omitempty"`
	// DesiredState is ENABLED or DISABLED.
	DesiredState string `json:"desired_state,omitempty"`
}

// AvailabilityConfig is OCI's maintenance / recovery preferences.
type AvailabilityConfig struct {
	IsLiveMigrationPreferred bool   `json:"is_live_migration_preferred,omitempty"`
	RecoveryAction           string `json:"recovery_action,omitempty"`
}

// LaunchOptions captures VM launch-time choices (firmware type, boot
// volume backend, in-flight encryption). Populated from compute.launchOptions.
type LaunchOptions struct {
	BootVolumeType                  string `json:"boot_volume_type,omitempty"`
	Firmware                        string `json:"firmware,omitempty"`
	NetworkType                     string `json:"network_type,omitempty"`
	RemoteDataVolumeType            string `json:"remote_data_volume_type,omitempty"`
	IsConsistentVolumeNamingEnabled bool   `json:"is_consistent_volume_naming_enabled,omitempty"`
	IsPVEncryptionInTransitEnabled  bool   `json:"is_pv_encryption_in_transit_enabled,omitempty"`
}

// PlatformConfig is the platform configuration of an instance whose shape
// has one, from compute.platformConfig. Type is the platform, such as
// AMD_VM, INTEL_VM, AMD_MILAN_BM or INTEL_ICELAKE_BM, and it decides which
// other fields OCI gives: a virtual machine has the five fields from
// IsSecureBootEnabled to IsSymmetricMultiThreadingEnabled, and a bare
// metal shape has more. The fields are the union of the PlatformConfig
// types of the OCI Core Services API (core/*_platform_config.go of
// oci-go-sdk). A bool is a pointer, because OCI leaves out a setting that
// the platform does not have, and false is a setting.
type PlatformConfig struct {
	Type                                     string            `json:"type,omitempty"`
	IsSecureBootEnabled                      *bool             `json:"is_secure_boot_enabled,omitempty"`
	IsTrustedPlatformModuleEnabled           *bool             `json:"is_trusted_platform_module_enabled,omitempty"`
	IsMeasuredBootEnabled                    *bool             `json:"is_measured_boot_enabled,omitempty"`
	IsMemoryEncryptionEnabled                *bool             `json:"is_memory_encryption_enabled,omitempty"`
	IsSymmetricMultiThreadingEnabled         *bool             `json:"is_symmetric_multi_threading_enabled,omitempty"`
	IsAccessControlServiceEnabled            *bool             `json:"is_access_control_service_enabled,omitempty"`
	AreVirtualInstructionsEnabled            *bool             `json:"are_virtual_instructions_enabled,omitempty"`
	IsInputOutputMemoryManagementUnitEnabled *bool             `json:"is_input_output_memory_management_unit_enabled,omitempty"`
	PercentageOfCoresEnabled                 int               `json:"percentage_of_cores_enabled,omitempty"`
	NUMANodesPerSocket                       string            `json:"numa_nodes_per_socket,omitempty"`
	ConfigMap                                map[string]string `json:"config_map,omitempty"`
}

// SourceDetails describes the image the instance booted from.
type SourceDetails struct {
	SourceType          string `json:"source_type,omitempty"`
	ImageID             string `json:"image_id,omitempty"`
	BootVolumeID        string `json:"boot_volume_id,omitempty"`
	BootVolumeSizeInGBs int    `json:"boot_volume_size_in_gbs,omitempty"`
	KMSKeyID            string `json:"kms_key_id,omitempty"`
}

// ShapeConfig is the compute shape's resource profile.
type ShapeConfig struct {
	OCPUs                     float64 `json:"ocpus,omitempty"`
	MemoryInGBs               float64 `json:"memory_in_gbs,omitempty"`
	NetworkingBandwidthInGbps float64 `json:"networking_bandwidth_in_gbps,omitempty"`
	MaxVNICAttachments        int     `json:"max_vnic_attachments,omitempty"`
	GPUs                      int     `json:"gpus,omitempty"`
}

// RegionInfo is the geographic identification sub-record.
type RegionInfo struct {
	RealmKey             string `json:"realm_key,omitempty"`
	RealmDomainComponent string `json:"realm_domain_component,omitempty"`
	RegionKey            string `json:"region_key,omitempty"`
	RegionIdentifier     string `json:"region_identifier,omitempty"`
}

// VNIC is one attached virtual network interface.
type VNIC struct {
	VNICID          string `json:"vnic_id"`
	PrivateIP       string `json:"private_ip,omitempty"`
	VLANTag         *int   `json:"vlan_tag,omitempty"`
	MACAddr         string `json:"mac_addr,omitempty"`
	VirtualRouterIP string `json:"virtual_router_ip,omitempty"`
	SubnetCIDRBlock string `json:"subnet_cidr_block,omitempty"`
	NICIndex        *int   `json:"nic_index,omitempty"`
	// SecondaryPrivateIPs are the other private IPv4 addresses of the
	// VNIC, and SecondaryPrivateIPCIDRs are the same addresses in CIDR
	// form.
	SecondaryPrivateIPs     []string `json:"secondary_private_ips,omitempty"`
	SecondaryPrivateIPCIDRs []string `json:"secondary_private_ip_cidrs,omitempty"`
	// SubnetCIDRBlocks are the IPv4 CIDRs of the subnet.
	SubnetCIDRBlocks []string `json:"subnet_cidr_blocks,omitempty"`
	// IPv6Addresses are the IPv6 addresses of the VNIC, and
	// IPv6AddressCIDRs are the same addresses in CIDR form.
	IPv6Addresses    []string `json:"ipv6_addresses,omitempty"`
	IPv6AddressCIDRs []string `json:"ipv6_address_cidrs,omitempty"`
	// IPv6SubnetCIDRBlock is the IPv6 CIDR of the subnet, and
	// IPv6SubnetCIDRBlocks are all the IPv6 CIDRs of the subnet.
	IPv6SubnetCIDRBlock  string   `json:"ipv6_subnet_cidr_block,omitempty"`
	IPv6SubnetCIDRBlocks []string `json:"ipv6_subnet_cidr_blocks,omitempty"`
	// IPv6VirtualRouterIP is the IPv6 address of the virtual router (the
	// gateway).
	IPv6VirtualRouterIP string `json:"ipv6_virtual_router_ip,omitempty"`
}

// VolumeAttachment is one attached volume.
type VolumeAttachment struct {
	ID                  string `json:"id"`
	AttachmentType      string `json:"attachment_type,omitempty"`
	DisplayName         string `json:"display_name,omitempty"`
	VolumeID            string `json:"volume_id,omitempty"`
	IsReadOnly          bool   `json:"is_read_only,omitempty"`
	LifecycleState      string `json:"lifecycle_state,omitempty"`
	DevicePath          string `json:"device,omitempty"`
	IQN                 string `json:"iqn,omitempty"`
	IPv4                string `json:"ipv4,omitempty"`
	Port                int    `json:"port,omitempty"`
	EncryptionInTransit bool   `json:"encryption_in_transit,omitempty"`
	// MultipathDevices are the other iSCSI paths of a multipath
	// attachment.
	MultipathDevices []MultipathDevice `json:"multipath_devices,omitempty"`
}

// MultipathDevice is one iSCSI path of a multipath volume attachment. The
// source has the same keys, so the raw attachment uses this type too.
type MultipathDevice struct {
	IPv4 string `json:"ipv4,omitempty"`
	IQN  string `json:"iqn,omitempty"`
	Port int    `json:"port,omitempty"`
}

// raw types mirror OCI's response shapes for verbatim unmarshal.
type rawInstance struct {
	ID                  string                       `json:"id"`
	DisplayName         string                       `json:"displayName"`
	Hostname            string                       `json:"hostname"`
	Shape               string                       `json:"shape"`
	ShapeConfig         *rawShapeConfig              `json:"shapeConfig"`
	Image               string                       `json:"image"`
	Region              string                       `json:"region"`
	CanonicalRegionName string                       `json:"canonicalRegionName"`
	AvailabilityDomain  string                       `json:"availabilityDomain"`
	OCIADName           string                       `json:"ociAdName"`
	FaultDomain         string                       `json:"faultDomain"`
	CompartmentID       string                       `json:"compartmentId"`
	TenantID            string                       `json:"tenantId"`
	State               string                       `json:"state"`
	TimeCreated         int64                        `json:"timeCreated"`
	DefinedTags         map[string]map[string]string `json:"definedTags"`
	FreeformTags        map[string]string            `json:"freeformTags"`
	RegionInfo          *rawRegionInfo               `json:"regionInfo"`
	// Metadata reads only ssh_authorized_keys: the other keys and user_data
	// are data that OCI passes to software in the guest, not labels.
	Metadata struct {
		SSHAuthorizedKeys string `json:"ssh_authorized_keys"`
	} `json:"metadata"`

	AgentConfig        *rawAgentConfig        `json:"agentConfig"`
	AvailabilityConfig *rawAvailabilityConfig `json:"availabilityConfig"`
	InstancePoolID     string                 `json:"instancePoolId"`
	DedicatedVMHostID  string                 `json:"dedicatedVmHostId"`
	LaunchOptions      *rawLaunchOptions      `json:"launchOptions"`
	SourceDetails      *rawSourceDetails      `json:"sourceDetails"`
	PlatformConfig     *rawPlatformConfig     `json:"platformConfig"`
}

// rawAgentConfig is the agentConfig of the instance metadata, whose keys
// have no "is" or "are", as the documentation of the metadata gives them.
type rawAgentConfig struct {
	IsManagementDisabled bool             `json:"managementDisabled"`
	IsMonitoringDisabled bool             `json:"monitoringDisabled"`
	AllPluginsDisabled   bool             `json:"allPluginsDisabled"`
	PluginsConfig        []rawAgentPlugin `json:"pluginsConfig"`
}

type rawAgentPlugin struct {
	Name         string `json:"name"`
	DesiredState string `json:"desiredState"`
}

type rawAvailabilityConfig struct {
	IsLiveMigrationPreferred bool   `json:"isLiveMigrationPreferred"`
	RecoveryAction           string `json:"recoveryAction"`
}

type rawLaunchOptions struct {
	BootVolumeType                  string `json:"bootVolumeType"`
	Firmware                        string `json:"firmware"`
	NetworkType                     string `json:"networkType"`
	RemoteDataVolumeType            string `json:"remoteDataVolumeType"`
	IsConsistentVolumeNamingEnabled bool   `json:"isConsistentVolumeNamingEnabled"`
	IsPVEncryptionInTransitEnabled  bool   `json:"isPvEncryptionInTransitEnabled"`
}

type rawPlatformConfig struct {
	Type                                     string            `json:"type"`
	IsSecureBootEnabled                      *bool             `json:"isSecureBootEnabled"`
	IsTrustedPlatformModuleEnabled           *bool             `json:"isTrustedPlatformModuleEnabled"`
	IsMeasuredBootEnabled                    *bool             `json:"isMeasuredBootEnabled"`
	IsMemoryEncryptionEnabled                *bool             `json:"isMemoryEncryptionEnabled"`
	IsSymmetricMultiThreadingEnabled         *bool             `json:"isSymmetricMultiThreadingEnabled"`
	IsAccessControlServiceEnabled            *bool             `json:"isAccessControlServiceEnabled"`
	AreVirtualInstructionsEnabled            *bool             `json:"areVirtualInstructionsEnabled"`
	IsInputOutputMemoryManagementUnitEnabled *bool             `json:"isInputOutputMemoryManagementUnitEnabled"`
	PercentageOfCoresEnabled                 int               `json:"percentageOfCoresEnabled"`
	NUMANodesPerSocket                       string            `json:"numaNodesPerSocket"`
	ConfigMap                                map[string]string `json:"configMap"`
}

type rawSourceDetails struct {
	SourceType          string `json:"sourceType"`
	ImageID             string `json:"imageId"`
	BootVolumeID        string `json:"bootVolumeId"`
	BootVolumeSizeInGBs int    `json:"bootVolumeSizeInGBs"`
	KMSKeyID            string `json:"kmsKeyId"`
}

type rawShapeConfig struct {
	OCPUs                     float64 `json:"ocpus"`
	MemoryInGBs               float64 `json:"memoryInGBs"`
	NetworkingBandwidthInGbps float64 `json:"networkingBandwidthInGbps"`
	MaxVNICAttachments        int     `json:"maxVnicAttachments"`
	GPUs                      int     `json:"gpus"`
}

type rawRegionInfo struct {
	RealmKey             string `json:"realmKey"`
	RealmDomainComponent string `json:"realmDomainComponent"`
	RegionKey            string `json:"regionKey"`
	RegionIdentifier     string `json:"regionIdentifier"`
}

type rawVNIC struct {
	VNICID          string `json:"vnicId"`
	PrivateIP       string `json:"privateIp"`
	VLANTag         *int   `json:"vlanTag"`
	MACAddr         string `json:"macAddr"`
	VirtualRouterIP string `json:"virtualRouterIp"`
	SubnetCIDRBlock string `json:"subnetCidrBlock"`
	NICIndex        *int   `json:"nicIndex"`

	SecondaryPrivateIPs     []string `json:"secondaryPrivateIps"`
	SecondaryPrivateIPCIDRs []string `json:"secondaryPrivateIpCidrs"`
	SubnetCIDRBlocks        []string `json:"subnetCidrBlocks"`
	IPv6Addresses           []string `json:"ipv6Addresses"`
	IPv6AddressCIDRs        []string `json:"ipv6AddressCidrs"`
	IPv6SubnetCIDRBlock     string   `json:"ipv6SubnetCidrBlock"`
	IPv6SubnetCIDRBlocks    []string `json:"ipv6SubnetCidrBlocks"`
	IPv6VirtualRouterIP     string   `json:"ipv6VirtualRouterIp"`
}

type rawVolumeAttachment struct {
	ID                  string `json:"id"`
	AttachmentType      string `json:"attachmentType"`
	DisplayName         string `json:"displayName"`
	VolumeID            string `json:"volumeId"`
	IsReadOnly          bool   `json:"isReadOnly"`
	LifecycleState      string `json:"lifecycleState"`
	DevicePath          string `json:"device"`
	IQN                 string `json:"iqn"`
	IPv4                string `json:"ipv4"`
	Port                int    `json:"port"`
	EncryptionInTransit bool   `json:"encryptionInTransit"`

	MultipathDevices []MultipathDevice `json:"multipathDevices"`
}

// metadata fetches OCI's three metadata endpoints.
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// Family is the host's family, which wire.Wire sets. Oracle Cloud has no
	// macOS instances, so with no dmi fact on macOS the collector does not
	// ask the metadata service.
	Family string
}

// Key is the oci collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"oci",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi, because OCI's signature is chassis.asset_tag
	// containing "OracleCloud.com". Matches Ohai's oci_chassis_asset_tag?.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of oci, over HTTP"),
)

// collect reads the fact of oci on the host of src. It reads the metadata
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
		cloudmetadata.WithHeader(metadataAuthHeader, metadataAuthValue),
		cloudmetadata.WithTimeout(metadataTimeout),
		cloudmetadata.WithTransport(c.HTTP),
	)
}

// Collect gates the fetch on a DMI chassis.asset_tag match, then
// fetches the three OCI metadata documents. An instance document with no
// answer, or a 404, means the host is not on OCI, and gives (nil, nil). A
// VNIC or volume document that is not there (a 404 on a lightweight
// shape) leaves its part empty. When dmi did not run, so nothing has said
// the host is on OCI, any 4xx is also "not there": it is another service,
// not OCI's. Any other failure of a document, such as an HTTP 5xx,
// malformed JSON or a cancelled context, is an error.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onOCI(d, c.Family) {
		return nil, ctx.Err()
	}

	probing := d == nil

	var ri rawInstance
	found, err := c.document(ctx, pathInstance, &ri, probing)
	if err != nil || !found {
		return nil, err
	}
	info := transformInstance(ri)

	var vnics []rawVNIC
	if _, err := c.document(ctx, pathVNICs, &vnics, probing); err != nil {
		return nil, err
	}
	for _, v := range vnics {
		info.VNICs = append(info.VNICs, VNIC(v))
	}

	var vols []rawVolumeAttachment
	if _, err := c.document(ctx, pathVolumes, &vols, probing); err != nil {
		return nil, err
	}
	if len(vols) > 0 {
		info.VolumeAttachments = make(map[string]VolumeAttachment, len(vols))
	}
	for _, v := range vols {
		if v.ID == "" {
			continue
		}
		info.VolumeAttachments[v.ID] = VolumeAttachment(v)
	}

	return info, nil
}

// document reads the JSON document at path into out. It reports false
// with no error when the document is not there: no answer, a 404, or,
// while probing a host that DMI did not confirm, any 4xx. Any other
// failure is an error.
func (c *metadata) document(
	ctx context.Context,
	path string,
	out any,
	probing bool,
) (bool, error) {
	body, err := c.client().Lookup(ctx, path)
	if errors.Is(err, cloudmetadata.ErrNotAvailable) ||
		(probing && cloudmetadata.ClientError(err)) {
		return false, ctx.Err()
	}
	if err != nil {
		return false, fmt.Errorf("oci: %w", err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return false, fmt.Errorf("oci: decode %s: %w", path, err)
	}

	return true, nil
}

// onOCI checks the dmi collector's chassis.asset_tag for the
// "OracleCloud.com" signature. Fails open when dmi has no fact, except on macOS.
func onOCI(
	info *dmi.Info,
	fam string,
) bool {
	// With no dmi fact, as when a caller asked for this collector alone,
	// only the metadata service can tell, except on macOS, which has no
	// OCI instances (ProbeWithoutDMI). A host whose DMI has no
	// such table, such as a container or a host with no
	// /sys/class/dmi, is not this cloud, so it is not probed.
	if info == nil {
		return cloudmetadata.ProbeWithoutDMI(fam)
	}
	if info.Chassis == nil {
		return false
	}
	return strings.Contains(info.Chassis.AssetTag, dmiChassisAssetTag)
}

// transformInstance maps the raw instance response to Info.
func transformInstance(
	r rawInstance,
) *Info {
	info := &Info{
		ID:                  r.ID,
		Name:                r.DisplayName,
		Hostname:            r.Hostname,
		Type:                r.Shape,
		ImageID:             r.Image,
		Region:              r.Region,
		CanonicalRegionName: r.CanonicalRegionName,
		Zone:                r.AvailabilityDomain,
		ADName:              r.OCIADName,
		FaultDomain:         r.FaultDomain,
		CompartmentID:       r.CompartmentID,
		AccountUID:          r.TenantID,
		State:               r.State,
		TimeCreated:         r.TimeCreated,
		DefinedTags:         r.DefinedTags,
		FreeformTags:        r.FreeformTags,
		InstancePoolID:      r.InstancePoolID,
		DedicatedVMHostID:   r.DedicatedVMHostID,
	}
	if r.ShapeConfig != nil {
		sc := ShapeConfig(*r.ShapeConfig)
		info.ShapeConfig = &sc
	}
	if r.RegionInfo != nil {
		ri := RegionInfo(*r.RegionInfo)
		info.RegionInfo = &ri
	}
	for line := range strings.Lines(r.Metadata.SSHAuthorizedKeys) {
		if key := strings.TrimSpace(line); key != "" {
			info.PublicKeys = append(info.PublicKeys, key)
		}
	}
	if r.AgentConfig != nil {
		ac := AgentConfig{
			IsManagementDisabled: r.AgentConfig.IsManagementDisabled,
			IsMonitoringDisabled: r.AgentConfig.IsMonitoringDisabled,
			AllPluginsDisabled:   r.AgentConfig.AllPluginsDisabled,
		}
		for _, p := range r.AgentConfig.PluginsConfig {
			ac.Plugins = append(ac.Plugins, AgentPlugin(p))
		}
		info.AgentConfig = &ac
	}
	if r.AvailabilityConfig != nil {
		av := AvailabilityConfig(*r.AvailabilityConfig)
		info.AvailabilityConfig = &av
	}
	if r.LaunchOptions != nil {
		lo := LaunchOptions(*r.LaunchOptions)
		info.LaunchOptions = &lo
	}
	if r.SourceDetails != nil {
		sd := SourceDetails(*r.SourceDetails)
		info.SourceDetails = &sd
	}
	if r.PlatformConfig != nil {
		pc := PlatformConfig(*r.PlatformConfig)
		info.PlatformConfig = &pc
	}
	return info
}
