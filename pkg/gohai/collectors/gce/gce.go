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

// Package gce collects instance and project metadata from the Google
// Compute Engine metadata server (http://metadata.google.internal/).
// The collector returns nil with no error when the endpoint is not
// reachable. That is the signal that the host isn't running on GCE.
package gce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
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
// gohai.CloudGCE, which re-exports this constant.
const ProviderName = "gce"

// dmiProductName is the SMBIOS product_name signature GCE VMs
// advertise. Matches Ohai's has_gce_dmi? substring check against
// /sys/class/dmi/id/product_name.
const dmiProductName = "Google Compute Engine"

// metadataBaseURL is GCE's link-local metadata service. The trailing
// dot on the hostname defeats the host's DNS search path (matches
// Ohai's Ohai::Mixin::GCEMetadata::GCE_METADATA_ADDR).
const metadataBaseURL = "http://metadata.google.internal./computeMetadata/v1"

// metadataTimeout matches Ohai's 6s read timeout in mixin/gce_metadata.rb.
const metadataTimeout = 6 * time.Second

// metadataFlavorHeader is required by GCE. Without it the service
// rejects the request with 403. Protects against lateral SSRF-style
// requests that wouldn't know to set it.
const metadataFlavorHeader = "Metadata-Flavor"

// Info is the GCE view surfaced by gohai: each field from GCE's
// `?recursive=true` response, flattened to match the rest of the
// codebase's single-top-level-struct convention. Resource paths
// (machineType, zone, image, network) are normalized to their short
// forms; everything else is passed through verbatim.
type Info struct {
	// Identity.
	ID          int64    `json:"id"                     doc:"The numeric GCE instance ID."`
	Name        string   `json:"name"                   doc:"The VM instance name."`
	Hostname    string   `json:"hostname"               doc:"The fully qualified internal DNS name."`
	CPUPlatform string   `json:"cpu_platform,omitempty" doc:"The CPU platform, for example Intel Broadwell."`
	Type        string   `json:"type"                   doc:"The short machine type, for example n1-standard-1."`
	ImageID     string   `json:"image_id,omitempty"     doc:"The short image name, for example debian-12."`
	Description string   `json:"description,omitempty"  doc:"The free-form description of the instance."`
	Tags        []string `json:"tags,omitempty"         doc:"The GCE instance tags. These are firewall-rule targets, not labels."`

	// Scheduling.
	Preemptible       bool   `json:"preemptible"                   doc:"true when the VM is preemptible or spot."`
	AutomaticRestart  string `json:"automatic_restart,omitempty"   doc:"'TRUE' or 'FALSE'. The restart policy after a failure."`
	OnHostMaintenance string `json:"on_host_maintenance,omitempty" doc:"MIGRATE or TERMINATE. What the VM does during host maintenance."`
	MaintenanceEvent  string `json:"maintenance_event,omitempty"   doc:"The current maintenance event, for example NONE or MIGRATE_ON_HOST_MAINTENANCE."`

	// Location.
	Zone   string `json:"zone"   doc:"The GCE zone, for example us-central1-a."`
	Region string `json:"region" doc:"The GCE region, from the zone, for example us-central1."`

	// Project.
	ProjectUID       string `json:"project_uid"        doc:"The GCP project ID."`
	NumericProjectID int64  `json:"numeric_project_id" doc:"The numeric GCP project ID."`

	// Licensing: the raw GCP license IDs attached to the VM.
	Licenses []string `json:"licenses,omitempty" doc:"The GCP license IDs of the VM, for BYOL and compliance records."`

	// Network interfaces.
	NetworkInterfaces []NetworkInterface `json:"network_interfaces,omitempty" doc:"Each network interface of the VM: its IPv4 and IPv6 addresses, its MAC, its network, its gateways and its external access configs."`

	// Attached disks.
	Disks []Disk `json:"disks,omitempty" doc:"Each attached disk: its device name, its type, its mode and its interface."`

	// Service accounts attached to the VM.
	ServiceAccounts []ServiceAccount `json:"service_accounts,omitempty" doc:"Each service account of the VM: its email, its aliases and its scopes."`

	// VirtualClockDriftToken is the opaque drift token from the
	// instance's virtualClock subtree. Present on all modern GCE
	// instances; used by some monitoring tools to detect VM migration.
	VirtualClockDriftToken string `json:"virtual_clock_drift_token,omitempty" doc:"The opaque drift token from instance.virtualClock. Some monitoring tools use it to find VM migration."`

	// RemainingCPUTime is the remaining CPU time in seconds for Spot
	// VMs before preemption. -1 (or absent) on standard instances.
	RemainingCPUTime int64 `json:"remaining_cpu_time,omitempty" doc:"The CPU seconds that remain before Spot VM preemption. Zero on standard instances."`
}

