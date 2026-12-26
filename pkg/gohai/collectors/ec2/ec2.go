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

// Package ec2 collects AWS EC2 instance metadata from the link-local
// metadata server at http://169.254.169.254/. Uses IMDSv2 (token
// flow) by default and falls back to IMDSv1 when the token endpoint
// is unreachable. Returns nil with no error when the endpoint isn't
// reachable. That is the signal that the host isn't running on EC2.
package ec2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// apiVersionLatest is the API version that EC2 gives to its newest version.
const apiVersionLatest = "latest"

// ProviderName is the canonical cloud identifier this collector
// populates. Consumers switching on Facts.Cloud().Name match against
// gohai.CloudAWS, which re-exports this constant.
const ProviderName = "aws"

// metadataBaseURL is EC2's link-local metadata endpoint.
const metadataBaseURL = "http://169.254.169.254"

// metadataTimeout matches Ohai's 10s read + keep-alive timeout in
// mixin/ec2_metadata.rb.
const metadataTimeout = 10 * time.Second

// WalkTimeout is the longest that one collection runs, over all of its
// requests. metadataTimeout bounds one request; without this, an IMDS
// that answers the first request and then hangs would hold the walk for
// minutes. It is less than the 60s life of the IMDSv2 token, so the token
// cannot expire during a walk.
const WalkTimeout = 30 * time.Second

// walkTimeout is the walk timeout of a collection: WalkTimeout, which a
// test makes shorter to end a walk that does not finish.
var walkTimeout = WalkTimeout

// DMI detection signatures. Matches Ohai's has_ec2_amazon_dmi? and
// has_ec2_xen_dmi? checks.
const (
	dmiBIOSVendorSignature  = "Amazon" // /sys/class/dmi/id/bios_vendor
	dmiBIOSVersionSignature = "amazon" // /sys/class/dmi/id/bios_version (lowercase)
)

// hypervisorUUIDPrefix is what Xen PV/HVM-on-Xen EC2 instances
// announce in /sys/hypervisor/uuid. Matches Ohai's has_ec2_xen_uuid?.
const hypervisorUUIDPrefix = "ec2"

// hypervisorUUIDPath is the sysfs file we read for xen detection.
const hypervisorUUIDPath = "/sys/hypervisor/uuid"

// IMDSv2 token flow constants. Matches Ohai's mixin/ec2_metadata.rb.
const (
	tokenPath          = "/latest/api/token"
	tokenTTLHeader     = "X-aws-ec2-metadata-token-ttl-seconds"
	tokenTTLValue      = "60"
	tokenRequestHeader = "X-aws-ec2-metadata-token"
)

// supportedAPIVersions mirrors Ohai's EC2_SUPPORTED_VERSIONS array.
// When negotiating the version we intersect this list with EC2's own
// version listing and pick the latest match. Fall back to "latest"
// on negotiation failure.
var supportedAPIVersions = []string{
	"1.0", "2007-01-19", "2007-03-01", "2007-08-29", "2007-10-10",
	"2007-12-15", "2008-02-01", "2008-09-01", "2009-04-04", "2011-01-01",
	"2011-05-01", "2012-01-12", "2014-02-25", "2014-11-05", "2015-10-20",
	"2016-04-19", "2016-06-30", "2016-09-02", "2018-03-28", "2018-08-17",
	"2018-09-24", "2019-10-01", "2020-10-27", "2021-01-03", "2021-03-23",
	"2021-07-15", "2022-09-24",
}

// Paths we fetch under the negotiated /<version>/ prefix.
// The first path (ami-id) doubles as the reachability check.
var metadataPaths = []string{
	"/meta-data/ami-id",
	"/meta-data/ami-launch-index",
	"/meta-data/ami-manifest-path",
	"/meta-data/hostname",
	"/meta-data/instance-action",
	"/meta-data/instance-id",
	"/meta-data/instance-type",
	"/meta-data/instance-life-cycle",
	"/meta-data/kernel-id",
	"/meta-data/local-hostname",
	"/meta-data/local-ipv4",
	"/meta-data/mac",
	"/meta-data/placement/availability-zone",
	"/meta-data/placement/availability-zone-id",
	"/meta-data/placement/group-name",
	"/meta-data/placement/host-id",
	"/meta-data/placement/partition-number",
	"/meta-data/placement/region",
	"/meta-data/public-hostname",
	"/meta-data/public-ipv4",
	"/meta-data/ramdisk-id",
	"/meta-data/reservation-id",
	"/meta-data/profile",
	"/meta-data/services/domain",
	"/meta-data/services/partition",
	"/meta-data/spot/instance-action",
	"/meta-data/spot/termination-time",
	"/meta-data/autoscaling/target-lifecycle-state",
	"/meta-data/ipv6",
	"/meta-data/system",
	"/dynamic/fws/instance-monitoring",
}

