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

// Package alibaba collects Alibaba Cloud ECS instance metadata from
// the link-local metadata server at http://100.100.100.200/. Walks
// the metadata tree recursively (matches Ohai's
// Ohai::Mixin::AlibabaMetadata#fetch_metadata) so new fields Alibaba
// adds are surfaced without code changes. Returns nil with no error
// when the endpoint is not reachable.
package alibaba

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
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
// gohai.CloudAlibaba, which re-exports this constant.
const ProviderName = "alibaba"

// metadataBaseURL is Alibaba's unusual metadata address. It is not the
// standard 169.254.169.254 link-local. Matches Ohai's
// Ohai::Mixin::AlibabaMetadata::ALIBABA_METADATA_ADDR constant.
const metadataBaseURL = "http://100.100.100.200/2016-01-01"

// metadataTimeout matches Ohai's 6s read + keep-alive timeout in
// mixin/alibaba_metadata.rb.
const metadataTimeout = 6 * time.Second

// WalkTimeout is the longest that one collection runs, over all of its
// requests. metadataTimeout bounds one request; without this, a server
// that answers the first listing and then hangs would hold the walk for
// up to maxWalkRequests times metadataTimeout, about 25 minutes.
const WalkTimeout = 30 * time.Second

// walkTimeout is the walk timeout of a collection: WalkTimeout, which a
// test makes shorter to end a walk that does not finish.
var walkTimeout = WalkTimeout

// dmiVendorSignature is the substring Alibaba writes to
// /sys/class/dmi/id/sys_vendor. Matches Ohai's has_ali_dmi?.
const dmiVendorSignature = "Alibaba"

// Info is the Alibaba ECS view. Every field the IMDS exposes under
// /meta-data/ is surfaced as a typed member. Of ram/security-credentials,
// only the role's name is read, from its listing; user-data is not kept.
type Info struct {
	// Identity.
	ID            string `json:"id"                       doc:"The ECS instance ID."`
	Name          string `json:"name,omitempty"           doc:"The instance display name."`
	Type          string `json:"type,omitempty"           doc:"The ECS instance type, for example ecs.g6.large."`
	Hostname      string `json:"hostname,omitempty"       doc:"The hostname."`
	ImageID       string `json:"image_id,omitempty"       doc:"The source image ID."`
	SerialNumber  string `json:"serial_number,omitempty"  doc:"The instance serial."`
	NetworkType   string `json:"network_type,omitempty"   doc:"vpc or classic."`
	AccountUID    string `json:"account_uid,omitempty"    doc:"The Alibaba Cloud account that owns the instance."`
	SourceAddress string `json:"source_address,omitempty" doc:"The URL of the package-manager mirror that Alibaba gives for the region."`

	// Location.
	Region string `json:"region,omitempty" doc:"The region, for example cn-hangzhou."`
	Zone   string `json:"zone,omitempty"   doc:"The availability zone, for example cn-hangzhou-b."`

	// Virtualization layer (meta-data/instance/).
	VirtualizationSolution        string `json:"virtualization_solution,omitempty"         doc:"The hypervisor family, for example ECS Virt."`
	VirtualizationSolutionVersion string `json:"virtualization_solution_version,omitempty" doc:"The build version of the hypervisor."`

	// Spot lifecycle.
	SpotTerminationTime string `json:"spot_termination_time,omitempty" doc:"The ISO-8601 warning time for spot termination. Only spot instances have it."`

	// Network: the primary ENI, flattened onto the top level.
	MAC          string   `json:"mac,omitempty"                doc:"The MAC of the primary interface."`
	PrivateIPv4  string   `json:"private_ipv4,omitempty"       doc:"The primary private IPv4."`
	PublicIPv4   string   `json:"public_ipv4,omitempty"        doc:"The public IPv4 (public-ipv4), else the EIP (eipv4)."`
	VPCID        string   `json:"vpc_id,omitempty"             doc:"The VPC ID."`
	VPCCIDRBlock string   `json:"vpc_cidr_block,omitempty"     doc:"The VPC CIDR."`
	VSwitchID    string   `json:"vswitch_id,omitempty"         doc:"The vSwitch ID (VPC subnet)."`
	VSwitchCIDR  string   `json:"vswitch_cidr_block,omitempty" doc:"The vSwitch CIDR."`
	Nameservers  []string `json:"dns_nameservers,omitempty"    doc:"The configured DNS resolvers."`
	NTPServers   []string `json:"ntp_servers,omitempty"        doc:"The configured NTP servers."`

	// All ENIs (including the primary) keyed by MAC.
	NetworkInterfaces map[string]NetworkInterface `json:"network_interfaces,omitempty" doc:"Each elastic network interface (ENI), with its MAC as the key: its ID, its IP addresses, its gateway, its VPC and its vSwitch."`

	// Bandwidth caps (Mbps, when present).
	MaxBandwidthIngress int64 `json:"max_bandwidth_ingress,omitempty" doc:"The maximum ingress bandwidth (bytes/sec)."`
	MaxBandwidthEgress  int64 `json:"max_bandwidth_egress,omitempty"  doc:"The maximum egress bandwidth (bytes/sec)."`

	// Limits of the instance type (meta-data/instance/instance-type-spec/).
	MaxConnections      int64 `json:"max_connections,omitempty"        doc:"The maximum number of connections that the instance type permits."`
	MaxPacketsPerSecond int64 `json:"max_packets_per_second,omitempty" doc:"The maximum packet forwarding rate of the instance type, in packets per second."`

	// IAM.
	RAMRoleName string `json:"ram_role_name,omitempty" doc:"The name of the attached RAM role."`

	// Attached disks keyed by serial number.
	Disks map[string]Disk `json:"disks,omitempty" doc:"The ID and the name of each attached disk, with its serial number as the key."`

	// Marketplace info (only on Marketplace-sourced images).
	Marketplace *Marketplace `json:"marketplace,omitempty" doc:"The billing data of a Marketplace image. Only Marketplace images have it."`

	// User-defined instance tags.
	Tags map[string]string `json:"tags,omitempty" doc:"The instance tags that the user defined."`

	// SSH public keys of the key pairs, one per child of public-keys/.
	PublicKeys []string `json:"public_keys,omitempty" doc:"The public keys in OpenSSH format of the key pairs of the instance, in the order of the key pair IDs."`
}

