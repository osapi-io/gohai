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
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/openstack"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

func osPrior() collector.FactReader {
	return &gohai.Facts{
		DMI: &dmi.Info{Product: &dmi.Product{Name: "OpenStack Nova"}},
	}
}

// metadataTree mirrors OpenStack's EC2-compatible meta-data tree.
// Paths ending with "/" are directory listings; others are leaves.
var metadataTree = map[string]string{
	"/latest/meta-data/":                            "ami-id\nami-manifest-path\nblock-device-mapping/\ninstance-action\ninstance-id\ninstance-type\nhostname\nlocal-hostname\nlocal-ipv4\npublic-hostname\npublic-ipv4\nplacement/\nreservation-id\nkernel-id\nramdisk-id\nsecurity-groups",
	"/latest/meta-data/ami-id":                      "ami-xxx",
	"/latest/meta-data/ami-manifest-path":           "(unknown)",
	"/latest/meta-data/block-device-mapping/":       "ami\nroot",
	"/latest/meta-data/block-device-mapping/ami":    "vda",
	"/latest/meta-data/block-device-mapping/root":   "/dev/vda",
	"/latest/meta-data/instance-action":             "none",
	"/latest/meta-data/instance-id":                 "i-abc",
	"/latest/meta-data/instance-type":               "m1.small",
	"/latest/meta-data/hostname":                    "prod-1",
	"/latest/meta-data/local-hostname":              "prod-1.local",
	"/latest/meta-data/local-ipv4":                  "10.0.0.5",
	"/latest/meta-data/public-hostname":             "prod-1.public",
	"/latest/meta-data/public-ipv4":                 "10.0.0.6",
	"/latest/meta-data/placement/":                  "availability-zone",
	"/latest/meta-data/placement/availability-zone": "nova",
	"/latest/meta-data/reservation-id":              "r-abc",
	"/latest/meta-data/kernel-id":                   "aki-xxx",
	"/latest/meta-data/ramdisk-id":                  "ari-xxx",
	"/latest/meta-data/security-groups":             "default\nssh",
}

const novaDoc = `{
  "uuid": "uuid-xxx",
  "name": "prod-1",
  "project_id": "proj-1",
  "hostname": "prod-1",
  "availability_zone": "nova",
  "launch_index": 0,
  "meta": {"owner": "sre", "db_password": "hunter2-secret"},
  "public_keys": {"default": "ssh-rsa AAA..."},
  "keys": [{"name": "default", "type": "ssh", "data": "ssh-rsa AAA..."}],
  "devices": [
    {"type": "disk", "bus": "virtio", "serial": "vda-1234", "path": "/dev/vda", "address": "0:0:0:0", "tags": ["boot"]},
    {"type": "nic", "bus": "pci", "address": "0000:00:02.0", "mac": "fa:16:3e:00:00:01"}
  ]
}`

type OpenStackPublicTestSuite struct {
	suite.Suite
}

func TestOpenStackPublicTestSuite(t *testing.T) {
	suite.Run(t, new(OpenStackPublicTestSuite))
}

func (s *OpenStackPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		c            collector.Collector
		validateFunc func(collector.Collector)
	}{
		{
			name: "New: its name, category, default and dependencies",
			c:    openstack.Key.NewWith(source.Sources{}),
			validateFunc: func(c collector.Collector) {
				s.Equal("openstack", c.Name())
				s.Equal("cloud", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.True(c.Privilege().None)
				s.Empty(c.Privilege().Problem())
				s.Equal([]string{"dmi"}, c.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.c)
		})
	}
}

func canned(
	tree map[string]string,
	novaBody string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openstack/latest/meta_data.json" {
			if novaBody == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(novaBody))
			return
		}
		body, ok := tree[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}
}