// blockDeviceMappingPath is the directory whose children (ami, root,
// ebs0, ebs1, ephemeral0, ...) each resolve to a device path.
const blockDeviceMappingPath = "/meta-data/block-device-mapping"

// productCodesPath is a newline-delimited list of marketplace product codes.
const productCodesPath = "/meta-data/product-codes"

// ancestorAMIIDsPath is a newline-delimited list of the AMIs that EC2
// rebundled to make the boot AMI.
const ancestorAMIIDsPath = "/meta-data/ancestor-ami-ids"

// tagsPath is the directory of the instance tags, one child for each tag
// key. EC2 gives it only when the instance permits tags in the metadata.
const tagsPath = "/meta-data/tags/instance/"

// rebalancePath is the JSON document of a Spot rebalance recommendation.
const rebalancePath = "/meta-data/events/recommendations/rebalance"

// publicKeysPath is the directory whose children (0, 1, 2, ...) each
// hold an OpenSSH-format public key under `<N>/openssh-key`.
const publicKeysPath = "/meta-data/public-keys"

// securityGroupsPath is the newline-split leaf (Ohai's EC2_ARRAY_VALUES).
const securityGroupsPath = "/meta-data/security-groups"

// localIPv4sPath is another newline-split leaf (Ohai's EC2_ARRAY_VALUES).
const localIPv4sPath = "/meta-data/local-ipv4s"

// iamInfoPath holds the IAM instance profile ARN. Ohai drops
// security-credentials; we follow suit by only fetching /iam/info.
const iamInfoPath = "/meta-data/iam/info"

// identityDocPath is the dynamic identity document.
const identityDocPath = "/dynamic/instance-identity/document"

// macsPath is the root of the per-ENI subtree.
const macsPath = "/meta-data/network/interfaces/macs/"

// scrubKey is the one metadata key Ohai drops entirely because it
// carries credentials (matches the plugin's explicit skip).
const scrubKey = "identity_credentials_ec2_security_credentials_ec2_instance"

