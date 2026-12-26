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

// Package openstack collects OpenStack (Nova) instance metadata from
// the link-local metadata server at http://169.254.169.254/. OpenStack
// intentionally emits an EC2-compatible metadata service so the HTTP
// shape matches ec2's. Returns nil with no error when the endpoint
// isn't reachable or the DMI signature isn't OpenStack.
package openstack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// ProviderName is the canonical cloud identifier this collector
// populates. Consumers switching on Facts.Cloud().Name match against
// gohai.CloudOpenStack, which re-exports this constant.
const ProviderName = "openstack"

// metadataBaseURL is the standard IMDS endpoint, because OpenStack mirrors
// EC2's. We root at the host so the collector can reach both the
// EC2-mirror tree under /latest/meta-data/ and Nova's enriched
// document under /openstack/latest/meta_data.json.
const metadataBaseURL = "http://169.254.169.254"

// dmiProductSignature is the substring OpenStack writes to
// /sys/class/dmi/id/product_name. Ohai gates on the virtualization
// plugin's openstack flag, which itself looks at DMI. We gate on
// DMI directly for the same effect.
const dmiProductSignature = "OpenStack"

// Provider names emitted in Info.Provider. Matches Ohai's
// openstack_provider return values.
const (
	providerOpenStack = "openstack"
	providerDreamhost = "dreamhost"
)

// passwdPath is the system passwd file used for the dreamhost-vs-openstack
// distinction, read through the collector's FS. Ohai's check is
// `Etc::Passwd.entries.map(&:name).include?("dhc-user")`.
const passwdPath = "/etc/passwd"

// dreamhostUser is the username Dreamhost shipped in their OpenStack
// images pre-2016. Matches Ohai's literal string.
const dreamhostUser = "dhc-user"

// Info is the OpenStack view. Flat shape; identity + network + a
// few OpenStack-specific fields from the richer meta_data.json.
type Info struct {
	// Identity.
	ID             string `json:"id"                        doc:"The instance ID from the EC2-compatible tree."`
	Type           string `json:"type,omitempty"            doc:"The instance flavor, for example m1.small."`
	Hostname       string `json:"hostname,omitempty"        doc:"The hostname."`
	LocalHostname  string `json:"local_hostname,omitempty"  doc:"The internal DNS name."`
	PublicHostname string `json:"public_hostname,omitempty" doc:"The public DNS name."`

	// Placement.
	Zone string `json:"zone,omitempty" doc:"The Nova availability zone."`

	// Network.
	LocalIPv4      string   `json:"local_ipv4,omitempty"      doc:"The primary private IPv4 address."`
	PublicIPv4     string   `json:"public_ipv4,omitempty"     doc:"The primary public IPv4 address."`
	SecurityGroups []string `json:"security_groups,omitempty" doc:"The attached security groups."`

	// Image / boot.
	ImageID         string `json:"image_id,omitempty"          doc:"The AMI ID from the EC2-compatible tree."`
	AMIManifestPath string `json:"ami_manifest_path,omitempty" doc:"The legacy manifest path."`
	KernelID        string `json:"kernel_id,omitempty"         doc:"The boot kernel image."`
	RamdiskID       string `json:"ramdisk_id,omitempty"        doc:"The boot ramdisk image."`
	// BlockDeviceMapping maps the virtual disk names of the
	// EC2-compatible tree, such as ami, to their device, as ec2 has it.
	BlockDeviceMapping map[string]string `json:"block_device_mapping,omitempty" doc:"The virtual disk name to the device, for example ami to vda."`

	// Lifecycle.
	InstanceAction string `json:"instance_action,omitempty" doc:"The pending instance action, for example none."`

	// Reservation.
	ReservationID string `json:"reservation_id,omitempty" doc:"The reservation ID from the EC2-compatible tree."`

	// From the OpenStack-specific meta_data.json (when present).
	Name        string            `json:"name,omitempty"         doc:"The Nova name field."`
	ProjectUID  string            `json:"project_uid,omitempty"  doc:"The Nova project ID."`
	UUID        string            `json:"uuid,omitempty"         doc:"The Nova UUID."`
	LaunchIndex *int              `json:"launch_index,omitempty" doc:"The Nova launch_index. This is the position of the instance in a launch request for many instances."`
	PublicKeys  map[string]string `json:"public_keys,omitempty"  doc:"A map of the SSH keys, from name to key."`
	// PublicKeyTypes is the type of each key of keys in meta_data.json,
	// with the same names as PublicKeys.
	PublicKeyTypes map[string]string `json:"public_key_types,omitempty" doc:"A map of the type of each public key, from name to type: ssh or x509."`

	// Devices is the attached-block-device list from meta_data.json.
	// Each entry's shape varies by volume type (ephemeral/cinder
	// attached/boot); we surface the common fields.
	Devices []Device `json:"devices,omitempty" doc:"The list of attached devices, from meta_data.json: type, bus, serial, path, address, mac, tags."`

	// Provider distinguishes "openstack" from the legacy "dreamhost"
	// (pre-2016 Dreamhost OpenStack images shipped a `dhc-user`
	// account). Matches Ohai's openstack[:provider].
	Provider string `json:"provider,omitempty" doc:"'openstack' or 'dreamhost'. Old Dreamhost OpenStack images had a dhc-user account. The value is the same as the provider of Ohai's openstack fact."`
}

