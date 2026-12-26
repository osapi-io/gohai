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

package linode_test

import (
	"cmp"
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/hostname"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/linode"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// ubuntuApt is a sources.list that does not name linode.
const ubuntuApt = "deb http://archive.ubuntu.com/ubuntu focal main"

// linodeApt is a sources.list with Linode's mirror.
var linodeApt = map[string]string{
	"/etc/apt/sources.list": "deb http://mirrors.linode.com/ focal main",
}

type LinodePublicTestSuite struct {
	suite.Suite
}

func TestLinodePublicTestSuite(t *testing.T) {
	suite.Run(t, new(LinodePublicTestSuite))
}

func (s *LinodePublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the linode cloud collector, opt-in, after dmi and hostname",
			validateFunc: func(c collector.Collector) {
				s.Equal("linode", c.Name())
				s.Equal(collector.CategoryCloud, c.Category())
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Equal([]string{"dmi", "hostname"}, c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(linode.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *LinodePublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		family       string // the host's family; zero is debian
		files        map[string]string
		prior        collector.FactReader
		ip           string // the output of ip -o -4 addr show
		ipErr        error
		noIP         bool
		noFiles      bool
		validateFunc func(any, error)
	}{
		{
			name:  "a dmi fact that is not a *dmi.Info is an error",
			prior: priorOf(s.T(), map[string]any{"dmi": "not a fact"}),
			validateFunc: func(out any, err error) {
				s.Nil(out)
				s.EqualError(err, "read the fact of dmi: a string, not a *dmi.Info")
			},
		},
		{
			name:  "a hostname fact that is not a *hostname.Info is an error",
			prior: priorOf(s.T(), map[string]any{"hostname": "not a fact"}),
			validateFunc: func(out any, err error) {
				s.Nil(out)
				s.EqualError(err, "read the fact of hostname: a string, not a *hostname.Info")
			},
		},
		{
			name:   "macOS with no dmi fact is not a Linode",
			family: family.Darwin,
			files:  linodeApt,
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "myhost.members.linode.com"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "with no ip command, a Linode has no addresses",
			files: map[string]string{"/etc/apt/sources.list": ubuntuApt},
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "myhost.members.linode.com"},
			},
			noIP: true,
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Equal(&linode.Info{}, out)
			},
		},
		{
			name:  "an FQDN in the linode.com domain triggers detection without apt",
			files: map[string]string{"/etc/apt/sources.list": ubuntuApt},
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "myhost.members.linode.com"},
			},
			ip: ipLine("eth0", "eth0", "50.1.2.3/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
			},
		},
		{
			name:  "a Domain in linode.com triggers detection",
			files: map[string]string{"/etc/apt/sources.list": ubuntuApt},
			prior: &gohai.Facts{
				Hostname: &hostname.Info{Domain: "members.linode.com"},
			},
			ip: ipLine("eth0", "eth0", "50.1.2.3/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
			},
		},
		{
			name:  "hostname without linode + no apt → nil",
			files: map[string]string{"/etc/apt/sources.list": ubuntuApt},
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "host.example.com", Domain: "example.com"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "a nil hostname Info is no signal",
			files: map[string]string{"/etc/apt/sources.list": ubuntuApt},
			prior: &gohai.Facts{Hostname: (*hostname.Info)(nil)},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "the DMI vendor Linode triggers detection with no apt file",
			prior: &gohai.Facts{
				DMI: &dmi.Info{Product: &dmi.Product{VendorName: "Linode"}},
			},
			ip: ipLine("eth0", "eth0", "50.1.2.3/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
			},
		},
		{
			name: "another DMI vendor is no signal",
			prior: &gohai.Facts{
				DMI: &dmi.Info{Product: &dmi.Product{VendorName: "QEMU"}},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "a host that DMI says is not a Linode is not one, though it uses mirrors.linode.com",
			files: linodeApt,
			prior: &gohai.Facts{
				DMI:      &dmi.Info{Product: &dmi.Product{VendorName: "QEMU"}},
				Hostname: &hostname.Info{FQDN: "box.members.linode.com"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "the DMI vendor Akamai triggers detection",
			prior: &gohai.Facts{
				DMI: &dmi.Info{Product: &dmi.Product{VendorName: "Akamai"}},
			},
			ip: ipLine("eth0", "eth0", "50.1.2.3/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
			},
		},
		{
			name:  "dmi with no product table is not a Linode",
			files: linodeApt,
			prior: &gohai.Facts{DMI: &dmi.Info{}},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a name that only contains linode is not in the linode.com domain",
			prior: &gohai.Facts{
				Hostname: &hostname.Info{
					FQDN:   "linode-builder.example.com",
					Domain: "example.com",
				},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a FQDN of notlinode.com is not in the linode.com domain",
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "notlinode.com"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a FQDN of linode.com.evil is not in the linode.com domain",
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "linode.com.evil"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a Domain of notlinode.com is not in the linode.com domain",
			prior: &gohai.Facts{
				Hostname: &hostname.Info{Domain: "notlinode.com"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a Domain of linode.com.evil is not in the linode.com domain",
			prior: &gohai.Facts{
				Hostname: &hostname.Info{Domain: "linode.com.evil"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a fully qualified name with a trailing dot is in the domain",
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "li1-2.members.linode.com."},
			},
			ip: ipLine("eth0", "eth0", "50.1.2.3/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
			},
		},
		{
			name:    "with no files, apt is no signal",
			noFiles: true,
			prior: &gohai.Facts{
				Hostname: &hostname.Info{FQDN: "host.example.com"},
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a deb822 file in sources.list.d that names linode triggers detection",
			files: map[string]string{
				"/etc/apt/sources.list.d/ubuntu.sources": "Types: deb\nURIs: http://archive.ubuntu.com/ubuntu\n",
				"/etc/apt/sources.list.d/linode.sources": "Types: deb\nURIs: http://mirrors.linode.com/ubuntu\n",
			},
			ip: ipLine("eth0", "eth0", "50.1.2.3/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
			},
		},
		{
			name: "sources.list.d without linode is no signal",
			files: map[string]string{
				"/etc/apt/sources.list.d/ubuntu.sources": "Types: deb\nURIs: http://archive.ubuntu.com/ubuntu\n",
				"/etc/apt/sources.list.d/sub/x.list":     "deb http://mirrors.linode.com/ focal main",
			},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "apt says linode, eth0 and the eth0:1 alias populated (link-local skipped)",
			files: linodeApt,
			// Link-local comes first: it must be skipped for the routable
			// address that follows. The alias is a label of eth0, not an
			// interface of its own.
			ip: ipLine("eth0", "eth0", "169.254.0.1/16") +
				ipLine("eth0", "eth0", "50.1.2.3/24") +
				ipLine("eth0", "eth0:1", "10.0.0.5/17") +
				ipLine("eth0", "eth0", "50.1.2.4/24"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Equal("50.1.2.3", info.PublicIP)
				s.Equal("10.0.0.5", info.PrivateIP)
			},
		},
		{
			name:  "no linode in apt → nil",
			files: map[string]string{"/etc/apt/sources.list": ubuntuApt},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "missing apt file → nil",
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "eth0 missing produces empty public_ip",
			files: linodeApt,
			ip:    ipLine("eth0", "eth0:1", "10.0.0.5/17"),
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Empty(info.PublicIP)
				s.Equal("10.0.0.5", info.PrivateIP)
			},
		},
		{
			name:  "lines that are not an IPv4 address are skipped",
			files: linodeApt,
			ip: "\n" +
				"1: lo    inet\n" +
				"2: eth0    inet not-a-cidr scope global eth0\\ valid_lft forever\n" +
				"2: eth0    inet6 fe80::1/64 scope link\\ valid_lft forever\n",
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Empty(info.PublicIP)
				s.Empty(info.PrivateIP)
			},
		},
		{
			name:  "an absent ip gives empty IPs",
			files: linodeApt,
			ipErr: &exec.Error{Name: "ip", Err: exec.ErrNotFound},
			validateFunc: func(out any, err error) {
				s.Require().NoError(err)
				info, ok := out.(*linode.Info)
				s.Require().True(ok)
				s.Empty(info.PublicIP)
				s.Empty(info.PrivateIP)
			},
		},
		{
			name:  "an ip that runs and fails is an error",
			files: linodeApt,
			ipErr: errors.New("exit status 1"),
			validateFunc: func(out any, err error) {
				s.EqualError(err, "linode: ip addr: exit status 1")
				s.Exactly(nil, out)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			m := mocks.NewMockRunner(gomock.NewController(s.T()))
			m.EXPECT().
				Execute(gomock.Any(), "ip", "-o", "-4", "addr", "show").
				Return([]byte(tt.ip), tt.ipErr).
				AnyTimes()

			c := linode.Key.NewWith(source.Sources{
				FS:     sourcetest.FS(s.T(), tt.files),
				Exec:   m,
				Family: cmp.Or(tt.family, family.Debian),
			})
			if tt.noIP {
				c = linode.Key.NewWith(source.Sources{
					FS:     sourcetest.FS(s.T(), tt.files),
					Exec:   sourcetest.Commands{}.Runner(s.T()),
					Family: family.Debian,
				})
			}
			if tt.noFiles {
				c = linode.Key.NewWith(source.Sources{
					FS:     sourcetest.FS(s.T(), nil),
					Exec:   m,
					Family: family.Debian,
				})
			}
			out, err := c.Collect(context.Background(), tt.prior)
			tt.validateFunc(out, err)
		})
	}
}

// ipLine is one line of `ip -o -4 addr show`: the address cidr on dev,
// with label, which is dev or an alias such as eth0:1.
func ipLine(
	dev string,
	label string,
	cidr string,
) string {
	return "2: " + dev + "    inet " + cidr + " scope global " + label +
		"\\       valid_lft forever preferred_lft forever\n"
}

func (s *LinodePublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux runs ip for the addresses of a Linode",
			detect: family.Debian,
			validateFunc: func(r collector.Reads) {
				s.Equal([]string{"ip -o -4 addr show"}, r.Commands)
				s.Empty(r.Files)
			},
		},
		{
			name:   "macOS has no Linode, so it reads nothing more",
			detect: family.Darwin,
			validateFunc: func(r collector.Reads) {
				s.Empty(r.Commands)
				s.Empty(r.Files)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := linode.Key.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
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