// Info is the EC2 view. Flat shape merging /meta-data/ fields with
// the richer dynamic identity document, IAM info, and per-ENI data.
type Info struct {
	// Identity.
	ID                string   `json:"id"                            doc:"The EC2 instance ID."`
	Type              string   `json:"type,omitempty"                doc:"The instance type, for example t3.micro."`
	InstanceLifecycle string   `json:"instance_life_cycle,omitempty" doc:"on-demand, spot or scheduled."`
	ImageID           string   `json:"image_id,omitempty"            doc:"The ID of the boot AMI."`
	AMILaunchIndex    string   `json:"ami_launch_index,omitempty"    doc:"The launch index in the reservation."`
	AMIManifestPath   string   `json:"ami_manifest_path,omitempty"   doc:"The legacy manifest path."`
	AncestorAMIIDs    []string `json:"ancestor_ami_ids,omitempty"    doc:"The IDs of the AMIs that EC2 rebundled to make the boot AMI."`
	Architecture      string   `json:"architecture,omitempty"        doc:"The architecture of the instance, for example x86_64 or arm64."`
	System            string   `json:"system,omitempty"              doc:"The virtualization system of the instance: nitro or xen."`
	PendingTime       string   `json:"pending_time,omitempty"        doc:"The time that the instance started, in ISO-8601."`

	// Naming.
	Hostname       string `json:"hostname,omitempty"        doc:"The hostname that EC2 gives."`
	LocalHostname  string `json:"local_hostname,omitempty"  doc:"The internal DNS name."`
	PublicHostname string `json:"public_hostname,omitempty" doc:"The public DNS name, if there is one."`

	// Network.
	LocalIPv4      string   `json:"local_ipv4,omitempty"      doc:"The primary private IPv4 address."`
	LocalIPv4s     []string `json:"local_ipv4s,omitempty"     doc:"All private IPv4 addresses of the primary interface."`
	PublicIPv4     string   `json:"public_ipv4,omitempty"     doc:"The primary public IPv4 address."`
	IPv6           string   `json:"ipv6,omitempty"            doc:"The IPv6 address of the primary interface."`
	MAC            string   `json:"mac,omitempty"             doc:"The MAC address of the primary interface."`
	SecurityGroups []string `json:"security_groups,omitempty" doc:"The security group names."`

	// Per-ENI subtree under /meta-data/network/interfaces/macs/<mac>/.
	// Keyed by MAC address, as Ohai's shape is.
	NetworkInterfaces map[string]NetworkInterface `json:"network_interfaces,omitempty" doc:"Each elastic network interface (ENI), with its MAC as the key: its ID, its IP addresses, its subnet, its VPC and its security groups."`

	// Placement (from meta-data/placement + identity doc).
	Region     string `json:"region,omitempty"      doc:"The AWS region, for example us-east-1."`
	Zone       string `json:"zone,omitempty"        doc:"The availability zone, for example us-east-1a."`
	AccountUID string `json:"account_uid,omitempty" doc:"The AWS account ID, from the identity document."`

	// Placement extras (from meta-data/placement/*). Populated only
	// when IMDS returns non-404 for the respective key. Empty on
	// classic VPC instances without dedicated-host / partition-
	// placement features.
	AvailabilityZoneID string `json:"availability_zone_id,omitempty" doc:"The AZ identifier, for example use1-az1."`
	GroupName          string `json:"group_name,omitempty"           doc:"The placement group name."`
	HostID             string `json:"host_id,omitempty"              doc:"The Dedicated Host ID. It is empty on shared hosts."`
	PartitionNumber    string `json:"partition_number,omitempty"     doc:"The partition index, for partition placement."`

	// AMI / kernel metadata (legacy paravirt instances).
	KernelID  string `json:"kernel_id,omitempty"  doc:"The legacy paravirtual kernel ID. It is empty on HVM."`
	RamdiskID string `json:"ramdisk_id,omitempty" doc:"The legacy paravirtual ramdisk ID."`

	// Lifecycle + spot signals.
	InstanceAction      string `json:"instance_action,omitempty"       doc:"The pending instance action (none, shutdown, stop, terminate)."`
	SpotInstanceAction  string `json:"spot_instance_action,omitempty"  doc:"The spot lifecycle signal (stop, terminate, hibernate)."`
	SpotTerminationTime string `json:"spot_termination_time,omitempty" doc:"The time of the spot termination warning, in ISO-8601."`
	RebalanceNoticeTime string `json:"rebalance_notice_time,omitempty" doc:"The time of the Spot rebalance recommendation, in ISO-8601."`

	// Auto Scaling.
	AutoscalingTargetLifecycleState string `json:"autoscaling_target_lifecycle_state,omitempty" doc:"The lifecycle state that Auto Scaling moves the instance to, for example InService or Terminated."`

	// Services endpoint, useful on GovCloud / China regions.
	ServicesDomain string `json:"services_domain,omitempty" doc:"The domain of the AWS service endpoints. GovCloud and China use a domain that is not amazonaws.com."`
	CloudPartition string `json:"cloud_partition,omitempty" doc:"The AWS partition (aws, aws-us-gov, aws-cn)."`

	// Marketplace product codes (empty on non-marketplace AMIs).
	ProductCodes []string `json:"product_codes,omitempty" doc:"The Marketplace product codes of the AMI."`

	// Billing codes, from the identity document.
	BillingProducts    []string `json:"billing_products,omitempty"     doc:"The billing product codes of the instance, for example of a Windows license."`
	DevpayProductCodes []string `json:"devpay_product_codes,omitempty" doc:"The DevPay product codes of the instance."`

	// SSH public keys attached at launch (OpenSSH format, one per
	// indexed child under public-keys/).
	PublicKeys []string `json:"public_keys,omitempty" doc:"The public keys in OpenSSH format that EC2 adds at launch."`

	// BlockDeviceMapping maps the AMI's virtual disk names (`ami`,
	// `root`, `ebs0`, `ephemeral0`, ...) to the EC2 device path
	// (`/dev/sda1`, `/dev/xvdb`, ...). Matches Ohai's
	// `block_device_mapping_*` keys.
	BlockDeviceMapping map[string]string `json:"block_device_mapping,omitempty" doc:"The virtual disk name to the device path, for example ami to /dev/xvda."`

	// Reservation / IAM.
	ReservationID string           `json:"reservation_id,omitempty" doc:"The reservation ID."`
	Profile       string           `json:"profile,omitempty"        doc:"The virtualization profile (default-hvm)."`
	IAMInfo       *IAMInstanceInfo `json:"iam_info,omitempty"       doc:"The IAM instance profile of the instance: its ARN, its ID and the time of its last update. The collector does not read credentials."`

	// Monitoring and tags.
	InstanceMonitoring string            `json:"instance_monitoring,omitempty" doc:"The state of CloudWatch detailed monitoring: enabled or disabled."`
	Tags               map[string]string `json:"tags,omitempty"                doc:"The instance tags, with the tag key as the key. EC2 gives them only when the instance permits tags in the metadata."`

	// APIVersion is the version the collector negotiated with EC2's
	// IMDS. Useful for debugging and for consumers who want to know
	// the feature level of the data they received.
	APIVersion string `json:"api_version,omitempty" doc:"The IMDS API version that the collector negotiated."`
}

