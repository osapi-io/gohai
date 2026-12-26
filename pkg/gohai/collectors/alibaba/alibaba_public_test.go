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

package alibaba_test

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/alibaba"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

func aliPrior() collector.FactReader {
	return &gohai.Facts{
		DMI: &dmi.Info{Product: &dmi.Product{VendorName: "Alibaba Cloud"}},
	}
}

// treeResponses mirrors Alibaba's metadata tree. Paths ending with "/"
// are directory listings (newline-separated children); others are
// leaves. Matches what Ohai's fetch_metadata would encounter.
var treeResponses = map[string]string{
	"/":                                                     "meta-data/\nuser-data",
	"/meta-data/":                                           "hostname\ninstance-id\nregion-id\nzone-id\nimage-id\ninstance/\nmac\nprivate-ipv4\neipv4\nvpc-id\nvpc-cidr-block\nvswitch-id\nvswitch-cidr-block\nserial-number\nnetwork-type\nowner-account-id\nsource-address\ndns-conf/\nntp-conf/\nram/\nimage/\ntags/\ndisks/\nnetwork/\npublic-keys/",
	"/meta-data/hostname":                                   "prod-1",
	"/meta-data/instance-id":                                "i-abc",
	"/meta-data/region-id":                                  "cn-hangzhou",
	"/meta-data/zone-id":                                    "cn-hangzhou-b",
	"/meta-data/image-id":                                   "img-1",
	"/meta-data/instance/":                                  "instance-type\ninstance-name\nmax-netbw-ingress\nmax-netbw-egress\nvirtualization-solution\nvirtualization-solution-version\nspot/\ninstance-type-spec/",
	"/meta-data/instance/instance-type":                     "ecs.g6.large",
	"/meta-data/instance/instance-name":                     "prod-1",
	"/meta-data/instance/max-netbw-ingress":                 "1048576",
	"/meta-data/instance/max-netbw-egress":                  "2097152",
	"/meta-data/instance/virtualization-solution":           "ECS Virt",
	"/meta-data/instance/virtualization-solution-version":   "build123",
	"/meta-data/instance/spot/":                             "termination-time",
	"/meta-data/instance/spot/termination-time":             "2026-04-15T21:00:00Z",
	"/meta-data/mac":                                        "00:16:3e:00:00:01",
	"/meta-data/private-ipv4":                               "172.16.0.5",
	"/meta-data/eipv4":                                      "47.1.2.3",
	"/meta-data/vpc-id":                                     "vpc-1",
	"/meta-data/vpc-cidr-block":                             "172.16.0.0/16",
	"/meta-data/vswitch-id":                                 "vsw-1",
	"/meta-data/vswitch-cidr-block":                         "172.16.0.0/24",
	"/meta-data/serial-number":                              "sn-xyz",
	"/meta-data/network-type":                               "vpc",
	"/meta-data/owner-account-id":                           "12345678901234567",
	"/meta-data/source-address":                             "http://mirrors.cloud.aliyuncs.com",
	"/meta-data/dns-conf/":                                  "nameservers",
	"/meta-data/dns-conf/nameservers":                       "100.100.2.136 100.100.2.138",
	"/meta-data/ntp-conf/":                                  "ntp-servers",
	"/meta-data/ntp-conf/ntp-servers":                       "ntp1.aliyun.com ntp2.aliyun.com",
	"/meta-data/ram/":                                       "security-credentials/",
	"/meta-data/ram/security-credentials/":                  "ecs-default",
	"/meta-data/image/":                                     "market-place/",
	"/meta-data/image/market-place/":                        "product-code\ncharge-type",
	"/meta-data/image/market-place/product-code":            "cmjj00001234",
	"/meta-data/image/market-place/charge-type":             "PrePaid",
	"/meta-data/tags/":                                      "instance/",
	"/meta-data/tags/instance/":                             "env\nrole\ncount\nspot",
	"/meta-data/tags/instance/env":                          "prod",
	"/meta-data/tags/instance/role":                         "web",
	"/meta-data/tags/instance/count":                        "3",
	"/meta-data/tags/instance/spot":                         "true",
	"/meta-data/disks/":                                     "bp1abc/",
	"/meta-data/disks/bp1abc/":                              "id\nname",
	"/meta-data/disks/bp1abc/id":                            "d-bp1abc",
	"/meta-data/disks/bp1abc/name":                          "root-disk",
	"/meta-data/network/":                                   "interfaces/",
	"/meta-data/network/interfaces/":                        "macs/",
	"/meta-data/network/interfaces/macs/":                   "00:16:3e:00:00:01/",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/": "network-interface-id\nprimary-ip-address\nprivate-ipv4s\nipv4-prefixes\nnetmask\ngateway\nvpc-id\nvpc-cidr-block\nvpc-ipv6-cidr-blocks\nvswitch-id\nvswitch-cidr-block\nvswitch-ipv6-cidr-block\nipv6s\nipv6-prefixes\nipv6-gateway\nipv4-associations/",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/network-interface-id":    "eni-bp1-primary",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/primary-ip-address":      "172.16.0.5",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/private-ipv4s":           "172.16.0.5,172.16.0.6",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/netmask":                 "255.255.255.0",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/gateway":                 "172.16.0.1",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/vpc-id":                  "vpc-1",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/vpc-cidr-block":          "172.16.0.0/16",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/vswitch-id":              "vsw-1",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/vswitch-cidr-block":      "172.16.0.0/24",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/ipv6s":                   "2001:db8::1,2001:db8::2",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/ipv6-gateway":            "2001:db8::",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/ipv4-prefixes":           "172.16.1.0/28",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/vpc-ipv6-cidr-blocks":    "2001:db8::/56",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/vswitch-ipv6-cidr-block": "2001:db8::/64",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/ipv6-prefixes":           "2001:db8:0:0:1::/80",

	// The type limits of the instance, the public key of each key pair, and
	// the elastic IP associations of an ENI.
	"/meta-data/instance/instance-type-spec/":                                              "max-connections\nmax-netpps",
	"/meta-data/instance/instance-type-spec/max-connections":                               "250000",
	"/meta-data/instance/instance-type-spec/max-netpps":                                    "1000000",
	"/meta-data/public-keys/":                                                              "skp-example0000002/\nskp-example0000001/",
	"/meta-data/public-keys/skp-example0000001/":                                           "openssh-key",
	"/meta-data/public-keys/skp-example0000001/openssh-key":                                "ssh-ed25519 AAAAexample1 alice@example.com",
	"/meta-data/public-keys/skp-example0000002/":                                           "openssh-key",
	"/meta-data/public-keys/skp-example0000002/openssh-key":                                "ssh-ed25519 AAAAexample2 bob@example.com",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/ipv4-associations/":              "198.51.100.20",
	"/meta-data/network/interfaces/macs/00:16:3e:00:00:01/ipv4-associations/198.51.100.20": "192.0.2.10",

	// /user-data is served but should be excluded from the walk.
	"/user-data": "#!/bin/bash\\necho secret",
}

