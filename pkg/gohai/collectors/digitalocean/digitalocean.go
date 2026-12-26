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

// Package digitalocean collects DigitalOcean droplet metadata from
// the link-local metadata server at http://169.254.169.254/metadata/v1.json.
// The collector returns nil with no error when the endpoint is not
// reachable. That is the signal that the host is not a droplet.
package digitalocean

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// ProviderName is the canonical cloud identifier this collector
// populates. Consumers switching on Facts.Cloud().Name match against
// gohai.CloudDigitalOcean, which re-exports this constant.
const ProviderName = "digital_ocean"

// metadataBaseURL is DigitalOcean's link-local metadata endpoint.
const metadataBaseURL = "http://169.254.169.254"

// metadataPath returns the entire droplet metadata as one JSON blob.
const metadataPath = "/metadata/v1.json"

// metadataTimeout matches Ohai's 6s read timeout in mixin/do_metadata.rb.
const metadataTimeout = 6 * time.Second

// dmiVendorSignature is the exact string DigitalOcean writes to
// /sys/class/dmi/id/bios_vendor. Matches Ohai's has_do_dmi? check.
const dmiVendorSignature = "DigitalOcean"

// Info is the DigitalOcean view: each field DO exposes via
// /metadata/v1.json except `vendor_data`, which is dropped because
// it commonly contains cloud-init user scripts with credentials
// (matches Ohai's explicit drop).
type Info struct {
	ID               int64    `json:"id"                           doc:"The numeric ID of the DigitalOcean droplet."`
	Hostname         string   `json:"hostname,omitempty"           doc:"The droplet hostname."`
	Region           string   `json:"region,omitempty"             doc:"The DigitalOcean region, for example nyc3."`
	PublicKeys       []string `json:"public_keys,omitempty"        doc:"The SSH public keys of the droplet."`
	Tags             []string `json:"tags,omitempty"               doc:"The tags that the user defined."`
	Features         []string `json:"features,omitempty"           doc:"The DO feature flags that are enabled on this droplet."`
	FloatingIP       string   `json:"floating_ip,omitempty"        doc:"The floating IPv4 of the droplet, if it has one."`
	FloatingIPActive bool     `json:"floating_ip_active,omitempty" doc:"True when the floating IP of the droplet is active."`
	ReservedIP       string   `json:"reserved_ip,omitempty"        doc:"The newer DO replacement for floating_ip (IPv4)."` // DO's newer replacement for floating_ip
	ReservedIPActive bool     `json:"reserved_ip_active,omitempty" doc:"True when the reserved IP of the droplet is active."`
	IPv4NS           []string `json:"ipv4_nameservers,omitempty"   doc:"The DNS resolvers."`

	Interfaces []Interface `json:"interfaces,omitempty" doc:"The public and private interfaces of the Droplet: the MAC, the type, and the IPv4 and IPv6 addresses of each."`
}

// Interface is one attached network interface. Scope is "public" or
// "private", in DO's two-interface model (public NAT'd + private VLAN).
type Interface struct {
	Scope    string `json:"scope"`
	MAC      string `json:"mac"`
	Type     string `json:"type,omitempty"`
	IPv4     string `json:"ipv4,omitempty"`
	IPv4Mask string `json:"ipv4_netmask,omitempty"`
	IPv4GW   string `json:"ipv4_gateway,omitempty"`
	IPv6     string `json:"ipv6,omitempty"`
	IPv6Mask int    `json:"ipv6_cidr,omitempty"`
	IPv6GW   string `json:"ipv6_gateway,omitempty"`
	Anchor   string `json:"anchor_ipv4,omitempty"`
	// AnchorMask and AnchorGW are the netmask and the gateway of the
	// anchor IPv4 address.
	AnchorMask string `json:"anchor_ipv4_netmask,omitempty"`
	AnchorGW   string `json:"anchor_ipv4_gateway,omitempty"`
}

// raw mirrors DO's JSON shape; we reshape into Info for flat access.
type raw struct {
	DropletID  int64    `json:"droplet_id"`
	Hostname   string   `json:"hostname"`
	Region     string   `json:"region"`
	PublicKeys []string `json:"public_keys"`
	Tags       []string `json:"tags"`
	// Features is each feature of the Droplet, such as dhcp_enabled, and
	// whether it is on. The documented v1.json gives an object.
	Features   map[string]bool `json:"features"`
	FloatingIP *struct {
		IPv4 *struct {
			IPAddress string `json:"ip_address"`
			Active    bool   `json:"active"`
		} `json:"ipv4"`
	} `json:"floating_ip"`
	ReservedIP *struct {
		IPv4 *struct {
			IPAddress string `json:"ip_address"`
			Active    bool   `json:"active"`
		} `json:"ipv4"`
	} `json:"reserved_ip"`
	DNS *struct {
		Nameservers []string `json:"nameservers"`
	} `json:"dns"`
	Interfaces map[string][]rawIface `json:"interfaces"`
}