// NetworkInterface is one ENI's metadata subtree. Each field maps
// directly to a path under
// /<version>/meta-data/network/interfaces/macs/<mac>/<field>.
type NetworkInterface struct {
	DeviceNumber         string   `json:"device_number,omitempty"`
	InterfaceID          string   `json:"interface_id,omitempty"`
	LocalHostname        string   `json:"local_hostname,omitempty"`
	LocalIPv4s           []string `json:"local_ipv4s,omitempty"`
	MAC                  string   `json:"mac,omitempty"`
	NetworkCardIndex     string   `json:"network_card_index,omitempty"`
	OwnerID              string   `json:"owner_id,omitempty"`
	PublicHostname       string   `json:"public_hostname,omitempty"`
	PublicIPv4s          []string `json:"public_ipv4s,omitempty"`
	SecurityGroupIDs     []string `json:"security_group_ids,omitempty"`
	SecurityGroups       []string `json:"security_groups,omitempty"`
	SubnetID             string   `json:"subnet_id,omitempty"`
	SubnetIPv4CIDRBlock  string   `json:"subnet_ipv4_cidr_block,omitempty"`
	SubnetIPv6CIDRBlocks []string `json:"subnet_ipv6_cidr_blocks,omitempty"`
	VPCID                string   `json:"vpc_id,omitempty"`
	VPCIPv4CIDRBlock     string   `json:"vpc_ipv4_cidr_block,omitempty"`
	VPCIPv4CIDRBlocks    []string `json:"vpc_ipv4_cidr_blocks,omitempty"`
	VPCIPv6CIDRBlocks    []string `json:"vpc_ipv6_cidr_blocks,omitempty"`
	IPv6s                []string `json:"ipv6s,omitempty"`
	// IPv4Associations is the private IPv4 address of each public IPv4
	// address of the ENI, with the public address as the key.
	IPv4Associations map[string]string `json:"ipv4_associations,omitempty"`
	// IPv6Prefixes is the IPv6 prefixes of the ENI, for example
	// 2001:db8:0:1::/80.
	IPv6Prefixes []string `json:"ipv6_prefixes,omitempty"`
}

// IAMInstanceInfo is the iam/info sub-document. Excludes
// security-credentials (secrets), as Ohai drops them on purpose.
type IAMInstanceInfo struct {
	Code               string `json:"code,omitempty"`
	LastUpdated        string `json:"last_updated,omitempty"`
	InstanceProfileARN string `json:"instance_profile_arn,omitempty"`
	InstanceProfileID  string `json:"instance_profile_id,omitempty"`
}

