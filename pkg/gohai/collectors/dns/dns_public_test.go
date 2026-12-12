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

package dns_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dns"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type DNSPublicTestSuite struct {
	suite.Suite
}

// nmcli is the command line that gives the resolvers of each device of
// NetworkManager.
const nmcli = "nmcli -t -f GENERAL.DEVICE,IP4.DNS,IP6.DNS,IP4.DOMAIN,IP6.DOMAIN device show"

// exitStatusError is the error of a command that ended with this status, as
// *exec.ExitError gives it.
type exitStatusError int

func (e exitStatusError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func (e exitStatusError) ExitCode() int { return int(e) }

func TestDNSPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DNSPublicTestSuite))
}

func (s *DNSPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		family       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			family: "darwin",
			validateFunc: func(c collector.Collector) {
				s.Equal("*dns.darwin", fmt.Sprintf("%T", c))
			},
		},
		{
			name:   "debian dispatches to Linux",
			family: "debian",
			validateFunc: func(c collector.Collector) {
				s.Equal("*dns.linux", fmt.Sprintf("%T", c))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := dns.NewWith(source.Sources{Family: tt.family})
			s.Equal("dns", c.Name())
			s.Equal(collector.CategoryNetwork, c.Category())
			s.False(c.DefaultEnabled())
			s.True(c.Privilege().None)
			s.Empty(c.Privilege().Problem())
			s.Nil(c.Dependencies())
			tt.validateFunc(c)
		})
	}
	s.NotNil(dns.New())
}

func (s *DNSPublicTestSuite) TestContentReads() {
	tests := []struct {
		name   string
		family string
		want   []string
	}{
		{
			name:   "linux reads NetworkManager on a host with no resolved",
			family: family.Debian,
			want:   []string{nmcli},
		},
		{name: "darwin reads nothing more", family: family.Darwin},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := dns.NewWith(source.Sources{Family: tt.family}).(collector.ContentReader)

			s.Equal(tt.want != nil, ok)
			if ok {
				s.Equal(collector.Reads{Commands: tt.want}, c.ContentReads(tt.family))
			}
		})
	}
}