type rawIface struct {
	MAC        string        `json:"mac"`
	Type       string        `json:"type"`
	IPv4       *rawIfaceIPv4 `json:"ipv4"`
	IPv6       *rawIfaceIPv6 `json:"ipv6"`
	AnchorIPv4 *rawIfaceIPv4 `json:"anchor_ipv4"`
}

type rawIfaceIPv4 struct {
	IPAddress string `json:"ip_address"`
	Netmask   string `json:"netmask"`
	Gateway   string `json:"gateway"`
}

type rawIfaceIPv6 struct {
	IPAddress string `json:"ip_address"`
	CIDR      int    `json:"cidr"`
	Gateway   string `json:"gateway"`
}

// metadata fetches DO's single-JSON metadata response.
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// Family is the host's family, which wire.Wire sets. DigitalOcean has no
	// macOS instances, so with no dmi fact on macOS the collector does not
	// ask the metadata service.
	Family string
}

// Key is the digital_ocean collector. A collector that depends on it reads
// its fact with Key.From(prior).
var Key = collector.New(
	"digital_ocean",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi for the bios_vendor pre-check. Matches Ohai's
	// has_do_dmi? gate.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of digital_ocean, over HTTP"),
)

// collect reads the fact of digitalocean on the host of src. It reads the
// metadata service through src.HTTP, so a fake host can answer it. A zero
// src.HTTP is the shared transport.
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
		cloudmetadata.WithTimeout(metadataTimeout),
		cloudmetadata.WithTransport(c.HTTP),
	)
}

// Collect gates the metadata fetch on a DMI bios_vendor match for
// "DigitalOcean". Returns (nil, nil) when the signature is missing
// or the endpoint is unreachable.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onDigitalOcean(d, c.Family) {
		return nil, ctx.Err()
	}
	var r raw
	if err := c.client().GetJSON(ctx, metadataPath, &r); err != nil {
		if errors.Is(err, cloudmetadata.ErrNotAvailable) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("read digitalocean metadata: %w", err)
	}
	return transform(r), nil
}

// onDigitalOcean checks the dmi collector's bios.vendor field for
// "DigitalOcean". With no dmi fact it tries the HTTP call, because the
// endpoint probe itself is a valid detection fallback, except on macOS.
func onDigitalOcean(
	info *dmi.Info,
	fam string,
) bool {
	// With no dmi fact, as when a caller asked for this collector alone,
	// only the metadata service can tell, except on macOS, which has no
	// DigitalOcean instances (ProbeWithoutDMI). A host whose DMI has no
	// BIOS table, such as a container or a host with no
	// /sys/class/dmi, is not this cloud, so it is not probed.
	if info == nil {
		return cloudmetadata.ProbeWithoutDMI(fam)
	}
	if info.BIOS == nil {
		return false
	}
	return info.BIOS.Manufacturer == dmiVendorSignature
}

// transform reshapes the raw response. Flattens the nested
// floating_ip, dns, and interfaces objects into flat Info fields,
// preserving all upstream data except vendor_data (dropped for
// security; matches Ohai's explicit removal).
func transform(
	r raw,
) *Info {
	info := &Info{
		ID:         r.DropletID,
		Hostname:   r.Hostname,
		Region:     r.Region,
		PublicKeys: r.PublicKeys,
		Tags:       r.Tags,
	}
	for name, on := range r.Features {
		if on {
			info.Features = append(info.Features, name)
		}
	}
	slices.Sort(info.Features)
	if r.FloatingIP != nil && r.FloatingIP.IPv4 != nil {
		info.FloatingIP = r.FloatingIP.IPv4.IPAddress
		info.FloatingIPActive = r.FloatingIP.IPv4.Active
	}
	if r.ReservedIP != nil && r.ReservedIP.IPv4 != nil {
		info.ReservedIP = r.ReservedIP.IPv4.IPAddress
		info.ReservedIPActive = r.ReservedIP.IPv4.Active
	}
	if r.DNS != nil {
		info.IPv4NS = r.DNS.Nameservers
	}
	// Emit interfaces in deterministic order: public first (matches
	// Ohai's convention), then private.
	for _, scope := range []string{"public", "private"} {
		for _, ri := range r.Interfaces[scope] {
			iface := Interface{
				Scope: scope,
				MAC:   ri.MAC,
				Type:  ri.Type,
			}
			if ri.IPv4 != nil {
				iface.IPv4 = ri.IPv4.IPAddress
				iface.IPv4Mask = ri.IPv4.Netmask
				iface.IPv4GW = ri.IPv4.Gateway
			}
			if ri.IPv6 != nil {
				iface.IPv6 = ri.IPv6.IPAddress
				iface.IPv6Mask = ri.IPv6.CIDR
				iface.IPv6GW = ri.IPv6.Gateway
			}
			if ri.AnchorIPv4 != nil {
				iface.Anchor = ri.AnchorIPv4.IPAddress
				iface.AnchorMask = ri.AnchorIPv4.Netmask
				iface.AnchorGW = ri.AnchorIPv4.Gateway
			}
			info.Interfaces = append(info.Interfaces, iface)
		}
	}
	return info
}
