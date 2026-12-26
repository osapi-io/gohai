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

package ec2_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/ec2"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of ec2 is the instance metadata service of EC2: the tree under
// /latest/meta-data/ and the identity document under /latest/dynamic/. The
// fixture, testdata/documented/metadata.json, has each path that these pages
// of the AWS documentation list, with example values, not the values of an
// instance:
//
//   - https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/ec2-instance-metadata.html
//   - https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/instance-identity-documents.html
//
// A key of the fixture is a path, and its value is the body of the path. A
// JSON body is a JSON value, so each of its keys is a key of the source. A
// path segment that is data, such as a MAC or a role name, has one example.
// The listings of block-device-mapping and public-keys are leaves, because
// the collector reads them without the "/" at the end.

// metadataBaseURL is the address of the metadata service.
const metadataBaseURL = "http://169.254.169.254"

// The prefixes of the keys of the source and of the fact.
const (
	md      = "/latest/meta-data/"
	eni     = md + "network/interfaces/macs/00:00:5e:00:53:01/"
	doc     = "/latest/dynamic/instance-identity/document."
	eniFact = "network_interfaces.00:00:5e:00:53:01."
)

// The reasons that more than one key of the source shares.
const (
	roleSecret     = "secret: the temporary credentials of the IAM role of the instance"
	identitySecret = "secret: the credentials of the identity of the instance"
	maintenance    = "not a fact of the host: a maintenance event of the instance"
	signature      = "a signature of the identity document, not a fact of the host"
	listing        = "the listing of a directory, whose entries are keys of their own"
	credState      = "the state of the identity credentials, which change when EC2 rotates them"
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		md + "ami-id":                                      "image_id",
		md + "ami-launch-index":                            "ami_launch_index",
		md + "ami-manifest-path":                           "ami_manifest_path",
		md + "ancestor-ami-ids":                            "ancestor_ami_ids[]",
		md + "autoscaling/target-lifecycle-state":          "autoscaling_target_lifecycle_state",
		md + "block-device-mapping/ami":                    "block_device_mapping.ami",
		md + "block-device-mapping/ebs1":                   "block_device_mapping.ebs1",
		md + "block-device-mapping/ephemeral0":             "block_device_mapping.ephemeral0",
		md + "block-device-mapping/root":                   "block_device_mapping.root",
		md + "block-device-mapping/swap":                   "block_device_mapping.swap",
		md + "events/recommendations/rebalance.noticeTime": "rebalance_notice_time",
		md + "hostname":                                    "hostname",
		md + "iam/info.Code":                               "iam_info.code",
		md + "iam/info.InstanceProfileArn":                 "iam_info.instance_profile_arn",
		md + "iam/info.InstanceProfileId":                  "iam_info.instance_profile_id",
		md + "iam/info.LastUpdated":                        "iam_info.last_updated",
		md + "instance-action":                             "instance_action",
		md + "instance-id":                                 "id",
		md + "instance-life-cycle":                         "instance_life_cycle",
		md + "instance-type":                               "type",
		md + "ipv6":                                        "ipv6",
		md + "kernel-id":                                   "kernel_id",
		md + "local-hostname":                              "local_hostname",
		md + "local-ipv4":                                  "local_ipv4",
		md + "mac":                                         "mac",
		md + "placement/availability-zone":                 "zone",
		md + "placement/availability-zone-id":              "availability_zone_id",
		md + "placement/group-name":                        "group_name",
		md + "placement/host-id":                           "host_id",
		md + "placement/partition-number":                  "partition_number",
		md + "placement/region":                            "region",
		md + "product-codes":                               "product_codes[]",
		md + "public-hostname":                             "public_hostname",
		md + "public-ipv4":                                 "public_ipv4",
		md + "public-keys/0/openssh-key":                   "public_keys[]",
		md + "ramdisk-id":                                  "ramdisk_id",
		md + "reservation-id":                              "reservation_id",
		md + "security-groups":                             "security_groups[]",
		md + "services/domain":                             "services_domain",
		md + "services/partition":                          "cloud_partition",
		md + "spot/instance-action.action":                 "spot_instance_action",
		md + "spot/instance-action.time":                   "spot_instance_action",
		md + "spot/termination-time":                       "spot_termination_time",
		md + "system":                                      "system",
		md + "tags/instance/Name":                          "tags.Name",
		eni + "device-number":                              eniFact + "device_number",
		eni + "network-card":                               eniFact + "network_card_index",
		eni + "interface-id":                               eniFact + "interface_id",
		eni + "ipv4-associations/198.51.100.10":            eniFact + "ipv4_associations.198.51.100.10",
		eni + "ipv6-prefix":                                eniFact + "ipv6_prefixes[]",
		eni + "ipv6s":                                      eniFact + "ipv6s[]",
		eni + "local-hostname":                             eniFact + "local_hostname",
		eni + "local-ipv4s":                                eniFact + "local_ipv4s[]",
		eni + "owner-id":                                   eniFact + "owner_id",
		eni + "public-hostname":                            eniFact + "public_hostname",
		eni + "public-ipv4s":                               eniFact + "public_ipv4s[]",
		eni + "security-group-ids":                         eniFact + "security_group_ids[]",
		eni + "security-groups":                            eniFact + "security_groups[]",
		eni + "subnet-id":                                  eniFact + "subnet_id",
		eni + "subnet-ipv4-cidr-block":                     eniFact + "subnet_ipv4_cidr_block",
		eni + "subnet-ipv6-cidr-blocks":                    eniFact + "subnet_ipv6_cidr_blocks[]",
		eni + "vpc-id":                                     eniFact + "vpc_id",
		eni + "vpc-ipv4-cidr-block":                        eniFact + "vpc_ipv4_cidr_block",
		eni + "vpc-ipv4-cidr-blocks":                       eniFact + "vpc_ipv4_cidr_blocks[]",
		eni + "vpc-ipv6-cidr-blocks":                       eniFact + "vpc_ipv6_cidr_blocks[]",
		"/latest/dynamic/fws/instance-monitoring":          "instance_monitoring",
		doc + "accountId":                                  "account_uid",
		doc + "architecture":                               "architecture",
		doc + "billingProducts[]":                          "billing_products[]",
		doc + "devpayProductCodes[]":                       "devpay_product_codes[]",
		doc + "availabilityZone":                           "zone",
		doc + "instanceId":                                 "id",
		doc + "pendingTime":                                "pending_time",
		doc + "region":                                     "region",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		"/latest/dynamic/instance-identity/pkcs7":     signature,
		"/latest/dynamic/instance-identity/signature": signature,
		doc + "imageId":                                                                   "the same value as meta-data/ami-id",
		doc + "instanceType":                                                              "the same value as meta-data/instance-type",
		doc + "kernelId":                                                                  "the same value as meta-data/kernel-id",
		doc + "marketplaceProductCodes[]":                                                 "the same values as meta-data/product-codes",
		doc + "privateIp":                                                                 "the same value as meta-data/local-ipv4",
		doc + "ramdiskId":                                                                 "the same value as meta-data/ramdisk-id",
		doc + "version":                                                                   "the version of the format of the document, not a fact of the host",
		md + "block-device-mapping":                                                       listing,
		md + "events/maintenance/history[].Code":                                          maintenance,
		md + "events/maintenance/history[].Description":                                   maintenance,
		md + "events/maintenance/history[].EventId":                                       maintenance,
		md + "events/maintenance/history[].NotAfter":                                      maintenance,
		md + "events/maintenance/history[].NotBefore":                                     maintenance,
		md + "events/maintenance/history[].State":                                         maintenance,
		md + "events/maintenance/scheduled[].Code":                                        maintenance,
		md + "events/maintenance/scheduled[].Description":                                 maintenance,
		md + "events/maintenance/scheduled[].EventId":                                     maintenance,
		md + "events/maintenance/scheduled[].NotAfter":                                    maintenance,
		md + "events/maintenance/scheduled[].NotBefore":                                   maintenance,
		md + "events/maintenance/scheduled[].State":                                       maintenance,
		md + "iam/security-credentials/example-role.AccessKeyId":                          roleSecret,
		md + "iam/security-credentials/example-role.Code":                                 roleSecret,
		md + "iam/security-credentials/example-role.Expiration":                           roleSecret,
		md + "iam/security-credentials/example-role.LastUpdated":                          roleSecret,
		md + "iam/security-credentials/example-role.SecretAccessKey":                      roleSecret,
		md + "iam/security-credentials/example-role.Token":                                roleSecret,
		md + "iam/security-credentials/example-role.Type":                                 roleSecret,
		md + "identity-credentials/ec2/info.AccountId":                                    "the same value as the accountId of the identity document",
		md + "identity-credentials/ec2/info.Code":                                         credState,
		md + "identity-credentials/ec2/info.LastUpdated":                                  credState,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.AccessKeyId":     identitySecret,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.Code":            identitySecret,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.Expiration":      identitySecret,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.LastUpdated":     identitySecret,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.SecretAccessKey": identitySecret,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.Token":           identitySecret,
		md + "identity-credentials/ec2/security-credentials/ec2-instance.Type":            identitySecret,
		md + "metrics/vhostmd":                                                            "not a fact of the host: the documentation says that it is no longer available",
		md + "public-keys":                                                                "the listing of the keys: the index and the name of each key pair",
		eni + "mac":                                                                       "the same value as the MAC of its path, which " + eniFact + "mac has",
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
			name:    "the documented tree decides each key of the metadata service",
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
			raw, err := os.ReadFile(tt.fixture)
			s.Require().NoError(err)
			var paths map[string]any
			s.Require().NoError(json.Unmarshal(raw, &paths))
			leaves := make(map[string]string, len(paths))
			for path, v := range paths {
				body, ok := v.(string)
				if !ok {
					out, err := json.Marshal(v)
					s.Require().NoError(err)
					body = string(out)
				}
				leaves[metadataBaseURL+path] = body
			}
			keys, err := unmapped.Keys(raw)
			s.Require().NoError(err)
			c := ec2.Key.NewWith(source.Sources{
				HTTP:   sourcetest.Tree(leaves),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), &gohai.Facts{
				DMI: &dmi.Info{BIOS: &dmi.BIOS{Manufacturer: "Amazon EC2"}},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