// NetworkInterface is one ENI attached to the instance.
type NetworkInterface struct {
	NetworkInterfaceID   string   `json:"network_interface_id,omitempty"`
	PrimaryIPAddress     string   `json:"primary_ip_address,omitempty"`
	PrivateIPv4s         []string `json:"private_ipv4s,omitempty"`
	IPv4Prefixes         []string `json:"ipv4_prefixes,omitempty"`
	Netmask              string   `json:"netmask,omitempty"`
	Gateway              string   `json:"gateway,omitempty"`
	VPCID                string   `json:"vpc_id,omitempty"`
	VPCCIDRBlock         string   `json:"vpc_cidr_block,omitempty"`
	VPCIPv6CIDRBlocks    []string `json:"vpc_ipv6_cidr_blocks,omitempty"`
	VSwitchID            string   `json:"vswitch_id,omitempty"`
	VSwitchCIDRBlock     string   `json:"vswitch_cidr_block,omitempty"`
	VSwitchIPv6CIDRBlock string   `json:"vswitch_ipv6_cidr_block,omitempty"`
	IPv6s                []string `json:"ipv6s,omitempty"`
	IPv6Prefixes         []string `json:"ipv6_prefixes,omitempty"`
	IPv6Gateway          string   `json:"ipv6_gateway,omitempty"`
	// IPv4Associations is the private IPv4 address of each elastic IPv4
	// address of the ENI, with the elastic address as the key.
	IPv4Associations map[string]string `json:"ipv4_associations,omitempty"`
}

// Disk is one attached disk keyed by its serial number.
type Disk struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// Marketplace describes billing metadata Alibaba surfaces on
// Marketplace-sourced images.
type Marketplace struct {
	ProductCode string `json:"product_code,omitempty"`
	ChargeType  string `json:"charge_type,omitempty"`
}

// metadata fetches Alibaba's metadata tree via a recursive walk.
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// Family is the host's family, which wire.Wire sets. Alibaba Cloud has no
	// macOS instances, so with no dmi fact on macOS the collector does not
	// ask the metadata service.
	Family string
}

// Key is the alibaba collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"alibaba",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi, because Alibaba writes "Alibaba Cloud" as sys_vendor.
	// Matches Ohai's has_ali_dmi? check.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of alibaba, over HTTP"),
)

// collect reads the fact of alibaba on the host of src. It reads the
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