// Device is one attached block-device entry from
// /openstack/latest/meta_data.json `devices`. OpenStack reports
// slightly different keys depending on the volume source; we capture
// the common ones for inventory / audit.
type Device struct {
	Type    string   `json:"type,omitempty"`    // "disk" / "cdrom" / ...
	Bus     string   `json:"bus,omitempty"`     // "virtio" / "scsi" / ...
	Serial  string   `json:"serial,omitempty"`  // block-device serial
	Path    string   `json:"path,omitempty"`    // device node path
	Address string   `json:"address,omitempty"` // PCI address
	MAC     string   `json:"mac,omitempty"`     // the MAC address of a NIC
	Tags    []string `json:"tags,omitempty"`
}

// openStackMetaDoc mirrors the subset of /openstack/latest/meta_data.json
// we extract. `network_info` and `random_seed` remain intentionally
// skipped on purpose: the former is deployment-specific Neutron data, the latter
// is sensitive and has no inventory value.
type openStackMetaDoc struct {
	UUID             string            `json:"uuid"`
	Name             string            `json:"name"`
	ProjectID        string            `json:"project_id"`
	Hostname         string            `json:"hostname"`
	PublicKeys       map[string]string `json:"public_keys"`
	AvailabilityZone string            `json:"availability_zone"`
	LaunchIndex      *int              `json:"launch_index"`
	Devices          []rawDevice       `json:"devices"`
	Keys             []rawKey          `json:"keys"`
}

type rawKey struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type rawDevice struct {
	Type    string   `json:"type"`
	Bus     string   `json:"bus"`
	Serial  string   `json:"serial"`
	Path    string   `json:"path"`
	Address string   `json:"address"`
	MAC     string   `json:"mac"`
	Tags    []string `json:"tags"`
}

// metadata fetches OpenStack's EC2-compatible + Nova-specific docs.
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// Family is the host's family, which wire.Wire sets. OpenStack has no
	// macOS instances, so with no dmi fact on macOS the collector does not
	// ask the metadata service.
	Family string
	// FS is the filesystem that /etc/passwd is read from.
	FS avfs.VFS
}

// Key is the openstack collector. A collector that depends on it reads its
// fact with Key.From(prior).
var Key = collector.New(
	"openstack",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi, because OpenStack writes "OpenStack Nova" or
	// "OpenStack Compute" as product_name. Matches Ohai's virtualization-plugin
	// gate which itself reads DMI.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of openstack, over HTTP"),
)

// collect reads the fact of openstack on the host of src. It reads the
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
		cloudmetadata.WithTransport(c.HTTP),
	)
}

