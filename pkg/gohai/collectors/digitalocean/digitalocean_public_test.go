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

package digitalocean_test

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/digitalocean"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// doPrior returns a prior-results map whose dmi bios vendor matches
// DigitalOcean, so Collect will proceed past the gate.
func doPrior() collector.FactReader {
	return &gohai.Facts{
		DMI: &dmi.Info{BIOS: &dmi.BIOS{Manufacturer: "DigitalOcean"}},
	}
}

const cannedResponse = `{
  "droplet_id": 123456,
  "hostname": "web-1",
  "region": "nyc3",
  "public_keys": ["ssh-rsa AAAA..."],
  "tags": ["prod"],
  "features": {"dhcp_enabled": true},
  "vendor_data": "#cloud-config\nsecret: dropped",
  "floating_ip": {"ipv4": {"ip_address": "138.1.2.3", "active": true}},
  "reserved_ip": {"ipv4": {"ip_address": "162.1.2.3", "active": false}},
  "auth_key": "secret-auth-token",
  "user_data": "#cloud-config\nhostname: web-1",
  "dns": {"nameservers": ["67.207.67.2", "67.207.67.3"]},
  "interfaces": {
    "public": [{
      "mac": "f6:a0:11:22:33:44",
      "type": "public",
      "ipv4": {"ip_address": "138.4.5.6", "netmask": "255.255.240.0", "gateway": "138.4.0.1"},
      "ipv6": {"ip_address": "2001:db8::1", "cidr": 64, "gateway": "fe80::1"},
      "anchor_ipv4": {"ip_address": "10.15.0.2", "netmask": "255.255.0.0", "gateway": "10.15.0.1"}
    }],
    "private": [{
      "mac": "f6:a0:aa:bb:cc:dd",
      "type": "private",
      "ipv4": {"ip_address": "10.132.0.2", "netmask": "255.255.0.0", "gateway": "10.132.0.1"}
    }]
  }
}`

type DigitalOceanPublicTestSuite struct {
	suite.Suite
}

func TestDigitalOceanPublicTestSuite(t *testing.T) {
	suite.Run(t, new(DigitalOceanPublicTestSuite))
}

func (s *DigitalOceanPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the digital_ocean cloud collector, opt-in, after dmi",
			validateFunc: func(c collector.Collector) {
				s.Equal("digital_ocean", c.Name())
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
			tt.validateFunc(digitalocean.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *DigitalOceanPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		prior        collector.FactReader
		family       string // the host's family; "" is debian
		handler      func(w http.ResponseWriter, r *http.Request)
		closed       bool
		validateFunc func(any, bool, error)
	}{
		{
			name:  "a dmi fact that is not a *dmi.Info is an error",
			prior: priorOf(s.T(), map[string]any{"dmi": "not a fact"}),
			validateFunc: func(out any, _ bool, err error) {
				s.Nil(out)
				s.EqualError(err, "read the fact of dmi: a string, not a *dmi.Info")
			},
		},
		{
			name: "happy path transforms canned response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(cannedResponse))
			},
			validateFunc: func(out any, _ bool, _ error) {
				info, ok := out.(*digitalocean.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal(int64(123456), info.ID)
				s.Equal("web-1", info.Hostname)
				s.Equal("nyc3", info.Region)
				s.Equal([]string{"prod"}, info.Tags)
				s.Equal([]string{"dhcp_enabled"}, info.Features)
				s.Equal([]string{"ssh-rsa AAAA..."}, info.PublicKeys)
				s.Equal("138.1.2.3", info.FloatingIP)
				s.True(info.FloatingIPActive)
				s.Equal("162.1.2.3", info.ReservedIP)
				s.False(info.ReservedIPActive)
				// The auth key and the user-data are secrets: the facts
				// leave them out.
				facts, err := json.Marshal(info)
				s.Require().NoError(err)
				s.NotContains(string(facts), "secret-auth-token")
				s.NotContains(string(facts), "cloud-config")
				s.Equal([]string{"67.207.67.2", "67.207.67.3"}, info.IPv4NS)

				s.Equal([]digitalocean.Interface{
					{
						Scope: "public", MAC: "f6:a0:11:22:33:44", Type: "public",
						IPv4: "138.4.5.6", IPv4Mask: "255.255.240.0", IPv4GW: "138.4.0.1",
						IPv6: "2001:db8::1", IPv6Mask: 64, IPv6GW: "fe80::1",
						Anchor: "10.15.0.2", AnchorMask: "255.255.0.0", AnchorGW: "10.15.0.1",
					},
					{
						Scope: "private", MAC: "f6:a0:aa:bb:cc:dd", Type: "private",
						IPv4: "10.132.0.2", IPv4Mask: "255.255.0.0", IPv4GW: "10.132.0.1",
					},
				}, info.Interfaces)
			},
		},
		{
			name: "a feature that is off is not listed",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(strings.Replace(
					cannedResponse, `"dhcp_enabled": true`, `"dhcp_enabled": false`, 1,
				)))
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*digitalocean.Info)
				s.Require().True(ok)
				s.Empty(info.Features)
				s.Equal("web-1", info.Hostname)
			},
		},
		{
			name:    "macOS with no dmi fact is not DO: no request",
			family:  "darwin",
			prior:   &gohai.Facts{},
			handler: func(http.ResponseWriter, *http.Request) {},
			validateFunc: func(out any, httpCalled bool, err error) {
				s.Require().NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name: "dmi says not DO short-circuits",
			prior: &gohai.Facts{
				DMI: &dmi.Info{BIOS: &dmi.BIOS{Manufacturer: "Dell Inc."}},
			},
			handler: func(http.ResponseWriter, *http.Request) {},
			validateFunc: func(out any, httpCalled bool, _ error) {
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "dmi without a BIOS table is not DO: no request",
			prior: &gohai.Facts{DMI: &dmi.Info{}},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"droplet_id": 42}`))
			},
			validateFunc: func(out any, httpCalled bool, err error) {
				s.NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "no dmi in prior fails open",
			prior: &gohai.Facts{},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"droplet_id": 43}`))
			},
			validateFunc: func(out any, _ bool, _ error) {
				info, ok := out.(*digitalocean.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal(int64(43), info.ID)
			},
		},
		{
			name: "404 drops silently",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.NotFound(w, nil)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:    "connection refused drops silently",
			handler: func(http.ResponseWriter, *http.Request) {},
			closed:  true,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "malformed JSON surfaces as error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("not json"))
			},
			validateFunc: func(_ any, _ bool, err error) {
				s.ErrorContains(err, "read digitalocean metadata: ")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// The handler runs on the server's goroutines, so the flag
			// that it sets is atomic.
			var httpCalled atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					httpCalled.Store(true)
					tt.handler(w, r)
				},
			))
			if tt.closed {
				srv.Close()
			} else {
				defer srv.Close()
			}

			c := digitalocean.Key.NewWith(
				source.Sources{
					HTTP:   sourcetest.Server(srv.URL),
					Family: cmp.Or(tt.family, "debian"),
				},
			)

			prior := tt.prior
			if prior == nil {
				prior = doPrior()
			}
			out, err := c.Collect(context.Background(), prior)
			tt.validateFunc(out, httpCalled.Load(), err)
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