// Collect gates the fetch on a DMI sys_vendor match, then walks the
// metadata tree recursively (matches Ohai's fetch_metadata). First-
// call failure returns (nil, nil); subsequent path failures are
// tolerated. `/user-data` is excluded from the walk to avoid
// surfacing cloud-init scripts that may contain credentials.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onAlibaba(d, c.Family) {
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, walkTimeout)
	defer cancel()
	tree, err := (&walker{client: c.client()}).walk(ctx, "", 0)
	if errors.Is(err, cloudmetadata.ErrNotAvailable) {
		// The first probe got no answer, so this is not Alibaba (or the
		// endpoint is down).
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return transform(tree), nil
}

// onAlibaba checks the dmi collector's sys_vendor (exposed as
// Product.VendorName, from /sys/class/dmi/id/sys_vendor)
// for the "Alibaba" substring. Fails open when dmi wasn't run.
func onAlibaba(
	info *dmi.Info,
	fam string,
) bool {
	// With no dmi fact, as when a caller asked for this collector alone,
	// only the metadata service can tell, except on macOS, which has no
	// Alibaba instances (ProbeWithoutDMI). A host whose DMI has no
	// product table, such as a container or a host with no
	// /sys/class/dmi, is not this cloud, so it is not probed.
	if info == nil {
		return cloudmetadata.ProbeWithoutDMI(fam)
	}
	if info.Product == nil {
		return false
	}
	return strings.Contains(info.Product.VendorName, dmiVendorSignature)
}

// securityCredentialsPath is the directory of the instance role's
// access key, secret and token. The walk reads only its listing, which
// names the role, and never a path below it.
const securityCredentialsPath = "meta-data/ram/security-credentials"

// dataDirs are the directories whose entries are data, not names of the
// documented structure: a disk serial, a MAC, a key pair ID and a tag key.
// The walk keeps such an entry as its key, so the tag key cost-center stays
// cost-center.
var dataDirs = []string{
	"meta-data/disks/",
	"meta-data/network/interfaces/macs/",
	"meta-data/public-keys/",
	tagsDir,
}

// tagsDir is the directory of the tags of the instance.
const tagsDir = "meta-data/tags/instance/"

// errWalkLimit is the error of a read after maxWalkRequests.
var errWalkLimit = errors.New("alibaba metadata walk: request limit reached")

// maxWalkDepth is the deepest directory level that walk reads. The
// deepest path that transform reads is three levels down.
const maxWalkDepth = 8

// maxWalkRequests is the most requests that one walk sends. A metadata
// tree of an instance has fewer than 100 entries.
const maxWalkRequests = 256

// walker walks the metadata tree, and counts the requests that it
// sends, so a server that lists a directory in itself cannot make the
// walk recurse or send requests without end.
type walker struct {
	client   *cloudmetadata.Client
	requests int
}

// walk issues a GET against path (relative to the Client's baseURL).
// When the response is a newline-separated directory listing, walk
// recurses into each entry. Leaves are parsed as JSON when possible
// and fall back to raw text, as Ohai's has_trailing_slash? +
// parse_json fallback idiom.
//
// The first call uses path "" (the `/2016-01-01/` listing). At that
// level only, Ohai explicitly excludes `/user-data` from the walk.
// walk reads only the listing of ram/security-credentials, which names the
// role, as role_name. It never reads a path below it: each holds the
// role's access key, secret and token.
func (w *walker) walk(
	ctx context.Context,
	path string,
	depth int,
) (map[string]any, error) {
	listing, err := w.get(ctx, "/"+path)
	if err != nil {
		return nil, err
	}
	result := make(map[string]any)
	for _, line := range strings.Split(string(listing), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// A tag key can hold + = , @, which SafeName refuses and which do
		// not change the path of a request.
		safe := cloudmetadata.SafeName
		if path == tagsDir {
			safe = cloudmetadata.SafeTagName
		}
		if !safe(line) {
			continue
		}
		// Replicate Ohai's root-level "/user-data" skip.
		if path == "" && strings.TrimRight(line, "/") == "user-data" {
			continue
		}
		child := fmt.Sprintf("%s%s", path, line)
		if strings.TrimRight(child, "/") == securityCredentialsPath {
			names, err := w.get(ctx, "/"+securityCredentialsPath+"/")
			if err != nil && !errors.Is(err, cloudmetadata.ErrNotAvailable) {
				return nil, err
			}
			role, _, _ := strings.Cut(strings.TrimSpace(string(names)), "\n")
			if role = strings.TrimRight(role, "/"); cloudmetadata.SafeName(role) {
				result["role_name"] = role
			}
			continue
		}
		key := sanitizeKey(line)
		if slices.Contains(dataDirs, path) {
			key = strings.TrimSuffix(line, "/")
		}
		if strings.HasSuffix(line, "/") {
			if depth >= maxWalkDepth {
				continue
			}
			sub, err := w.walk(ctx, child, depth+1)
			if errors.Is(err, cloudmetadata.ErrNotAvailable) {
				continue
			}
			if err != nil {
				return nil, err
			}
			result[key] = sub
		} else {
			leaf, err := w.get(ctx, "/"+child)
			if errors.Is(err, cloudmetadata.ErrNotAvailable) {
				continue
			}
			if err != nil {
				return nil, err
			}
			// A leaf is kept as its text. Decoding it as JSON would turn a
			// numeric leaf, such as owner-account-id, into a float64 that
			// strVal drops and that loses digits above 2^53.
			result[key] = strings.TrimSpace(string(leaf))
		}
	}
	return result, nil
}