// identityDoc is the JSON shape of the dynamic identity document.
type identityDoc struct {
	AccountID          string   `json:"accountId"`
	Region             string   `json:"region"`
	AvailabilityZone   string   `json:"availabilityZone"`
	InstanceID         string   `json:"instanceId"`
	Architecture       string   `json:"architecture"`
	BillingProducts    []string `json:"billingProducts"`
	DevpayProductCodes []string `json:"devpayProductCodes"`
	PendingTime        string   `json:"pendingTime"`
}

// rawIAMInfo mirrors iam/info's JSON shape.
type rawIAMInfo struct {
	Code               string `json:"Code"`
	LastUpdated        string `json:"LastUpdated"`
	InstanceProfileARN string `json:"InstanceProfileArn"`
	InstanceProfileID  string `json:"InstanceProfileId"`
}

// metadata fetches EC2 metadata via IMDSv2 (with IMDSv1 fallback).
type metadata struct {
	// HTTP is the transport of the metadata reads. A nil HTTP is the
	// shared transport.
	HTTP http.RoundTripper
	// FS is the filesystem that /sys/hypervisor/uuid is read from.
	FS avfs.VFS
}

// Key is the ec2 collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"ec2",
	collector.CategoryCloud,
	collect,
	// Cloud collectors are opt-in.
	collector.OptIn(),
	// It depends on dmi, because EC2 writes "Amazon" as bios_vendor and/or
	// "amazon" in bios_version. Matches Ohai's DMI-based gates.
	collector.DependsOn(dmi.Key),
	collector.Unprivileged(),
	collector.Network("the metadata service of ec2, over HTTP"),
)

// collect reads the fact of ec2 on the host of src. It reads the metadata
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
		cloudmetadata.WithTimeout(metadataTimeout),
		cloudmetadata.WithTransport(c.HTTP),
	)
}