// NetworkInterface is one attached VNIC. All fields GCE reports,
// including advanced networking bits (ipAliases, forwardedIps, mtu).
type NetworkInterface struct {
	IP                string         `json:"ip"`
	MAC               string         `json:"mac"`
	Network           string         `json:"network"`
	Subnetmask        string         `json:"subnetmask,omitempty"`
	Gateway           string         `json:"gateway,omitempty"`
	DNSServers        []string       `json:"dns_servers,omitempty"`
	IPAliases         []string       `json:"ip_aliases,omitempty"`
	ForwardedIPs      []string       `json:"forwarded_ips,omitempty"`
	TargetInstanceIPs []string       `json:"target_instance_ips,omitempty"`
	MTU               int            `json:"mtu,omitempty"`
	AccessConfigs     []AccessConfig `json:"access_configs,omitempty"`
	// IPv6 is the primary internal IPv6 address of the interface, and
	// IPv6s are all its IPv6 addresses.
	IPv6  string   `json:"ipv6,omitempty"`
	IPv6s []string `json:"ipv6s,omitempty"`
	// GatewayIPv6 is the IPv6 gateway of the interface.
	GatewayIPv6 string `json:"gateway_ipv6,omitempty"`
	// ForwardedIPv6s are the IPv6 addresses that GCE forwards to the
	// interface.
	ForwardedIPv6s []string `json:"forwarded_ipv6s,omitempty"`
	// PhysicalNICID is the ID of the physical NIC of the interface, for
	// example 0.
	PhysicalNICID string `json:"physical_nic_id,omitempty"`
}

// AccessConfig is one external-access config on a VNIC: the public
// IP and NAT type. A typical VM has zero or one; ILB-fronted VMs and
// multi-NIC configs can have several.
type AccessConfig struct {
	ExternalIP string `json:"external_ip"`
	Type       string `json:"type,omitempty"`
}

// Disk is one attached disk, with the encryption and bus-interface
// fields that matter to compliance / performance auditing.
type Disk struct {
	DeviceName string `json:"device_name"`
	Type       string `json:"type"`
	Mode       string `json:"mode"`
	Index      int    `json:"index"`
	Interface  string `json:"interface,omitempty"` // "SCSI" / "NVME"
	Encrypted  bool   `json:"encrypted,omitempty"`
}

// ServiceAccount is one attached GCP service account. Key is the
// map key GCE uses (usually "default" or the SA email); Email is the
// underlying identity; Aliases and Scopes cover OAuth details for IAM
// auditing.
type ServiceAccount struct {
	Key     string   `json:"key"`
	Email   string   `json:"email"`
	Aliases []string `json:"aliases,omitempty"`
	Scopes  []string `json:"scopes,omitempty"`
}

// rawResponse is the shape of GCE's `?recursive=true` JSON, unmarshalled
// verbatim so we can transform it into our curated Info.
type rawResponse struct {
	Instance rawInstance `json:"instance"`
	Project  rawProject  `json:"project"`
}

type rawInstance struct {
	ID                int64                        `json:"id"`
	Name              string                       `json:"name"`
	Hostname          string                       `json:"hostname"`
	Zone              string                       `json:"zone"`
	MachineType       string                       `json:"machineType"`
	CPUPlatform       string                       `json:"cpuPlatform"`
	Image             string                       `json:"image"`
	Tags              []string                     `json:"tags"`
	Disks             []rawDisk                    `json:"disks"`
	NetworkInterfaces []rawNetworkInterface        `json:"networkInterfaces"`
	ServiceAccounts   map[string]rawServiceAccount `json:"serviceAccounts"`
	Scheduling        rawScheduling                `json:"scheduling"`
	Description       string                       `json:"description"`
	Licenses          []rawLicense                 `json:"licenses"`
	MaintenanceEvent  string                       `json:"maintenanceEvent"`
	VirtualClock      *rawVirtualClock             `json:"virtualClock"`
	RemainingCPUTime  int64                        `json:"remainingCpuTime"`
}