func (s *OpenStackPublicTestSuite) TestCollect() {
	tests := []struct {
		name        string
		family      string // the host's family; zero is debian
		prior       collector.FactReader
		tree        map[string]string
		novaBody    string
		passwdLines string // when non-empty, written before Collect
		handler     http.HandlerFunc
		closed      bool
		// requests, when non-zero, is the number of requests that the
		// collector makes: the walk's, then one for meta_data.json.
		requests int
		// noFS builds the collector as a bare Metadata with no FS.
		noFS         bool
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
			name:     "macOS with no dmi fact is not OpenStack: no request",
			family:   family.Darwin,
			prior:    &gohai.Facts{},
			tree:     metadataTree,
			novaBody: novaDoc,
			validateFunc: func(out any, httpCalled bool, err error) {
				s.Require().NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "happy path combines EC2-mirror walk + Nova doc + openstack provider",
			tree:     metadataTree,
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("openstack", info.Provider)
				s.Equal("i-abc", info.ID)
				s.Equal("m1.small", info.Type)
				s.Equal("10.0.0.5", info.LocalIPv4)
				s.Equal("nova", info.Zone)
				s.Equal([]string{"default", "ssh"}, info.SecurityGroups)
				s.Equal("uuid-xxx", info.UUID)
				s.Equal("proj-1", info.ProjectUID)
				s.Equal(new(0), info.LaunchIndex)
				// The meta that the user sets is data that Nova passes to
				// software in the guest. The facts leave it out.
				facts, err := json.Marshal(info)
				s.Require().NoError(err)
				s.NotContains(string(facts), "hunter2-secret")
				s.Contains(string(facts), `"launch_index":0`)
				s.Require().Len(info.Devices, 2)
				s.Equal("disk", info.Devices[0].Type)
				s.Equal("virtio", info.Devices[0].Bus)
				s.Equal("/dev/vda", info.Devices[0].Path)
				s.Equal([]string{"boot"}, info.Devices[0].Tags)
				s.Empty(info.Devices[0].MAC)
				s.Equal("fa:16:3e:00:00:01", info.Devices[1].MAC)
				s.Equal(map[string]string{"default": "ssh"}, info.PublicKeyTypes)
				s.Equal("(unknown)", info.AMIManifestPath)
				s.Equal("none", info.InstanceAction)
				s.Equal(
					map[string]string{"ami": "vda", "root": "/dev/vda"},
					info.BlockDeviceMapping,
				)
			},
		},
		{
			name:        "passwd exists without dhc-user → provider = openstack",
			tree:        metadataTree,
			novaBody:    novaDoc,
			passwdLines: "root:x:0:0:root:/root:/bin/bash\nuser:x:1000:1000::/home/user:/bin/bash\n",
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("openstack", info.Provider)
			},
		},
		{
			name:     "no /etc/passwd is provider openstack",
			tree:     metadataTree,
			novaBody: novaDoc,
			noFS:     true,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("openstack", info.Provider)
				s.Equal("i-abc", info.ID)
			},
		},
		{
			name:        "passwd contains dhc-user → provider = dreamhost",
			tree:        metadataTree,
			novaBody:    novaDoc,
			passwdLines: "root:x:0:0:root:/root:/bin/bash\ndhc-user:x:1000:1000::/home/dhc-user:/bin/bash\n",
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("dreamhost", info.Provider)
			},
		},
		{
			name: "dmi says not OpenStack short-circuits",
			prior: &gohai.Facts{
				DMI: &dmi.Info{Product: &dmi.Product{Name: "VMware"}},
			},
			tree:     metadataTree,
			novaBody: novaDoc,
			validateFunc: func(out any, httpCalled bool, err error) {
				s.Require().NoError(err)
				s.False(httpCalled)
				s.Exactly(nil, out)
			},
		},
		{
			name:     "no dmi in prior fails open",
			prior:    &gohai.Facts{},
			tree:     metadataTree,
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("i-abc", info.ID)
			},
		},
		{
			name:     "EC2-mirror missing but Nova doc present → still detected",
			tree:     map[string]string{},
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Equal("uuid-xxx", info.UUID)
				s.Empty(info.ID) // no EC2-mirror data
			},
		},
		{
			name:     "a launch index that is not 0 is kept",
			tree:     metadataTree,
			novaBody: strings.Replace(novaDoc, `"launch_index": 0`, `"launch_index": 2`, 1),
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal(new(2), info.LaunchIndex)
			},
		},
		{
			name:     "a Nova doc with no launch_index has no launch index",
			tree:     metadataTree,
			novaBody: strings.Replace(novaDoc, `"launch_index": 0,`, ``, 1),
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("uuid-xxx", info.UUID)
				s.Nil(info.LaunchIndex)
			},
		},
		{
			name:     "both EC2-mirror and Nova doc missing → drop",
			tree:     map[string]string{},
			novaBody: "",
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name: "a malformed Nova doc is an error",
			tree: metadataTree,
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/openstack/latest/meta_data.json" {
					_, _ = w.Write([]byte("not json"))
					return
				}
				canned(metadataTree, "")(w, r)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().ErrorContains(err, "openstack: decode meta_data.json")
				s.Exactly(nil, out)
			},
		},
		{
			name: "a 500 on the Nova doc is an error",
			tree: metadataTree,
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/openstack/latest/meta_data.json" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				canned(metadataTree, "")(w, r)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().
					EqualError(err, "openstack: unexpected status 500 from /openstack/latest/meta_data.json")
				s.Exactly(nil, out)
			},
		},
		{
			name: "a 500 on the tree listing is an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/latest/meta-data/" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				canned(nil, novaDoc)(w, r)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().
					EqualError(err, "openstack: unexpected status 500 from /latest/meta-data/")
				s.Exactly(nil, out)
			},
		},
		{
			name: "a 500 on a subdirectory's listing is an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/latest/meta-data/placement/" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				canned(map[string]string{
					"/latest/meta-data/":       "ami-id\nplacement/",
					"/latest/meta-data/ami-id": "ami-aaa",
				}, novaDoc)(w, r)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().EqualError(
					err,
					"openstack: unexpected status 500 from /latest/meta-data/placement/",
				)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "no dmi in prior: a 403 from both sources is another service, not OpenStack",
			prior: &gohai.Facts{},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
			},
		},
		{
			name:  "no dmi in prior: a 500 is still an error",
			prior: &gohai.Facts{},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().
					EqualError(err, "openstack: unexpected status 500 from /latest/meta-data/")
				s.Exactly(nil, out)
			},
		},
		{
			name: "dmi says OpenStack: a 403 on the tree listing is an error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().
					EqualError(err, "openstack: unexpected status 403 from /latest/meta-data/")
				s.Exactly(nil, out)
			},
		},
		{
			name: "a 500 on a leaf during the walk is an error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/latest/meta-data/bad" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				canned(map[string]string{
					"/latest/meta-data/":       "ami-id\nbad",
					"/latest/meta-data/ami-id": "ami-aaa",
				}, novaDoc)(w, r)
			},
			validateFunc: func(out any, _ bool, err error) {
				s.Require().
					EqualError(err, "openstack: unexpected status 500 from /latest/meta-data/bad")
				s.Exactly(nil, out)
			},
		},
		{
			name: "EC2-mirror partial: only ami-id present",
			tree: map[string]string{
				"/latest/meta-data/":       "ami-id",
				"/latest/meta-data/ami-id": "ami-yyy",
			},
			novaBody: `{"uuid": "uuid-solo", "hostname": "h"}`,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("uuid-solo", info.UUID)
				s.Equal("h", info.Hostname)
				s.Equal("ami-yyy", info.ImageID)
			},
		},
		{
			name: "a subdirectory that is not there (404) is skipped",
			tree: map[string]string{
				"/latest/meta-data/":       "ami-id\nbroken/",
				"/latest/meta-data/ami-id": "ami-zzz",
				// /latest/meta-data/broken/ intentionally missing → 404
			},
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("ami-zzz", info.ImageID)
			},
		},
		{
			name: "a leaf that is not there (404) is skipped",
			tree: map[string]string{
				"/latest/meta-data/":       "ami-id\nmissing-leaf",
				"/latest/meta-data/ami-id": "ami-aaa",
				// /latest/meta-data/missing-leaf intentionally absent → 404
			},
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("ami-aaa", info.ImageID)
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
			name: "empty listing lines are skipped",
			tree: map[string]string{
				"/latest/meta-data/":       "\n\nami-id\n\n",
				"/latest/meta-data/ami-id": "ami-skip",
			},
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("ami-skip", info.ImageID)
			},
		},
		{
			name: "tree without placement subdirectory leaves AZ empty (until Nova fills it)",
			tree: map[string]string{
				"/latest/meta-data/":       "ami-id",
				"/latest/meta-data/ami-id": "ami-no-placement",
			},
			novaBody: novaDoc,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				info, ok := out.(*openstack.Info)
				s.Require().True(ok)
				s.Equal("nova", info.Zone) // from Nova doc
			},
		},
		{
			name:    "a directory that lists itself stops at the depth limit",
			handler: endlessTree("loop/\nleaf\n"),
			// A listing and a leaf at each depth the walk reads.
			requests: 2*openstack.MaxWalkDepth + 1,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.NotNil(out)
			},
		},
		{
			name: "the request limit reached inside a subdirectory stops the whole walk",
			handler: endlessTree(
				"sub/\n" + strings.Repeat("leaf\n", openstack.MaxWalkRequests/4),
			),
			requests: openstack.MaxWalkRequests + 1,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.NotNil(out)
			},
		},
		{
			name:     "a directory with too many leaves stops at the request limit",
			handler:  endlessTree(strings.Repeat("leaf\n", openstack.MaxWalkRequests+50)),
			requests: openstack.MaxWalkRequests + 1,
			validateFunc: func(out any, _ bool, err error) {
				s.Require().NoError(err)
				s.NotNil(out)
			},
		},
		{
			name:  "dmi with no product table is not OpenStack, and is not probed",
			prior: &gohai.Facts{DMI: &dmi.Info{}},
			validateFunc: func(out any, httpCalled bool, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, out)
				s.False(httpCalled)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			files := map[string]string{}
			if tt.passwdLines != "" {
				files["/etc/passwd"] = tt.passwdLines
			}

			var httpCalled bool
			var requests atomic.Int64
			h := tt.handler
			if h == nil {
				h = canned(tt.tree, tt.novaBody)
			}
			srv := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					httpCalled = true
					requests.Add(1)
					h(w, r)
				},
			))
			if tt.closed {
				srv.Close()
			} else {
				defer srv.Close()
			}

			c := openstack.Key.NewWith(source.Sources{
				FS:     sourcetest.FS(s.T(), files),
				HTTP:   sourcetest.Server(srv.URL),
				Family: cmp.Or(tt.family, family.Debian),
			})
			if tt.noFS {
				c = openstack.Key.NewWith(
					source.Sources{
						HTTP: sourcetest.Server(srv.URL),
						FS:   sourcetest.FS(s.T(), nil),
						Exec: sourcetest.Commands{}.Runner(s.T()),
					},
				)
			}

			prior := tt.prior
			if prior == nil {
				prior = osPrior()
			}
			out, err := c.Collect(context.Background(), prior)
			if tt.requests > 0 {
				s.Equal(tt.requests, int(requests.Load()))
			}

			tt.validateFunc(out, httpCalled, err)
		})
	}
}

// endlessTree serves listing for each directory of the EC2-compatible tree,
// and "v" for each leaf, so the tree never ends.
func endlessTree(
	listing string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/latest/meta-data/") &&
			strings.HasSuffix(r.URL.Path, "/"):
			_, _ = w.Write([]byte(listing))
		case strings.HasPrefix(r.URL.Path, "/latest/meta-data/"):
			_, _ = w.Write([]byte("v"))
		default:
			http.NotFound(w, r)
		}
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