// Collect runs the EC2 IMDS sequence matching Ohai's plugin:
//  1. DMI + hypervisor UUID gates (fail open when dmi absent)
//  2. IMDSv2 token PUT (fall back to IMDSv1 on 404)
//  3. API version negotiation (pin latest supported; fall back to "latest")
//  4. Meta-data tree walk (curated paths + security-groups +
//     local_ipv4s + per-ENI recursive subtree)
//  5. IAM info (credentials scrubbed)
//  6. Dynamic identity document
//
// It does not read user-data, which often holds secrets.
func (c *metadata) Collect(
	ctx context.Context,
	prior collector.FactReader,
) (*Info, error) {
	d, err := dmi.Key.From(prior)
	if err != nil {
		return nil, err
	}
	if !onEC2(c.FS, d) {
		return nil, ctx.Err()
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, walkTimeout)
	defer cancel()

	token := c.fetchIMDSv2Token(ctx)
	headers := imdsHeaders(token)
	version := c.negotiateAPIVersion(ctx, headers)
	// A path the IMDS does not answer (ErrNotAvailable) is left blank.
	// Any other failure, such as the walk deadline or a body over
	// cloudmetadata.MaxBody, stops the walk. The metadata read before it
	// is kept with the error, so the status is partial, not ok. A
	// cancelled run gives no fact.
	var walkErr error
	versionedGet := func(path string) ([]byte, error) {
		if walkErr != nil {
			return nil, walkErr
		}
		body, err := c.client().GetWithHeaders(ctx, "/"+version+path, headers)
		if err != nil && !errors.Is(err, cloudmetadata.ErrNotAvailable) {
			walkErr = fmt.Errorf("read ec2 metadata %s: %w", path, err)
		}

		return body, err
	}

	values := make(map[string]string, len(metadataPaths))
	for i, p := range metadataPaths {
		body, err := versionedGet(p)
		if err != nil {
			if i == 0 {
				return nil, walkErr
			}
			continue
		}
		values[p] = strings.TrimSpace(string(body))
	}

	info := transformMetadata(values)
	info.APIVersion = version

	// Newline-split array leaves (Ohai's EC2_ARRAY_VALUES).
	if body, err := versionedGet(securityGroupsPath); err == nil {
		info.SecurityGroups = splitLines(string(body))
	}
	if body, err := versionedGet(localIPv4sPath); err == nil {
		info.LocalIPv4s = splitLines(string(body))
	}
	if body, err := versionedGet(productCodesPath); err == nil {
		info.ProductCodes = splitLines(string(body))
	}
	if body, err := versionedGet(ancestorAMIIDsPath); err == nil {
		info.AncestorAMIIDs = splitLines(string(body))
	}
	if body, err := versionedGet(rebalancePath); err == nil {
		var rebalance struct {
			NoticeTime string `json:"noticeTime"`
		}
		if json.Unmarshal(body, &rebalance) == nil {
			info.RebalanceNoticeTime = rebalance.NoticeTime
		}
	}

	// Variable-keyed subtrees: fetch the listing, then each entry.
	info.BlockDeviceMapping = fetchMap(versionedGet, blockDeviceMappingPath, cloudmetadata.SafeName)
	info.Tags = fetchMap(versionedGet, tagsPath, cloudmetadata.SafeTagName)
	info.PublicKeys = fetchPublicKeys(versionedGet)

	// Per-ENI subtree. Tolerate missing on single-interface instances
	// (older shapes sometimes 404 this tree).
	if enis := fetchENIs(versionedGet); len(enis) > 0 {
		info.NetworkInterfaces = enis
	}

	// IAM info: keep the profile ARN, drop security-credentials.
	if body, err := versionedGet(iamInfoPath); err == nil {
		var iam rawIAMInfo
		if json.Unmarshal(body, &iam) == nil {
			info.IAMInfo = &IAMInstanceInfo{
				Code:               iam.Code,
				LastUpdated:        iam.LastUpdated,
				InstanceProfileARN: iam.InstanceProfileARN,
				InstanceProfileID:  iam.InstanceProfileID,
			}
		}
	}

	// Identity document: canonical region / AZ / account.
	if body, err := versionedGet(identityDocPath); err == nil {
		var doc identityDoc
		if json.Unmarshal(body, &doc) == nil {
			if info.AccountUID == "" {
				info.AccountUID = doc.AccountID
			}
			if info.Region == "" {
				info.Region = doc.Region
			}
			if info.Zone == "" {
				info.Zone = doc.AvailabilityZone
			}
			if info.ID == "" {
				info.ID = doc.InstanceID
			}
			info.Architecture = doc.Architecture
			info.BillingProducts = doc.BillingProducts
			info.DevpayProductCodes = doc.DevpayProductCodes
			info.PendingTime = doc.PendingTime
		}
	}
	if walkErr != nil && parent.Err() != nil {
		return nil, walkErr
	}

	return info, walkErr
}