func (s *DNSPublicTestSuite) TestCollect() {
	const resolvConf = "# generated\n; also a comment\nnameserver 10.0.0.2\nnameserver fd00::53\n" +
		"domain old.example\nsearch corp.example example.com\noptions edns0 trust-ad\noptions ndots:2\nbad\n"
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		files        map[string]string
		runner       sourcetest.Commands
		validateFunc func(any, error)
	}{
		{
			name:    "linux: resolv.conf and resolvectl links",
			variant: "linux",
			files: map[string]string{
				"/etc/resolv.conf":                 resolvConf,
				"/run/systemd/resolve/resolv.conf": "",
			},
			runner: sourcetest.Commands{Out: map[string]string{
				"resolvectl dns":    "Global: 1.1.1.1\nLink 2 (eth0): 10.0.0.1 fe80::1%eth0\nLink 3 (wg0):\n",
				"resolvectl domain": "Global:\nLink 2 (eth0): corp.example ~.\n",
			}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"10.0.0.2", "fd00::53"},
					Search:      []string{"corp.example", "example.com"},
					Options:     []string{"edns0", "trust-ad", "ndots:2"},
					Interfaces: map[string]dns.Resolver{
						"eth0": {
							Nameservers: []string{"10.0.0.1", "fe80::1"},
							Domains:     []string{"corp.example", "~."},
						},
						"wg0": {},
					},
					Global: &dns.Resolver{Nameservers: []string{"1.1.1.1"}},
				}, got)
			},
		},
		{
			name:    "linux: DNS over TLS servers lose their port and name, and Global domains are read",
			variant: "linux",
			files:   map[string]string{"/run/systemd/resolve/resolv.conf": ""},
			runner: sourcetest.Commands{Out: map[string]string{
				"resolvectl dns": "Global: 1.1.1.1:853#cloudflare-dns.com [2606:4700::1111]:853#cloudflare-dns.com\n" +
					"Link 2 (eth0): 10.0.0.1:53 fe80::1%eth0\n",
				"resolvectl domain": "Global: ~. corp.example\nLink 2 (eth0):\n",
			}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Interfaces: map[string]dns.Resolver{
						"eth0": {Nameservers: []string{"10.0.0.1", "fe80::1"}},
					},
					Global: &dns.Resolver{
						Nameservers: []string{"1.1.1.1", "2606:4700::1111"},
						Domains:     []string{"~.", "corp.example"},
					},
				}, got)
			},
		},
		{
			name:    "linux: no resolv.conf, and systemd-resolved is not running",
			variant: "linux",
			runner: sourcetest.Commands{Err: map[string]error{
				"resolvectl dns":    errors.New("exit status 1"),
				"resolvectl domain": errors.New("exit status 1"),
			}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{}, got)
			},
		},
		{
			name:    "linux: systemd-resolved runs, but the host has no resolvectl",
			variant: "linux",
			files: map[string]string{
				"/etc/resolv.conf":                 "nameserver 127.0.0.53\n",
				"/run/systemd/resolve/resolv.conf": "",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{Nameservers: []string{"127.0.0.53"}}, got)
			},
		},
		{
			name:    "linux: NetworkManager without systemd-resolved gives the resolvers of each device",
			variant: "linux",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 10.0.0.1\n"},
			runner: sourcetest.Commands{Out: map[string]string{
				nmcli: "GENERAL.DEVICE:eth0\nIP4.DNS[1]:10.0.0.1\nIP4.DNS[2]:10.0.0.2\n" +
					"IP4.DOMAIN[1]:corp.example\nIP6.DNS[1]:fe80::1%eth0\nIP6.DOMAIN[1]:corp.example\n" +
					"IP6.DOMAIN[2]:example.com\n\n" +
					"GENERAL.DEVICE:wg0\nIP4.DNS[1]:fd00::53\n\n" +
					"GENERAL.DEVICE:eth1\nIP4.DNS:\n\nGENERAL.DEVICE:lo\n",
			}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"10.0.0.1"},
					Interfaces: map[string]dns.Resolver{
						"eth0": {
							Nameservers: []string{"10.0.0.1", "10.0.0.2", "fe80::1"},
							Domains:     []string{"corp.example", "example.com"},
						},
						"wg0": {Nameservers: []string{"fd00::53"}},
					},
				}, got)
			},
		},
		{
			name:    "linux: NetworkManager answers when the host has no resolvectl",
			variant: "linux",
			files:   map[string]string{"/run/systemd/resolve/resolv.conf": ""},
			runner: sourcetest.Commands{Out: map[string]string{
				nmcli: "GENERAL.DEVICE:eth0\nIP4.DNS[1]:10.0.0.1\n",
			}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{Interfaces: map[string]dns.Resolver{
					"eth0": {Nameservers: []string{"10.0.0.1"}},
				}}, got)
			},
		},
		{
			name:    "linux: NetworkManager that does not run is not a failed read",
			variant: "linux",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner:  sourcetest.Commands{Err: map[string]error{nmcli: exitStatusError(8)}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{Nameservers: []string{"1.1.1.1"}}, got)
			},
		},
		{
			name:    "linux: nmcli fails, keeps resolv.conf",
			variant: "linux",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner:  sourcetest.Commands{Err: map[string]error{nmcli: exitStatusError(1)}},
			validateFunc: func(got any, err error) {
				s.Require().EqualError(err, "read nmcli device show: exit status 1")
				s.Equal(&dns.Info{Nameservers: []string{"1.1.1.1"}}, got)
			},
		},
		{
			name:    "linux: a cancelled nmcli gives no fact",
			variant: "linux",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner:  sourcetest.Commands{Err: map[string]error{nmcli: context.Canceled}},
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: systemd-resolved runs, and resolvectl fails, keeps resolv.conf",
			variant: "linux",
			files: map[string]string{
				"/run/systemd/resolve/resolv.conf": "",
				"/etc/resolv.conf":                 "nameserver 1.1.1.1\n",
			},
			runner: sourcetest.Commands{Err: map[string]error{
				"resolvectl dns": errors.New("exit status 1"),
			}},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read resolvectl dns")
				info, ok := got.(*dns.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal([]string{"1.1.1.1"}, info.Nameservers)
			},
		},
		{
			name:    "linux: a cancelled resolvectl gives no fact",
			variant: "linux",
			files: map[string]string{
				"/run/systemd/resolve/resolv.conf": "",
				"/etc/resolv.conf":                 "nameserver 1.1.1.1\n",
			},
			runner: sourcetest.Commands{Err: map[string]error{
				"resolvectl dns": context.Canceled,
			}},
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "linux: a resolved runtime directory that cannot be checked keeps resolv.conf",
			variant: "linux",
			files: map[string]string{
				"/run/systemd":     "",
				"/etc/resolv.conf": "nameserver 1.1.1.1\n",
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "stat /run/systemd/resolve")
				info, ok := got.(*dns.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal([]string{"1.1.1.1"}, info.Nameservers)
			},
		},
		{
			name:    "linux: a resolv.conf that cannot be read is an error",
			variant: "linux",
			files:   map[string]string{"/etc/resolv.conf/x": ""},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /etc/resolv.conf")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: scoped resolvers, the first of each interface, and the default resolver as global",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner: sourcetest.Commands{
				Out: map[string]string{"scutil --dns": "DNS configuration\n\n" +
					"resolver #1\n  search domain[0] : ts.example\n  nameserver[0] : 100.100.100.100\n  if_index : 24 (utun6)\n" +
					"  flags    : Supplemental, Request A records\n\n" +
					"resolver #2\n  nameserver[0] : 1.1.1.1\n  if_index : 14 (en0)\n\n" +
					"resolver #3\n  domain   : local\n  nameserver[0] : 224.0.0.251\n\n" +
					"DNS configuration (for scoped queries)\n\n" +
					"resolver #1\n  nameserver[0] : 9.9.9.9\n  if_index : 14 (en0)\n"},
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"1.1.1.1"},
					Interfaces: map[string]dns.Resolver{
						"utun6": {
							Nameservers: []string{"100.100.100.100"},
							Domains:     []string{"ts.example"},
						},
						"en0": {Nameservers: []string{"1.1.1.1"}},
					},
					Global: &dns.Resolver{Nameservers: []string{"1.1.1.1"}},
				}, got)
			},
		},
		{
			name:    "darwin: a per-domain first resolver is not the global one",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner: sourcetest.Commands{
				Out: map[string]string{"scutil --dns": "DNS configuration\n\n" +
					"resolver #1\n  domain   : local\n  nameserver[0] : 224.0.0.251\n\n" +
					"resolver #2\n  nameserver[0] : 1.1.1.1\n"},
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"1.1.1.1"},
					Global:      &dns.Resolver{Nameservers: []string{"1.1.1.1"}},
				}, got)
			},
		},
		{
			name:    "darwin: a scoped resolver is never the global one",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner: sourcetest.Commands{
				Out: map[string]string{
					"scutil --dns": "DNS configuration (for scoped queries)\n\n" +
						"resolver #1\n  nameserver[0] : 9.9.9.9\n  if_index : 14 (en0)\n",
				},
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"1.1.1.1"},
					Interfaces:  map[string]dns.Resolver{"en0": {Nameservers: []string{"9.9.9.9"}}},
				}, got)
			},
		},
		{
			name:    "darwin: scutil fails, keeps resolv.conf",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner:  sourcetest.Commands{Err: map[string]error{"scutil --dns": errors.New("boom")}},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read scutil --dns")
				info, ok := got.(*dns.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal([]string{"1.1.1.1"}, info.Nameservers)
			},
		},
		{
			name:    "darwin: a cancelled scutil gives no fact",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			runner:  sourcetest.Commands{Err: map[string]error{"scutil --dns": context.Canceled}},
			validateFunc: func(got any, err error) {
				s.Require().ErrorIs(err, context.Canceled)
				s.Exactly(nil, got)
			},
		},
		{
			name:    "darwin: no scutil on the host",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf": "nameserver 1.1.1.1\n"},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{Nameservers: []string{"1.1.1.1"}}, got)
			},
		},
		{
			name:    "darwin: a resolv.conf that cannot be read is an error",
			variant: "darwin",
			files:   map[string]string{"/etc/resolv.conf/x": ""},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /etc/resolv.conf")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "ubuntu-24.04: resolved stub, resolv.conf and resolvectl links",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				// A link that resolvectl lists with no value has an empty
				// resolver, and the zone of a link-local server is gone.
				s.Equal(&dns.Info{
					Nameservers: []string{"127.0.0.53"},
					Search:      []string{"redacted1"},
					Options:     []string{"edns0", "trust-ad"},
					Interfaces: map[string]dns.Resolver{
						"enp0s1": {
							Nameservers: []string{"192.0.2.1", "2001:db8::1"},
							Domains:     []string{"redacted1"},
						},
						"docker0": {},
						"osapi0":  {},
					},
				}, got)
			},
		},
		{
			name:    "debian-13: a search of the root domain, and a link with no domain",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"127.0.0.53"},
					Search:      []string{"."},
					Options:     []string{"edns0", "trust-ad"},
					Interfaces: map[string]dns.Resolver{
						"enp0s1":  {Nameservers: []string{"192.0.2.1", "2001:db8::1"}},
						"docker0": {},
					},
				}, got)
			},
		},
		{
			name:    "fedora-42: resolved stub, resolv.conf and resolvectl links",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&dns.Info{
					Nameservers: []string{"127.0.0.53"},
					Search:      []string{"redacted1"},
					Options:     []string{"edns0", "trust-ad"},
					Interfaces: map[string]dns.Resolver{
						"enp0s1": {
							Nameservers: []string{"192.0.2.1", "2001:db8::1"},
							Domains:     []string{"redacted1"},
						},
						"docker0": {},
					},
				}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: no resolved, resolv.conf and the links of NetworkManager",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				// resolv.conf keeps the zone of a link-local server.
				s.Equal(&dns.Info{
					Nameservers: []string{"192.0.2.1", "2001:db8::1%eth0"},
					Search:      []string{"redacted1"},
					Interfaces: map[string]dns.Resolver{
						"eth0": {
							Nameservers: []string{"192.0.2.1", "2001:db8::1"},
							Domains:     []string{"redacted1"},
						},
					},
				}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			fs := sourcetest.FS(s.T(), tt.files)
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = dns.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = dns.NewWith(
					source.Sources{Family: family.Debian, FS: fs, Exec: tt.runner.Runner(s.T())},
				)
			case "darwin":
				c = dns.NewWith(
					source.Sources{Family: family.Darwin, FS: fs, Exec: tt.runner.Runner(s.T())},
				)
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
