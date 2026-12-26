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

package openstack_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/openstack"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source of openstack is the metadata service of Nova: the
// EC2-compatible tree under /latest/meta-data/, and the document
// /openstack/latest/meta_data.json. The fixture,
// testdata/documented/metadata.json, has each path and each key of the
// document that this page of the Nova documentation lists, with example
// values, not the values of an instance:
//
//   - https://docs.openstack.org/nova/latest/user/metadata.html
//
// A key of the fixture is a path, and its value is the body of the path. A
// JSON body is a JSON value, so each of its keys is a key of the source. A
// key of a map, such as a name in public_keys, has one example. The listing
// of public-keys/ is a leaf, because Nova answers it with "<index>=<name>".

// metadataBaseURL is the address of the metadata service.
const metadataBaseURL = "http://169.254.169.254"

// The prefixes of the keys of the source.
const (
	md   = "/latest/meta-data/"
	nova = "/openstack/latest/meta_data.json."
)

var (
	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		md + "ami-id":                      "image_id",
		md + "hostname":                    "hostname",
		md + "instance-id":                 "id",
		md + "instance-type":               "type",
		md + "kernel-id":                   "kernel_id",
		md + "local-hostname":              "local_hostname",
		md + "local-ipv4":                  "local_ipv4",
		md + "placement/availability-zone": "zone",
		md + "public-hostname":             "public_hostname",
		md + "public-ipv4":                 "public_ipv4",
		md + "ramdisk-id":                  "ramdisk_id",
		md + "reservation-id":              "reservation_id",
		md + "security-groups":             "security_groups[]",
		nova + "availability_zone":         "zone",
		nova + "devices[].address":         "devices[].address",
		nova + "devices[].bus":             "devices[].bus",
		nova + "devices[].path":            "devices[].path",
		nova + "devices[].serial":          "devices[].serial",
		nova + "devices[].tags[]":          "devices[].tags[]",
		nova + "devices[].type":            "devices[].type",
		nova + "hostname":                  "hostname",
		nova + "launch_index":              "launch_index",
		nova + "name":                      "name",
		nova + "project_id":                "project_uid",
		nova + "public_keys.example-key":   "public_keys.example-key",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{
		md + "ami-launch-index":          "the same value as launch_index of meta_data.json",
		md + "ami-manifest-path":         "to map in phase 2: ami_manifest_path, as ec2 has it",
		md + "block-device-mapping/ami":  "to map in phase 2: block_device_mapping.ami, as ec2 has it",
		md + "instance-action":           "to map in phase 2: instance_action, as ec2 has it",
		md + "public-keys/":              "the listing of the keys: the index and the name of each key",
		md + "public-keys/0/openssh-key": "the same value as public_keys of meta_data.json",
		"/latest/user-data":              "secret: the user data of the instance, which can hold secrets",
		nova + "devices[].mac":           "to map in phase 2: devices[].mac",
		nova + "keys[].data":             "the same value as public_keys of meta_data.json",
		nova + "keys[].name":             "the same value as the name of the key in public_keys",
		nova + "keys[].type":             "to map in phase 2: the type of each public key, ssh or x509",
		nova + "meta.role":               "to map in phase 2: meta.role, a property that the user gives the instance",
		nova + "random_seed":             "secret: random data that seeds the random number generator of the instance",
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
			c := openstack.NewWith(source.Sources{
				HTTP:   sourcetest.Tree(leaves),
				FS:     sourcetest.FS(s.T(), nil),
				Family: family.Debian,
			})
			got, err := c.Collect(context.Background(), collector.PriorResults{
				"dmi": &dmi.Info{Product: &dmi.Product{Name: "OpenStack Nova"}},
			})
			tt.validateFunc(keys, got, err)
		})
	}
}