// get reads path, unless the walk has sent maxWalkRequests requests.
func (w *walker) get(
	ctx context.Context,
	path string,
) ([]byte, error) {
	if w.requests >= maxWalkRequests {
		return nil, errWalkLimit
	}
	w.requests++
	body, err := w.client.Get(ctx, path)
	if err != nil && !errors.Is(err, cloudmetadata.ErrNotAvailable) {
		return nil, fmt.Errorf("read alibaba metadata %s: %w", path, err)
	}

	return body, err
}

// sanitizeKey mirrors Ohai's sanitize_key + trailing-underscore strip.
// Dashes and slashes become underscores; trailing `_` is removed. The walk
// does not sanitize an entry of a data directory (dataDirs).
func sanitizeKey(
	k string,
) string {
	k = strings.NewReplacer("-", "_", "/", "_").Replace(k)
	return strings.TrimRight(k, "_")
}

// transform extracts the canonical typed fields from the walked tree.
// Every IMDS field surfaces as a typed member; credential-bearing
// paths are never included.
func transform(
	tree map[string]any,
) *Info {
	info := &Info{}
	md, _ := tree["meta_data"].(map[string]any)
	if md == nil {
		return info
	}
	info.ID = strVal(md, "instance_id")
	info.Hostname = strVal(md, "hostname")
	info.Region = strVal(md, "region_id")
	info.Zone = strVal(md, "zone_id")
	info.ImageID = strVal(md, "image_id")
	info.SerialNumber = strVal(md, "serial_number")
	info.NetworkType = strVal(md, "network_type")
	info.AccountUID = strVal(md, "owner_account_id")
	info.SourceAddress = strVal(md, "source_address")
	info.MAC = strVal(md, "mac")
	info.PrivateIPv4 = strVal(md, "private_ipv4")
	// public-ipv4 is the public address; an instance with an EIP has it as
	// eipv4.
	info.PublicIPv4 = cmp.Or(strVal(md, "public_ipv4"), strVal(md, "eipv4"))
	info.VPCID = strVal(md, "vpc_id")
	info.VPCCIDRBlock = strVal(md, "vpc_cidr_block")
	info.VSwitchID = strVal(md, "vswitch_id")
	info.VSwitchCIDR = strVal(md, "vswitch_cidr_block")

	if inst, ok := md["instance"].(map[string]any); ok {
		info.Type = strVal(inst, "instance_type")
		info.Name = strVal(inst, "instance_name")
		info.MaxBandwidthIngress = intVal(inst, "max_netbw_ingress")
		info.MaxBandwidthEgress = intVal(inst, "max_netbw_egress")
		info.VirtualizationSolution = strVal(inst, "virtualization_solution")
		info.VirtualizationSolutionVersion = strVal(inst, "virtualization_solution_version")
		if spot, ok := inst["spot"].(map[string]any); ok {
			info.SpotTerminationTime = strVal(spot, "termination_time")
		}
		if spec, ok := inst["instance_type_spec"].(map[string]any); ok {
			info.MaxConnections = intVal(spec, "max_connections")
			info.MaxPacketsPerSecond = intVal(spec, "max_netpps")
		}
	}
	if dns, ok := md["dns_conf"].(map[string]any); ok {
		info.Nameservers = splitSpace(strVal(dns, "nameservers"))
	}
	if ntp, ok := md["ntp_conf"].(map[string]any); ok {
		info.NTPServers = splitSpace(strVal(ntp, "ntp_servers"))
	}
	if ram, ok := md["ram"].(map[string]any); ok {
		info.RAMRoleName = strVal(ram, "role_name")
	}
	if img, ok := md["image"].(map[string]any); ok {
		if mp, ok := img["market_place"].(map[string]any); ok {
			m := &Marketplace{
				ProductCode: strVal(mp, "product_code"),
				ChargeType:  strVal(mp, "charge_type"),
			}
			if m.ProductCode != "" || m.ChargeType != "" {
				info.Marketplace = m
			}
		}
	}
	if tags, ok := md["tags"].(map[string]any); ok {
		if inst, ok := tags["instance"].(map[string]any); ok {
			info.Tags = strMap(inst)
		}
	}
	if keys, ok := md["public_keys"].(map[string]any); ok {
		for _, id := range slices.Sorted(maps.Keys(keys)) {
			pair, _ := keys[id].(map[string]any)
			if key := strVal(pair, "openssh_key"); key != "" {
				info.PublicKeys = append(info.PublicKeys, key)
			}
		}
	}
	if disks, ok := md["disks"].(map[string]any); ok {
		out := make(map[string]Disk, len(disks))
		for serial, v := range disks {
			d, ok := v.(map[string]any)
			if !ok {
				continue
			}
			out[serial] = Disk{
				ID:   strVal(d, "id"),
				Name: strVal(d, "name"),
			}
		}
		if len(out) > 0 {
			info.Disks = out
		}
	}
	if net, ok := md["network"].(map[string]any); ok {
		if interfaces, ok := net["interfaces"].(map[string]any); ok {
			if macs, ok := interfaces["macs"].(map[string]any); ok {
				out := make(map[string]NetworkInterface, len(macs))
				for mac, v := range macs {
					e, ok := v.(map[string]any)
					if !ok {
						continue
					}
					assoc, _ := e["ipv4_associations"].(map[string]any)
					out[mac] = NetworkInterface{
						NetworkInterfaceID:   strVal(e, "network_interface_id"),
						PrimaryIPAddress:     strVal(e, "primary_ip_address"),
						PrivateIPv4s:         splitCommaOrSpace(strVal(e, "private_ipv4s")),
						IPv4Prefixes:         splitCommaOrSpace(strVal(e, "ipv4_prefixes")),
						Netmask:              strVal(e, "netmask"),
						Gateway:              strVal(e, "gateway"),
						VPCID:                strVal(e, "vpc_id"),
						VPCCIDRBlock:         strVal(e, "vpc_cidr_block"),
						VPCIPv6CIDRBlocks:    splitCommaOrSpace(strVal(e, "vpc_ipv6_cidr_blocks")),
						VSwitchID:            strVal(e, "vswitch_id"),
						VSwitchCIDRBlock:     strVal(e, "vswitch_cidr_block"),
						VSwitchIPv6CIDRBlock: strVal(e, "vswitch_ipv6_cidr_block"),
						IPv6s:                splitCommaOrSpace(strVal(e, "ipv6s")),
						IPv6Prefixes:         splitCommaOrSpace(strVal(e, "ipv6_prefixes")),
						IPv6Gateway:          strVal(e, "ipv6_gateway"),
						IPv4Associations:     strMap(assoc),
					}
				}
				if len(out) > 0 {
					info.NetworkInterfaces = out
				}
			}
		}
	}
	return info
}

// splitCommaOrSpace handles Alibaba's mixed list encoding: some
// fields use comma separation, others use whitespace. Both collapse
// to the same []string.
func splitCommaOrSpace(
	s string,
) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// Commas first; if none, whitespace.
	if strings.Contains(s, ",") {
		out := make([]string, 0)
		for _, part := range strings.Split(s, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return strings.Fields(s)
}

// strVal returns the string value at key, or empty when absent / wrong type.
func strVal(
	m map[string]any,
	key string,
) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// strMap returns the text leaves of m. It returns nil when m has none, so
// Info's `omitempty` suppresses the field.
func strMap(
	m map[string]any,
) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// intVal returns the integer value of the leaf at key. A leaf that is
// absent, is not text, or does not parse as an integer returns 0.
func intVal(
	m map[string]any,
	key string,
) int64 {
	v, err := strconv.ParseInt(strVal(m, key), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// splitSpace splits whitespace-separated entries. Empty / whitespace-
// only input returns nil so Info's `omitempty` suppresses the field.
func splitSpace(
	s string,
) []string {
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return nil
	}
	return parts
}