// Collect gates the fetch on a DMI product_name match, walks the
// EC2-compatible /latest/meta-data tree recursively, and fetches the
// Nova-specific meta_data.json. The provider field is populated
// independently from /etc/passwd ("dreamhost" if dhc-user is present,
// "openstack" otherwise, as Ohai does). A document that is not there (no
// answer, or a 404) is skipped, and with neither source there the host is
// not on OpenStack (nil, nil). Any other failure, such as an HTTP 500,
// malformed JSON or a cancelled context, is an error.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onOpenStack(d, c.Family) {
		return nil, ctx.Err()
	}

	// When dmi did not run, nothing has said the host is on OpenStack, so
	// any 4xx is another service, not OpenStack's: the document is not
	// there. On a host that DMI confirmed, only a 404 means that.
	get := c.lookup(d == nil)

	tree, err := walk(ctx, get, "/latest/meta-data/")
	switch {
	case errors.Is(err, cloudmetadata.ErrNotAvailable):
		// The EC2-mirror tree is not there. Try the Nova doc, because some
		// minimal Nova deployments only serve the JSON.
		tree = nil
	case err != nil && !errors.Is(err, errWalkLimit):
		return nil, fmt.Errorf("openstack: %w", err)
	}
	info := &Info{
		Provider: detectProvider(c.FS),
	}
	if tree != nil {
		populateFromTree(info, tree)
	}

	body, err := get(ctx, "/openstack/latest/meta_data.json")
	if err != nil && !errors.Is(err, cloudmetadata.ErrNotAvailable) {
		return nil, fmt.Errorf("openstack: %w", err)
	}
	if err == nil {
		var doc openStackMetaDoc
		if err := json.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("openstack: decode meta_data.json: %w", err)
		}
		info.UUID = doc.UUID
		info.Name = doc.Name
		info.ProjectUID = doc.ProjectID
		info.LaunchIndex = doc.LaunchIndex
		info.PublicKeys = doc.PublicKeys
		for _, d := range doc.Devices {
			info.Devices = append(info.Devices, Device(d))
		}
		info.PublicKeyTypes = make(map[string]string, len(doc.Keys))
		for _, k := range doc.Keys {
			info.PublicKeyTypes[k.Name] = k.Type
		}
		if info.Zone == "" {
			info.Zone = doc.AvailabilityZone
		}
		if info.Hostname == "" {
			info.Hostname = doc.Hostname
		}
	}

	if tree == nil && info.UUID == "" {
		// Nothing came back from either source, so this is not OpenStack.
		return nil, ctx.Err()
	}
	return info, nil
}

// detectProvider checks /etc/passwd for the "dhc-user" account that
// Dreamhost shipped in their pre-2016 OpenStack images. Matches
// Ohai's openstack_provider. With no passwd to read, the provider is
// OpenStack.
func detectProvider(
	fs avfs.VFS,
) string {
	b, err := fs.ReadFile(passwdPath)
	if err != nil {
		return providerOpenStack
	}
	for line := range strings.Lines(string(b)) {
		// passwd entries: username:x:uid:gid:gecos:home:shell
		if name, _, ok := strings.Cut(line, ":"); ok && name == dreamhostUser {
			return providerDreamhost
		}
	}
	return providerOpenStack
}

// Limits of the metadata walk. The EC2-compatible tree is about four levels
// deep and a few hundred entries, so these stop only a service whose listing
// names itself or that never ends.
const (
	maxWalkDepth    = 8
	maxWalkRequests = 1000
)

// errWalkLimit is the error of a walk that reached maxWalkRequests.
var errWalkLimit = errors.New("metadata walk limit reached")

// walk fetches a directory listing at path and recurses into entries
// ending with "/". Leaf entries are fetched as values. Matches the
// recursive style Ohai's ec2_metadata mixin uses for OpenStack's
// EC2-compatible tree. A directory deeper than maxWalkDepth is not read,
// and the walk stops with errWalkLimit after maxWalkRequests requests.
func walk(
	ctx context.Context,
	c getFunc,
	path string,
) (map[string]any, error) {
	requests := 0
	return walkDir(ctx, c, path, 0, &requests)
}