// fetchMap walks the directory dir, such as block-device-mapping or
// tags/instance/. The listing is newline-separated child names (ami,
// root, ebs0, ...); each child resolves to a leaf value.
// safe tells which child names are safe to read: SafeTagName for the keys of
// tags, which EC2 lets hold + = , @, and SafeName for the others.
func fetchMap(
	get func(string) ([]byte, error),
	dir string,
	safe func(string) bool,
) map[string]string {
	listing, err := get(dir)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, name := range splitLines(string(listing)) {
		if !safe(name) {
			continue
		}
		body, err := get(strings.TrimSuffix(dir, "/") + "/" + name)
		if err != nil {
			continue
		}
		out[name] = strings.TrimSpace(string(body))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// fetchPublicKeys walks /meta-data/public-keys/. Listing is
// "<index>=<key-name>"; each index has an `openssh-key` leaf.
func fetchPublicKeys(
	get func(string) ([]byte, error),
) []string {
	listing, err := get(publicKeysPath)
	if err != nil {
		return nil
	}
	var keys []string
	for _, line := range splitLines(string(listing)) {
		idx, _, ok := strings.Cut(line, "=")
		if !ok {
			idx = line
		}
		if !cloudmetadata.SafeName(idx) {
			continue
		}
		body, err := get(publicKeysPath + "/" + idx + "/openssh-key")
		if err != nil {
			continue
		}
		key := strings.TrimSpace(string(body))
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// onEC2 runs Ohai's has_ec2_* chain (non-Windows):
//   - dmi.BIOS.Manufacturer contains "Amazon"  (has_ec2_amazon_dmi?)
//   - dmi.BIOS.Ver contains "amazon" (has_ec2_xen_dmi?)
//   - /sys/hypervisor/uuid starts with "ec2" (has_ec2_xen_uuid?)
//
// Any match → detected. With no dmi fact it falls open, because the
// HTTP probe will still error-out on non-EC2 hosts. That holds on
// macOS too, where dmi has no fact: only the metadata service can tell
// an EC2 Mac instance, so the collector probes it. It does not use
// ProbeWithoutDMI, which is for clouds with no macOS instances.
func onEC2(
	fs avfs.VFS,
	info *dmi.Info,
) bool {
	if info == nil {
		return true
	}
	if info.BIOS != nil {
		if strings.Contains(info.BIOS.Manufacturer, dmiBIOSVendorSignature) {
			return true
		}
		if strings.Contains(strings.ToLower(info.BIOS.Ver), dmiBIOSVersionSignature) {
			return true
		}
	}
	if b, err := fs.ReadFile(hypervisorUUIDPath); err == nil {
		if strings.HasPrefix(strings.TrimSpace(string(b)), hypervisorUUIDPrefix) {
			return true
		}
	}
	return false
}

// fetchIMDSv2Token requests an IMDSv2 token with a 60s TTL. Empty
// string on failure → IMDSv1 fallback path.
func (c *metadata) fetchIMDSv2Token(
	ctx context.Context,
) string {
	body, err := c.client().Put(ctx, tokenPath, map[string]string{
		tokenTTLHeader: tokenTTLValue,
	})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(body))
}

// imdsHeaders builds the per-request header set for token-authed reads.
func imdsHeaders(
	token string,
) map[string]string {
	if token == "" {
		return nil
	}
	return map[string]string{tokenRequestHeader: token}
}

// negotiateAPIVersion asks EC2's IMDS which versions it supports and
// picks the latest one gohai knows. On failure (404, empty list, no
// intersection) falls back to "latest", which EC2 aliases to its
// newest supported version. Matches Ohai's best_api_version.
func (c *metadata) negotiateAPIVersion(
	ctx context.Context,
	headers map[string]string,
) string {
	body, err := c.client().GetWithHeaders(ctx, "/", headers)
	if err != nil {
		return apiVersionLatest
	}
	listed := splitLines(string(body))
	if len(listed) == 0 {
		return apiVersionLatest
	}
	supported := make(map[string]struct{}, len(supportedAPIVersions))
	for _, v := range supportedAPIVersions {
		supported[v] = struct{}{}
	}
	matches := make([]string, 0, len(listed))
	for _, v := range listed {
		if _, ok := supported[v]; ok {
			matches = append(matches, v)
		}
	}
	if len(matches) == 0 {
		return apiVersionLatest
	}
	return slices.Max(matches)
}

// transformMetadata populates Info from the per-path value map.
func transformMetadata(
	v map[string]string,
) *Info {
	info := &Info{
		ID:                  v["/meta-data/instance-id"],
		Type:                v["/meta-data/instance-type"],
		InstanceLifecycle:   v["/meta-data/instance-life-cycle"],
		ImageID:             v["/meta-data/ami-id"],
		AMILaunchIndex:      v["/meta-data/ami-launch-index"],
		AMIManifestPath:     v["/meta-data/ami-manifest-path"],
		Hostname:            v["/meta-data/hostname"],
		LocalHostname:       v["/meta-data/local-hostname"],
		PublicHostname:      v["/meta-data/public-hostname"],
		LocalIPv4:           v["/meta-data/local-ipv4"],
		PublicIPv4:          v["/meta-data/public-ipv4"],
		MAC:                 v["/meta-data/mac"],
		Region:              v["/meta-data/placement/region"],
		Zone:                v["/meta-data/placement/availability-zone"],
		AvailabilityZoneID:  v["/meta-data/placement/availability-zone-id"],
		GroupName:           v["/meta-data/placement/group-name"],
		HostID:              v["/meta-data/placement/host-id"],
		PartitionNumber:     v["/meta-data/placement/partition-number"],
		ReservationID:       v["/meta-data/reservation-id"],
		Profile:             v["/meta-data/profile"],
		KernelID:            v["/meta-data/kernel-id"],
		RamdiskID:           v["/meta-data/ramdisk-id"],
		InstanceAction:      v["/meta-data/instance-action"],
		SpotInstanceAction:  v["/meta-data/spot/instance-action"],
		SpotTerminationTime: v["/meta-data/spot/termination-time"],
		ServicesDomain:      v["/meta-data/services/domain"],
		CloudPartition:      v["/meta-data/services/partition"],
		IPv6:                v["/meta-data/ipv6"],
		System:              v["/meta-data/system"],
		InstanceMonitoring:  v["/dynamic/fws/instance-monitoring"],

		AutoscalingTargetLifecycleState: v["/meta-data/autoscaling/target-lifecycle-state"],
	}
	return info
}

// splitLines splits the body on newlines and drops empty trimmed
// lines. Also drops the Ohai security-scrub key. Matches Ohai's
// .split("\n") behavior with the explicit skip.
func splitLines(
	s string,
) []string {
	raw := strings.Split(s, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimSpace(line)
		if line == "" || line == scrubKey {
			continue
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// fetchENIs walks /meta-data/network/interfaces/macs/, recursing
// into each MAC subdirectory to build a typed NetworkInterface.
// Returns the map keyed by MAC (trailing slash stripped). Empty when
// the tree is absent or empty, which older instance shapes can be.
func fetchENIs(
	get func(path string) ([]byte, error),
) map[string]NetworkInterface {
	body, err := get(macsPath)
	if err != nil {
		return nil
	}
	result := make(map[string]NetworkInterface)
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !cloudmetadata.SafeName(line) {
			continue
		}
		// Each entry is "<mac>/". Strip trailing slash for the key.
		mac := strings.TrimRight(line, "/")
		iface := fetchENI(get, mac)
		iface.MAC = mac
		result[mac] = iface
	}
	return result
}

// fetchENI walks the subdirectory for one MAC and maps each known
// leaf into the typed NetworkInterface struct. Unknown leaves are
// silently ignored (we don't expose a Raw map on individual ENIs, so
// new fields are a typed-struct update).
func fetchENI(
	get func(path string) ([]byte, error),
	mac string,
) NetworkInterface {
	iface := NetworkInterface{}
	prefix := macsPath + mac + "/"
	fetch := func(name string) string {
		body, err := get(prefix + name)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(body))
	}
	fetchList := func(name string) []string {
		body, err := get(prefix + name)
		if err != nil {
			return nil
		}
		return splitLines(string(body))
	}
	iface.DeviceNumber = fetch("device-number")
	iface.InterfaceID = fetch("interface-id")
	iface.LocalHostname = fetch("local-hostname")
	iface.LocalIPv4s = fetchList("local-ipv4s")
	iface.NetworkCardIndex = fetch("network-card")
	iface.OwnerID = fetch("owner-id")
	iface.PublicHostname = fetch("public-hostname")
	iface.PublicIPv4s = fetchList("public-ipv4s")
	iface.SecurityGroupIDs = fetchList("security-group-ids")
	iface.SecurityGroups = fetchList("security-groups")
	iface.SubnetID = fetch("subnet-id")
	iface.SubnetIPv4CIDRBlock = fetch("subnet-ipv4-cidr-block")
	iface.SubnetIPv6CIDRBlocks = fetchList("subnet-ipv6-cidr-blocks")
	iface.VPCID = fetch("vpc-id")
	iface.VPCIPv4CIDRBlock = fetch("vpc-ipv4-cidr-block")
	iface.VPCIPv4CIDRBlocks = fetchList("vpc-ipv4-cidr-blocks")
	iface.VPCIPv6CIDRBlocks = fetchList("vpc-ipv6-cidr-blocks")
	iface.IPv6s = fetchList("ipv6s")
	iface.IPv4Associations = fetchMap(get, prefix+"ipv4-associations/", cloudmetadata.SafeName)
	iface.IPv6Prefixes = fetchList("ipv6-prefix")
	return iface
}