type rawVirtualClock struct {
	DriftToken string `json:"driftToken"`
}

type rawDisk struct {
	DeviceName string `json:"deviceName"`
	Index      int    `json:"index"`
	Mode       string `json:"mode"`
	Type       string `json:"type"`
	Interface  string `json:"interface"`
	Encrypted  bool   `json:"encrypted"`
}

type rawNetworkInterface struct {
	IP                string            `json:"ip"`
	MAC               string            `json:"mac"`
	Network           string            `json:"network"`
	Subnetmask        string            `json:"subnetmask"`
	Gateway           string            `json:"gateway"`
	DNSServers        []string          `json:"dnsServers"`
	IPAliases         []string          `json:"ipAliases"`
	ForwardedIPs      []string          `json:"forwardedIps"`
	TargetInstanceIPs []string          `json:"targetInstanceIps"`
	MTU               int               `json:"mtu"`
	AccessConfigs     []rawAccessConfig `json:"accessConfigs"`
	IPv6              string            `json:"ipv6"`
	IPv6s             []string          `json:"ipv6s"`
	GatewayIPv6       string            `json:"gatewayIpv6"`
	ForwardedIPv6s    []string          `json:"forwardedIpv6s"`
	PhysicalNICID     string            `json:"physicalNicId"`
}

type rawAccessConfig struct {
	ExternalIP string `json:"externalIp"`
	Type       string `json:"type"`
}

type rawServiceAccount struct {
	Email   string   `json:"email"`
	Aliases []string `json:"aliases"`
	Scopes  []string `json:"scopes"`
}

type rawScheduling struct {
	Preemptible       string `json:"preemptible"` // "TRUE" / "FALSE"
	AutomaticRestart  string `json:"automaticRestart"`
	OnHostMaintenance string `json:"onHostMaintenance"`
}

type rawLicense struct {
	ID string `json:"id"`
}

type rawProject struct {
	ProjectID        string `json:"projectId"`
	NumericProjectID int64  `json:"numericProjectId"`
}

// metadata fetches the GCE metadata tree via the cloudmetadata helper.
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// Family is the host's family, which wire.Wire sets. Google Cloud has no
	// macOS instances, so with no dmi fact on macOS the collector does not
	// ask the metadata service.
	Family string
}

// Key is the gce collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"gce",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi, because the DMI pre-check lets us skip the
	// metadata-endpoint timeout, metadataTimeout, on non-GCE hosts. Matches
	// Ohai's has_gce_dmi? gate in lib/ohai/plugins/gce.rb.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of gce, over HTTP"),
)

// collect reads the fact of gce on the host of src. It reads the metadata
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
		cloudmetadata.WithHeader(metadataFlavorHeader, "Google"),
		cloudmetadata.WithTimeout(metadataTimeout),
		cloudmetadata.WithTransport(c.HTTP),
	)
}

// Collect gates the metadata fetch on a DMI product_name match.
// Issues one recursive=true GET and unmarshals the body into the
// typed rawResponse for the curated Info. It does not keep the full
// tree, which holds the metadata attributes. Returns (nil, nil)
// when we're not on GCE or when the endpoint is unreachable, so the
// GCE field drops from Facts. A read that fails for another reason,
// such as a body over cloudmetadata.MaxBody, is an error, so the
// facts are not lost with no word.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onGCE(d, c.Family) {
		return nil, ctx.Err()
	}
	body, err := c.client().Get(ctx, "/?recursive=true")
	if err != nil {
		// A transport failure or a non-2xx answer means the host is
		// not on GCE. Any other failure is the error of the read.
		if errors.Is(err, cloudmetadata.ErrNotAvailable) {
			return nil, nil
		}
		return nil, fmt.Errorf("read gce metadata: %w", err)
	}
	var raw rawResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse gce metadata: %w", err)
	}
	return transform(raw), nil
}

// onGCE returns true when the dmi collector's product.name indicates
// Google Compute Engine. With no dmi fact, as when a caller asked for
// this collector alone, only the metadata service can tell, so the
// collector probes it, except on macOS, which has no GCE instances
// (ProbeWithoutDMI). A host whose DMI has no product table, such as
// a container or a host with no /sys/class/dmi, is not GCE, so it is
// not probed.
func onGCE(
	info *dmi.Info,
	fam string,
) bool {
	if info == nil {
		return cloudmetadata.ProbeWithoutDMI(fam)
	}
	if info.Product == nil {
		return false
	}
	return strings.Contains(info.Product.Name, dmiProductName)
}