type AlibabaPublicTestSuite struct {
	suite.Suite
}

func TestAlibabaPublicTestSuite(t *testing.T) {
	suite.Run(t, new(AlibabaPublicTestSuite))
}

func (s *AlibabaPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the alibaba cloud collector, opt-in, after dmi",
			validateFunc: func(c collector.Collector) {
				s.Equal("alibaba", c.Name())
				s.Equal(collector.CategoryCloud, c.Category())
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Equal([]string{"dmi"}, c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(alibaba.Key.NewWith(source.Sources{}))
		})
	}
}

// serve wires the canned tree into an http.HandlerFunc. Paths absent
// from the map return 404 so tests exercise the tolerate-missing
// branches of walk.
func serve(
	tree map[string]string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := tree[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}
}

func (s *AlibabaPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		prior        collector.FactReader
		family       string // the host's family; "" is debian
		tree         map[string]string
		handler      http.HandlerFunc // overrides tree when set
		closed       bool
		cancelAfter  int           // cancel the context once the server answered this many requests
		timeout      time.Duration // the collector's walk timeout; zero is WalkTimeout
		wantErr      string        // the error Collect returns; "" is none
		validateFunc func(any, []string)
	}{
		{
			name:    "a dmi fact that is not a *dmi.Info is an error",
			prior:   priorOf(s.T(), map[string]any{"dmi": "not a fact"}),
			wantErr: "read the fact of dmi: a string, not a *dmi.Info",
		},
		{
			name: "a listed name that would change the request path is skipped",
			tree: func() map[string]string {
				m := maps.Clone(treeResponses)
				m["/meta-data/"] = "hostname\ninstance-id\n../\nevil?x=1\nx y\nregion-id"
				return m
			}(),
			validateFunc: func(out any, paths []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("i-abc", info.ID)
				s.Equal("cn-hangzhou", info.Region)
				for _, p := range paths {
					s.NotContains(p, "..")
					s.NotContains(p, "evil")
					s.NotContains(p, "x y")
				}
			},
		},
		{
			name: "happy path populates every typed field + skips user-data",
			tree: treeResponses,
			validateFunc: func(out any, paths []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal(&alibaba.Info{
					ID:                            "i-abc",
					Name:                          "prod-1",
					Type:                          "ecs.g6.large",
					Hostname:                      "prod-1",
					ImageID:                       "img-1",
					SerialNumber:                  "sn-xyz",
					NetworkType:                   "vpc",
					AccountUID:                    "12345678901234567",
					SourceAddress:                 "http://mirrors.cloud.aliyuncs.com",
					Region:                        "cn-hangzhou",
					Zone:                          "cn-hangzhou-b",
					VirtualizationSolution:        "ECS Virt",
					VirtualizationSolutionVersion: "build123",
					SpotTerminationTime:           "2026-04-15T21:00:00Z",
					MAC:                           "00:16:3e:00:00:01",
					PrivateIPv4:                   "172.16.0.5",
					PublicIPv4:                    "47.1.2.3",
					VPCID:                         "vpc-1",
					VPCCIDRBlock:                  "172.16.0.0/16",
					VSwitchID:                     "vsw-1",
					VSwitchCIDR:                   "172.16.0.0/24",
					Nameservers:                   []string{"100.100.2.136", "100.100.2.138"},
					NTPServers:                    []string{"ntp1.aliyun.com", "ntp2.aliyun.com"},
					NetworkInterfaces: map[string]alibaba.NetworkInterface{
						"00:16:3e:00:00:01": {
							NetworkInterfaceID:   "eni-bp1-primary",
							PrimaryIPAddress:     "172.16.0.5",
							PrivateIPv4s:         []string{"172.16.0.5", "172.16.0.6"},
							IPv4Prefixes:         []string{"172.16.1.0/28"},
							Netmask:              "255.255.255.0",
							Gateway:              "172.16.0.1",
							VPCID:                "vpc-1",
							VPCCIDRBlock:         "172.16.0.0/16",
							VPCIPv6CIDRBlocks:    []string{"2001:db8::/56"},
							VSwitchID:            "vsw-1",
							VSwitchCIDRBlock:     "172.16.0.0/24",
							VSwitchIPv6CIDRBlock: "2001:db8::/64",
							IPv6s:                []string{"2001:db8::1", "2001:db8::2"},
							IPv6Prefixes:         []string{"2001:db8:0:0:1::/80"},
							IPv6Gateway:          "2001:db8::",
							IPv4Associations:     map[string]string{"198.51.100.20": "192.0.2.10"},
						},
					},
					MaxBandwidthIngress: 1048576,
					MaxBandwidthEgress:  2097152,
					MaxConnections:      250000,
					MaxPacketsPerSecond: 1000000,
					PublicKeys: []string{
						"ssh-ed25519 AAAAexample1 alice@example.com",
						"ssh-ed25519 AAAAexample2 bob@example.com",
					},
					RAMRoleName: "ecs-default",
					Disks: map[string]alibaba.Disk{
						"bp1abc": {ID: "d-bp1abc", Name: "root-disk"},
					},
					Marketplace: &alibaba.Marketplace{
						ProductCode: "cmjj00001234",
						ChargeType:  "PrePaid",
					},
					Tags: map[string]string{
						"env": "prod", "role": "web", "count": "3", "spot": "true",
					},
				}, info)

				s.NotContains(paths, "/user-data")
			},
		},
		{
			name:   "macOS with no dmi fact is not Alibaba: no request",
			family: "darwin",
			prior:  &gohai.Facts{},
			tree:   treeResponses,
			validateFunc: func(out any, paths []string) {
				s.Exactly(nil, out)
				s.Empty(paths)
			},
		},
		{
			name:  "dmi with no product table is not Alibaba: no request",
			prior: &gohai.Facts{DMI: &dmi.Info{}},
			tree:  treeResponses,
			validateFunc: func(out any, paths []string) {
				s.Exactly(nil, out)
				s.Empty(paths)
			},
		},
		{
			name: "the role name comes from the listing of security-credentials, and the walk reads no path below it",
			tree: map[string]string{
				"/":                                    "meta-data/",
				"/meta-data/":                          "ram/",
				"/meta-data/ram/":                      "security-credentials/",
				"/meta-data/ram/security-credentials/": "ecs-default",
				"/meta-data/ram/security-credentials/ecs-default": `{"AccessKeySecret":"s"}`,
			},
			validateFunc: func(out any, paths []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("ecs-default", info.RAMRoleName)
				for _, p := range paths {
					if strings.Contains(p, "security-credentials") {
						s.Equal("/meta-data/ram/security-credentials/", p)
					}
				}
			},
		},
		{
			name: "a role listing that is more than MaxBody is an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					_, _ = w.Write([]byte("meta-data/"))
				case "/meta-data/":
					_, _ = w.Write([]byte("ram/"))
				case "/meta-data/ram/":
					_, _ = w.Write([]byte("security-credentials/"))
				default:
					_, _ = w.Write([]byte(strings.Repeat("x", cloudmetadata.MaxBody+1)))
				}
			},
			wantErr: "read alibaba metadata /meta-data/ram/security-credentials/: ",
		},
		{
			name: "a role listing with no safe name gives no role name",
			tree: map[string]string{
				"/":                                    "meta-data/",
				"/meta-data/":                          "ram/",
				"/meta-data/ram/":                      "security-credentials/",
				"/meta-data/ram/security-credentials/": "../",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Empty(info.RAMRoleName)
			},
		},
		{
			name: "public-ipv4 is the public address, before eipv4",
			tree: map[string]string{
				"/":                      "meta-data/",
				"/meta-data/":            "public-ipv4\neipv4",
				"/meta-data/public-ipv4": "192.0.2.20",
				"/meta-data/eipv4":       "192.0.2.21",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("192.0.2.20", info.PublicIPv4)
			},
		},
		{
			name: "a directory that lists itself stops at the request limit, as an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/":
					_, _ = w.Write([]byte("meta-data/"))
				case r.URL.Path == "/meta-data/hostname":
					_, _ = w.Write([]byte("h"))
				case strings.HasSuffix(r.URL.Path, "/"):
					_, _ = w.Write([]byte("hostname\nloop/\nloop2/"))
				default:
					_, _ = w.Write([]byte("x"))
				}
			},
			wantErr: "request limit reached",
		},
		{
			name: "a walk that outlives its timeout is an error",
			// The server never answers, so only the walk's deadline can end
			// the collection.
			handler: func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			timeout: time.Millisecond,
			wantErr: "context deadline exceeded",
		},
		{
			name:        "a context that ends during the walk is an error",
			tree:        treeResponses,
			cancelAfter: 3,
			wantErr:     "context canceled",
		},
		{
			name: "a root listing that is more than MaxBody is an error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(strings.Repeat("x", cloudmetadata.MaxBody+1)))
			},
			wantErr: "read alibaba metadata /: ",
		},
		{
			name: "a leaf that is more than MaxBody is an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					_, _ = w.Write([]byte("meta-data/"))
				case "/meta-data/":
					_, _ = w.Write([]byte("hostname"))
				default:
					_, _ = w.Write([]byte(strings.Repeat("x", cloudmetadata.MaxBody+1)))
				}
			},
			wantErr: "read alibaba metadata /meta-data/hostname: ",
		},

		{
			name: "dmi says not Alibaba short-circuits",
			prior: &gohai.Facts{
				DMI: &dmi.Info{Product: &dmi.Product{VendorName: "Dell Inc."}},
			},
			tree: treeResponses,
			validateFunc: func(out any, paths []string) {
				s.Empty(paths)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "no dmi in prior fails open",
			prior: &gohai.Facts{},
			tree:  treeResponses,
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("i-abc", info.ID)
			},
		},
		{
			name: "first-probe 404 drops silently",
			tree: map[string]string{},
			validateFunc: func(out any, _ []string) {
				s.Exactly(nil, out)
			},
		},
		{
			name:   "connection refused drops silently",
			closed: true,
			validateFunc: func(out any, _ []string) {
				s.Exactly(nil, out)
			},
		},
		{
			name: "subdir fetch error is tolerated",
			tree: map[string]string{
				"/":                   "meta-data/",
				"/meta-data/":         "hostname\nbroken-subdir/",
				"/meta-data/hostname": "only-me",
				// /meta-data/broken-subdir/ intentionally absent → 404
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("only-me", info.Hostname)
			},
		},
		{
			name: "leaf fetch error is tolerated",
			tree: map[string]string{
				"/":                   "meta-data/",
				"/meta-data/":         "hostname\nmissing",
				"/meta-data/hostname": "prod-1",
				// /meta-data/missing intentionally absent → 404
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("prod-1", info.Hostname)
			},
		},
		{
			name: "empty dns-conf produces nil nameservers",
			tree: map[string]string{
				"/":                               "meta-data/",
				"/meta-data/":                     "hostname\ndns-conf/",
				"/meta-data/hostname":             "h",
				"/meta-data/dns-conf/":            "nameservers",
				"/meta-data/dns-conf/nameservers": "   ",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Nil(info.Nameservers)
			},
		},
		{
			name: "empty ntp-servers produces nil NTPServers",
			tree: map[string]string{
				"/":                               "meta-data/",
				"/meta-data/":                     "hostname\nntp-conf/",
				"/meta-data/hostname":             "h",
				"/meta-data/ntp-conf/":            "ntp-servers",
				"/meta-data/ntp-conf/ntp-servers": "",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Nil(info.NTPServers)
			},
		},
		{
			name: "tree without meta-data directory returns empty typed fields",
			tree: map[string]string{
				"/":                 "some-other-dir/",
				"/some-other-dir/":  "x",
				"/some-other-dir/x": "y",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Empty(info.ID)
				s.Empty(info.Hostname)
			},
		},
		{
			name: "wrong-typed sub-objects for canonical sections are tolerated",
			tree: map[string]string{
				"/":                   "meta-data/",
				"/meta-data/":         "hostname\ninstance\ndns-conf\nntp-conf\nram\nimage\ntags\ndisks\nnetwork",
				"/meta-data/hostname": "h",
				"/meta-data/instance": `"not-a-map"`,
				"/meta-data/dns-conf": `"neither"`,
				"/meta-data/ntp-conf": `"nor"`,
				"/meta-data/ram":      `"nope"`,
				"/meta-data/image":    `"not-a-map"`,
				"/meta-data/tags":     `"not-a-map"`,
				"/meta-data/disks":    `"not-a-map"`,
				"/meta-data/network":  `"not-a-map"`,
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("h", info.Hostname)
				s.Empty(info.Type)
				s.Nil(info.Nameservers)
				s.Nil(info.NTPServers)
				s.Empty(info.RAMRoleName)
				s.Nil(info.Marketplace)
				s.Empty(info.Tags)
				s.Empty(info.Disks)
				s.Empty(info.NetworkInterfaces)
			},
		},
		{
			name: "empty marketplace / empty tags / non-map disk / non-map eni tolerated",
			tree: map[string]string{
				"/":                              "meta-data/",
				"/meta-data/":                    "image/\ntags/\ndisks/\nnetwork/",
				"/meta-data/image/":              "market-place/",
				"/meta-data/image/market-place/": "product-code",
				"/meta-data/image/market-place/product-code": "",
				"/meta-data/tags/":                           "instance/",
				"/meta-data/tags/instance/":                  "",
				"/meta-data/disks/":                          "bad",
				"/meta-data/disks/bad":                       `"not-a-map"`,
				"/meta-data/network/":                        "interfaces/",
				"/meta-data/network/interfaces/":             "macs/",
				"/meta-data/network/interfaces/macs/":        "aa:bb",
				"/meta-data/network/interfaces/macs/aa:bb":   `"not-a-map"`,
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				// Empty marketplace (no product code, no charge type)
				// does not populate the sub-struct.
				s.Nil(info.Marketplace)
				// Empty tags map → no tags struct populated.
				s.Empty(info.Tags)
				// Non-map disk value is skipped but zero map → empty.
				s.Empty(info.Disks)
				// Non-map ENI value is skipped.
				s.Empty(info.NetworkInterfaces)
			},
		},
		{
			name: "a tag key and a disk serial keep their dashes",
			tree: map[string]string{
				"/":                                    "meta-data/",
				"/meta-data/":                          "tags/\ndisks/",
				"/meta-data/tags/":                     "instance/",
				"/meta-data/tags/instance/":            "cost-center",
				"/meta-data/tags/instance/cost-center": "cc-1",
				"/meta-data/disks/":                    "bp1-abc/",
				"/meta-data/disks/bp1-abc/":            "id\nname",
				"/meta-data/disks/bp1-abc/id":          "d-bp1abc",
				"/meta-data/disks/bp1-abc/name":        "root-disk",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"cost-center": "cc-1"}, info.Tags)
				s.Equal(map[string]alibaba.Disk{
					"bp1-abc": {ID: "d-bp1abc", Name: "root-disk"},
				}, info.Disks)
			},
		},
		{
			name: "a tag key with + = , @ is kept, and a disk name with @ is not read",
			tree: map[string]string{
				"/":                         "meta-data/",
				"/meta-data/":               "tags/\ndisks/",
				"/meta-data/tags/":          "instance/",
				"/meta-data/tags/instance/": "team@example.com+a=b,c\n../x",
				"/meta-data/tags/instance/team@example.com+a=b,c": "platform",
				"/meta-data/disks/":           "bp1@abc/",
				"/meta-data/disks/bp1@abc/":   "id",
				"/meta-data/disks/bp1@abc/id": "d-bp1abc",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal(map[string]string{"team@example.com+a=b,c": "platform"}, info.Tags)
				s.Empty(info.Disks)
			},
		},
		{
			name: "a numeric leaf keeps its digits",
			tree: map[string]string{
				"/":                      "meta-data/",
				"/meta-data/":            "instance-id",
				"/meta-data/instance-id": `123`,
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("123", info.ID)
			},
		},
		{
			name: "empty listing lines are skipped",
			tree: map[string]string{
				"/":                   "\n\nmeta-data/\n",
				"/meta-data/":         "\nhostname\n\n",
				"/meta-data/hostname": "h",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("h", info.Hostname)
			},
		},
		{
			name: "instance sub-map without bandwidth fields hits intVal miss branch",
			tree: map[string]string{
				"/":                                 "meta-data/",
				"/meta-data/":                       "instance/",
				"/meta-data/instance/":              "instance-type",
				"/meta-data/instance/instance-type": "ecs.g6.large",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Equal("ecs.g6.large", info.Type)
				s.Equal(int64(0), info.MaxBandwidthIngress)
				s.Equal(int64(0), info.MaxBandwidthEgress)
			},
		},
		{
			name: "network interface whitespace-separated ipv4s parse",
			tree: map[string]string{
				"/":                                   "meta-data/",
				"/meta-data/":                         "network/",
				"/meta-data/network/":                 "interfaces/",
				"/meta-data/network/interfaces/":      "macs/",
				"/meta-data/network/interfaces/macs/": "aa:bb/",
				"/meta-data/network/interfaces/macs/aa:bb/":              "private-ipv4s",
				"/meta-data/network/interfaces/macs/aa:bb/private-ipv4s": "10.0.0.1 10.0.0.2",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Require().Len(info.NetworkInterfaces, 1)
				s.Equal(
					[]string{"10.0.0.1", "10.0.0.2"},
					info.NetworkInterfaces["aa:bb"].PrivateIPv4s,
				)
			},
		},
		{
			name: "network interface empty ipv4s stays nil",
			tree: map[string]string{
				"/":                                   "meta-data/",
				"/meta-data/":                         "network/",
				"/meta-data/network/":                 "interfaces/",
				"/meta-data/network/interfaces/":      "macs/",
				"/meta-data/network/interfaces/macs/": "aa:bb/",
				"/meta-data/network/interfaces/macs/aa:bb/":              "private-ipv4s",
				"/meta-data/network/interfaces/macs/aa:bb/private-ipv4s": "   ",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Require().Len(info.NetworkInterfaces, 1)
				s.Nil(info.NetworkInterfaces["aa:bb"].PrivateIPv4s)
			},
		},
		{
			name: "network interface only-commas ipv4s collapses to nil",
			tree: map[string]string{
				"/":                                   "meta-data/",
				"/meta-data/":                         "network/",
				"/meta-data/network/":                 "interfaces/",
				"/meta-data/network/interfaces/":      "macs/",
				"/meta-data/network/interfaces/macs/": "aa:bb/",
				"/meta-data/network/interfaces/macs/aa:bb/":              "private-ipv4s",
				"/meta-data/network/interfaces/macs/aa:bb/private-ipv4s": ",, ,",
			},
			validateFunc: func(out any, _ []string) {
				info, ok := out.(*alibaba.Info)
				s.Require().True(ok)
				s.Nil(info.NetworkInterfaces["aa:bb"].PrivateIPv4s)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// The handler runs on the server's goroutines, so the paths
			// that it records are behind a lock.
			var mu sync.Mutex
			var paths []string
			h := tt.handler
			if h == nil {
				h = serve(tt.tree)
			}
			// The collector asks for /2016-01-01/...; the handler serves the paths
			// under it.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			srv := httptest.NewServer(http.StripPrefix("/2016-01-01", http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					mu.Lock()
					paths = append(paths, r.URL.Path)
					n := len(paths)
					mu.Unlock()
					h(w, r)
					if tt.cancelAfter > 0 && n == tt.cancelAfter {
						cancel()
					}
				},
			)))
			if tt.closed {
				srv.Close()
			} else {
				defer srv.Close()
			}

			c := alibaba.Key.NewWith(
				source.Sources{
					HTTP:   sourcetest.Server(srv.URL),
					Family: cmp.Or(tt.family, "debian"),
				},
			)

			prior := tt.prior
			if prior == nil {
				prior = aliPrior()
			}
			if tt.timeout > 0 {
				defer alibaba.SetTimeout(tt.timeout)()
			}
			out, err := c.Collect(ctx, prior)
			if tt.wantErr != "" {
				s.ErrorContains(err, tt.wantErr)
				s.Exactly(nil, out)

				return
			}
			s.Require().NoError(err)

			mu.Lock()
			defer mu.Unlock()
			tt.validateFunc(out, paths)
		})
	}
}

// priorOf is a prior that gives the fact of each collector by its name,
// such as a value that is not the type of the collector.
func priorOf(
	t *testing.T,
	facts map[string]any,
) collector.FactReader {
	m := mocks.NewMockFactReader(gomock.NewController(t))
	m.EXPECT().
		Fact(gomock.Any()).
		DoAndReturn(func(k collector.Key) (any, bool) {
			v, ok := facts[k.Name()]

			return v, ok
		}).
		AnyTimes()

	return m
}