// walkDir is walk at depth, counting each request in requests, so the
// limits hold across the whole tree.
func walkDir(
	ctx context.Context,
	c getFunc,
	path string,
	depth int,
	requests *int,
) (map[string]any, error) {
	get := func(p string) ([]byte, error) {
		if *requests >= maxWalkRequests {
			return nil, errWalkLimit
		}
		*requests++
		return c(ctx, p)
	}
	listing, err := get(path)
	if err != nil {
		return nil, err
	}
	result := make(map[string]any)
	for _, line := range strings.Split(string(listing), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key := sanitizeKey(line)
		child := path + line
		if strings.HasSuffix(line, "/") {
			if depth+1 >= maxWalkDepth {
				continue
			}
			sub, err := walkDir(ctx, c, child, depth+1, requests)
			if errors.Is(err, cloudmetadata.ErrNotAvailable) {
				continue
			}
			if err != nil {
				return result, err
			}
			result[key] = sub
		} else {
			leaf, err := get(child)
			if errors.Is(err, cloudmetadata.ErrNotAvailable) {
				continue
			}
			if err != nil {
				return result, err
			}
			result[key] = strings.TrimSpace(string(leaf))
		}
	}
	return result, nil
}

// sanitizeKey mirrors Ohai's metadata_key: strip the trailing slash,
// then dashes and slashes become underscores.
func sanitizeKey(
	k string,
) string {
	k = strings.TrimRight(k, "/")
	return strings.NewReplacer("-", "_", "/", "_").Replace(k)
}

// populateFromTree fills the typed Info fields from the walked tree.
// A leaf that no field names is dropped.
func populateFromTree(
	info *Info,
	tree map[string]any,
) {
	info.ImageID = strVal(tree, "ami_id")
	info.AMIManifestPath = strVal(tree, "ami_manifest_path")
	info.InstanceAction = strVal(tree, "instance_action")
	info.ID = strVal(tree, "instance_id")
	info.Type = strVal(tree, "instance_type")
	info.Hostname = strVal(tree, "hostname")
	info.LocalHostname = strVal(tree, "local_hostname")
	info.LocalIPv4 = strVal(tree, "local_ipv4")
	info.PublicHostname = strVal(tree, "public_hostname")
	info.PublicIPv4 = strVal(tree, "public_ipv4")
	info.ReservationID = strVal(tree, "reservation_id")
	info.KernelID = strVal(tree, "kernel_id")
	info.RamdiskID = strVal(tree, "ramdisk_id")
	if placement, ok := tree["placement"].(map[string]any); ok {
		info.Zone = strVal(placement, "availability_zone")
	}
	if sg := strVal(tree, "security_groups"); sg != "" {
		info.SecurityGroups = strings.Split(sg, "\n")
	}
	if bdm, ok := tree["block_device_mapping"].(map[string]any); ok {
		info.BlockDeviceMapping = make(map[string]string, len(bdm))
		for name := range bdm {
			info.BlockDeviceMapping[name] = strVal(bdm, name)
		}
	}
}

// strVal returns the string value at key, or empty when absent or
// the wrong type.
func strVal(
	m map[string]any,
	key string,
) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// onOpenStack checks the dmi collector's product.name for the
// "OpenStack" substring. Fails open when dmi has no fact, except on macOS.
func onOpenStack(
	info *dmi.Info,
	fam string,
) bool {
	// With no dmi fact, as when a caller asked for this collector alone,
	// only the metadata service can tell, except on macOS, which has no
	// OpenStack instances (ProbeWithoutDMI). A host whose DMI has no
	// such table, such as a container or a host with no
	// /sys/class/dmi, is not this cloud, so it is not probed.
	if info == nil {
		return cloudmetadata.ProbeWithoutDMI(fam)
	}
	if info.Product == nil {
		return false
	}
	return strings.Contains(info.Product.Name, dmiProductSignature)
}

// getFunc fetches one metadata path, as cloudmetadata.Client.Lookup does.
type getFunc func(ctx context.Context, path string) ([]byte, error)

// lookup returns the getFunc of the collector's client. While probing a
// host that DMI did not confirm, a 4xx also wraps ErrNotAvailable, so it
// is "not there" and not an error.
func (c *metadata) lookup(
	probing bool,
) getFunc {
	client := c.client()

	return func(ctx context.Context, path string) ([]byte, error) {
		body, err := client.Lookup(ctx, path)
		if probing && cloudmetadata.ClientError(err) {
			return nil, fmt.Errorf("%w: %w", cloudmetadata.ErrNotAvailable, err)
		}

		return body, err
	}
}