// transform reshapes GCE's raw response into the curated Info we expose.
// GCE returns full resource paths (projects/.../zones/us-central1-a);
// consumers want the short form (us-central1-a), so we normalize here.
func transform(
	r rawResponse,
) *Info {
	info := &Info{
		ID:                r.Instance.ID,
		Name:              r.Instance.Name,
		Hostname:          r.Instance.Hostname,
		CPUPlatform:       r.Instance.CPUPlatform,
		Type:              lastSegment(r.Instance.MachineType),
		ImageID:           lastSegment(r.Instance.Image),
		Description:       r.Instance.Description,
		Tags:              r.Instance.Tags,
		Preemptible:       strings.EqualFold(r.Instance.Scheduling.Preemptible, "TRUE"),
		AutomaticRestart:  r.Instance.Scheduling.AutomaticRestart,
		OnHostMaintenance: r.Instance.Scheduling.OnHostMaintenance,
		MaintenanceEvent:  r.Instance.MaintenanceEvent,
		Zone:              lastSegment(r.Instance.Zone),
		ProjectUID:        r.Project.ProjectID,
		NumericProjectID:  r.Project.NumericProjectID,
		RemainingCPUTime:  r.Instance.RemainingCPUTime,
	}
	if r.Instance.VirtualClock != nil {
		info.VirtualClockDriftToken = r.Instance.VirtualClock.DriftToken
	}
	info.Region = zoneToRegion(info.Zone)

	for _, lic := range r.Instance.Licenses {
		info.Licenses = append(info.Licenses, lic.ID)
	}

	for _, d := range r.Instance.Disks {
		info.Disks = append(info.Disks, Disk{
			DeviceName: d.DeviceName,
			Type:       d.Type,
			Mode:       d.Mode,
			Index:      d.Index,
			Interface:  d.Interface,
			Encrypted:  d.Encrypted,
		})
	}
	for _, n := range r.Instance.NetworkInterfaces {
		iface := NetworkInterface{
			IP:                n.IP,
			MAC:               n.MAC,
			Network:           lastSegment(n.Network),
			Subnetmask:        n.Subnetmask,
			Gateway:           n.Gateway,
			DNSServers:        n.DNSServers,
			IPAliases:         n.IPAliases,
			ForwardedIPs:      n.ForwardedIPs,
			TargetInstanceIPs: n.TargetInstanceIPs,
			MTU:               n.MTU,
			IPv6:              n.IPv6,
			IPv6s:             n.IPv6s,
			GatewayIPv6:       n.GatewayIPv6,
			ForwardedIPv6s:    n.ForwardedIPv6s,
			PhysicalNICID:     n.PhysicalNICID,
		}
		for _, ac := range n.AccessConfigs {
			iface.AccessConfigs = append(iface.AccessConfigs, AccessConfig(ac))
		}
		info.NetworkInterfaces = append(info.NetworkInterfaces, iface)
	}
	// The service accounts are a map in the response. Sort them by key,
	// so the facts are the same on each run.
	keys := make([]string, 0, len(r.Instance.ServiceAccounts))
	for key := range r.Instance.ServiceAccounts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		sa := r.Instance.ServiceAccounts[key]
		info.ServiceAccounts = append(info.ServiceAccounts, ServiceAccount{
			Key:     key,
			Email:   sa.Email,
			Aliases: sa.Aliases,
			Scopes:  sa.Scopes,
		})
	}
	return info
}

// lastSegment returns the piece after the final "/". GCE metadata
// reports machineType / zone / image / network as full resource paths
// (projects/X/zones/us-central1-a) but consumers want short names.
func lastSegment(
	s string,
) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// zoneToRegion strips the trailing "-<letter>" from a GCE zone to
// produce its region. "us-central1-a" → "us-central1". Empty in,
// empty out, because the collector returns empty for missing data.
func zoneToRegion(
	zone string,
) string {
	if i := strings.LastIndex(zone, "-"); i >= 0 {
		return zone[:i]
	}
	return zone
}
