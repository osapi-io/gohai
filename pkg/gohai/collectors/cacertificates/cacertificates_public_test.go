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

package cacertificates_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cacertificates"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

var (
	_ collector.Collector = (*cacertificates.Linux)(nil)
	_ collector.Collector = (*cacertificates.Darwin)(nil)
)

type CACertificatesPublicTestSuite struct {
	suite.Suite
}

// cert is a self-signed certificate with the subject's common name cn, as
// PEM, its fingerprint, and when it expires.
type cert struct {
	pem, fingerprint, notAfter string
}

func (s *CACertificatesPublicTestSuite) cert(
	cn string,
	isCA bool,
) cert {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	s.Require().NoError(err)
	notAfter := time.Date(2036, 1, 2, 3, 4, 5, 0, time.UTC)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn, Organization: []string{"Test"}},
		NotBefore:             notAfter.AddDate(-10, 0, 0),
		NotAfter:              notAfter,
		IsCA:                  isCA,
		BasicConstraintsValid: true,
	}
	if cn == "" {
		tmpl.Subject = pkix.Name{Organization: []string{"No CN"}}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	s.Require().NoError(err)
	sum := sha256.Sum256(der)

	return cert{
		pem:         string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		fingerprint: hex.EncodeToString(sum[:]),
		notAfter:    notAfter.Format(time.RFC3339),
	}
}

func (s *CACertificatesPublicTestSuite) TestNew() {
	tests := []struct {
		name         string
		family       string
		validateFunc func(cacertificates.Collector)
	}{
		{
			name:   "when the host is macOS",
			family: "darwin",
			validateFunc: func(c cacertificates.Collector) {
				s.IsType(&cacertificates.Darwin{}, c)
			},
		},
		{
			name:   "when the host is Debian",
			family: "debian",
			validateFunc: func(c cacertificates.Collector) {
				s.Require().IsType(&cacertificates.Linux{}, c)
				s.Equal(cacertificates.LayoutFor("debian"), c.(*cacertificates.Linux).Layout)
			},
		},
		{
			name:   "when the host is Red Hat",
			family: "rhel",
			validateFunc: func(c cacertificates.Collector) {
				s.Require().IsType(&cacertificates.Linux{}, c)
				s.Equal(cacertificates.LayoutFor("rhel"), c.(*cacertificates.Linux).Layout)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := cacertificates.NewWith(source.Sources{Family: tt.family})
			s.Equal("ca_certificates", c.Name())
			s.Equal(collector.CategorySecurity, c.Category())
			s.False(c.DefaultEnabled())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
	s.NotNil(cacertificates.New())
	s.Equal(cacertificates.LayoutFor("rhel"), cacertificates.NewLinux().Layout)
	s.NotNil(cacertificates.NewDarwin().Exec)
}

func (s *CACertificatesPublicTestSuite) TestLayoutFor() {
	tests := []struct {
		name         string
		family       string
		validateFunc func(cacertificates.Layout)
	}{
		{
			name:   "debian reads /usr/share/ca-certificates and its conf",
			family: "debian",
			validateFunc: func(l cacertificates.Layout) {
				s.Equal("/usr/share/ca-certificates", l.Dirs[0].Path)
				s.Equal("/etc/ca-certificates.conf", l.Conf)
			},
		},
		{
			name:   "alpine reads /usr/share/ca-certificates and its conf",
			family: "alpine",
			validateFunc: func(l cacertificates.Layout) {
				s.Equal("/usr/share/ca-certificates", l.Dirs[0].Path)
				s.Equal("/etc/ca-certificates.conf", l.Conf)
			},
		},
		{
			name:   "suse reads /usr/share/pki/trust and no conf",
			family: "suse",
			validateFunc: func(l cacertificates.Layout) {
				s.Equal("/usr/share/pki/trust", l.Dirs[0].Path)
				s.Empty(l.Conf)
			},
		},
		{
			name:   "arch reads /usr/share/ca-certificates/trust-source and no conf",
			family: "arch",
			validateFunc: func(l cacertificates.Layout) {
				s.Equal("/usr/share/ca-certificates/trust-source", l.Dirs[0].Path)
				s.Empty(l.Conf)
			},
		},
		{
			name:   "fedora reads /usr/share/pki/ca-trust-source and no conf",
			family: "fedora",
			validateFunc: func(l cacertificates.Layout) {
				s.Equal("/usr/share/pki/ca-trust-source", l.Dirs[0].Path)
				s.Empty(l.Conf)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			l := cacertificates.LayoutFor(tt.family)
			s.Equal(cacertificates.SourceSystem, l.Dirs[0].Source)
			s.Equal(cacertificates.SourceLocal, l.Dirs[1].Source)
			tt.validateFunc(l)
		})
	}
}

func (s *CACertificatesPublicTestSuite) TestCollect() {
	root := s.cert("Root CA", true)
	other := s.cert("Other CA", true)
	noCN := s.cert("", true)
	leaf := s.cert("leaf.example.com", false)
	corrupt := "-----BEGIN CERTIFICATE-----\nbm90IGEgY2VydA==\n-----END CERTIFICATE-----\n"
	key := "-----BEGIN PRIVATE KEY-----\nbm90IGEga2V5\n-----END PRIVATE KEY-----\n"

	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		layout       string
		files        map[string]string
		links        map[string]string
		runner       sourcetest.Commands
		nilExec      bool
		validateFunc func(any, error)
	}{
		{
			name:    "when a Debian host has system and local CAs, and turns one off",
			variant: "linux",
			layout:  "debian",
			files: map[string]string{
				"/usr/share/ca-certificates/mozilla/Root_CA.crt":  root.pem,
				"/usr/share/ca-certificates/mozilla/Other_CA.crt": other.pem,
				"/usr/share/ca-certificates/mozilla/README":       "not a CA",
				"/usr/local/share/ca-certificates/osapi-ours.crt": noCN.pem,
				"/etc/ca-certificates.conf":                       "# comment\nmozilla/Root_CA.crt\n!mozilla/Other_CA.crt\n",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{
					{
						Name:        "mozilla/Other_CA",
						Path:        "/usr/share/ca-certificates/mozilla/Other_CA.crt",
						Source:      "system",
						Enabled:     false,
						Subject:     "CN=Other CA,O=Test",
						Fingerprint: other.fingerprint,
						NotAfter:    other.notAfter,
					},
					{
						Name:        "mozilla/Root_CA",
						Path:        "/usr/share/ca-certificates/mozilla/Root_CA.crt",
						Source:      "system",
						Enabled:     true,
						Subject:     "CN=Root CA,O=Test",
						Fingerprint: root.fingerprint,
						NotAfter:    root.notAfter,
					},
					{
						Name: "osapi-ours", Path: "/usr/local/share/ca-certificates/osapi-ours.crt",
						Source: "local", Enabled: true, Subject: "O=No CN",
						Fingerprint: noCN.fingerprint, NotAfter: noCN.notAfter,
					},
				}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when a Red Hat bundle holds many CAs, each is named by its subject",
			variant: "linux",
			layout:  "rhel",
			files: map[string]string{
				"/usr/share/pki/ca-trust-source/ca-bundle.trust.p11-kit": "[p11-kit-object-v1]\n" + root.pem + key + corrupt + noCN.pem,
				"/etc/pki/ca-trust/source/anchors/broken.pem":            "not PEM",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{
					{
						Name:        "Root CA",
						Path:        "/usr/share/pki/ca-trust-source/ca-bundle.trust.p11-kit",
						Source:      "system",
						Enabled:     true,
						Subject:     "CN=Root CA,O=Test",
						Fingerprint: root.fingerprint,
						NotAfter:    root.notAfter,
					},
					{
						Name:        "O=No CN",
						Path:        "/usr/share/pki/ca-trust-source/ca-bundle.trust.p11-kit",
						Source:      "system",
						Enabled:     true,
						Subject:     "O=No CN",
						Fingerprint: noCN.fingerprint,
						NotAfter:    noCN.notAfter,
					},
					{
						Name: "broken", Path: "/etc/pki/ca-trust/source/anchors/broken.pem",
						Source: "local", Enabled: true,
					},
				}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when a Red Hat host distrusts a CA in its bundle and in a blocklist",
			variant: "linux",
			layout:  "fedora",
			files: map[string]string{
				"/usr/share/pki/ca-trust-source/ca-bundle.trust.p11-kit": "[p11-kit-object-v1]\nlabel: \"Root CA\"\ntrusted: true\n" + root.pem +
					"\n[p11-kit-object-v1]\nlabel: \"Explicitly Distrust Other CA\"\nx-distrusted: true\n" + other.pem +
					"\n[p11-kit-object-v1]\nlabel: \"Other CA\"\nclass: x-certificate-extension\nx-distrusted: false\n",
				// A file in a blocklist is a distrust mark, not a CA that
				// the host trusts.
				"/usr/share/pki/ca-trust-source/blocklist/leaf.pem": leaf.pem,
				"/etc/pki/ca-trust/source/anchors/ours.pem":         noCN.pem,
				"/etc/pki/ca-trust/source/blocklist/ours.pem":       noCN.pem,
				"/etc/pki/ca-trust/source/blocklist/README":         "not a CA",
			},
			links: map[string]string{"/etc/pki/ca-trust/source/blocklist/gone.pem": "/nowhere"},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{
					{
						Name:        "Root CA",
						Path:        "/usr/share/pki/ca-trust-source/ca-bundle.trust.p11-kit",
						Source:      "system",
						Enabled:     true,
						Subject:     "CN=Root CA,O=Test",
						Fingerprint: root.fingerprint,
						NotAfter:    root.notAfter,
					},
					{
						Name:        "Other CA",
						Path:        "/usr/share/pki/ca-trust-source/ca-bundle.trust.p11-kit",
						Source:      "system",
						Enabled:     false,
						Subject:     "CN=Other CA,O=Test",
						Fingerprint: other.fingerprint,
						NotAfter:    other.notAfter,
					},
					{
						Name: "ours", Path: "/etc/pki/ca-trust/source/anchors/ours.pem",
						Source: "local", Enabled: false, Subject: "O=No CN",
						Fingerprint: noCN.fingerprint, NotAfter: noCN.notAfter,
					},
				}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when the host has no CA directories, no conf, and a link to a file that is not there",
			variant: "linux",
			layout:  "debian",
			files:   map[string]string{"/usr/local/share/ca-certificates/README": "x"},
			links:   map[string]string{"/usr/local/share/ca-certificates/gone.crt": "/nowhere"},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when macOS has roots and a local CA beside a certificate that is not a CA",
			variant: "darwin",
			runner: sourcetest.Commands{Out: map[string]string{
				"security find-certificate -a -p /System/Library/Keychains/SystemRootCertificates.keychain": root.pem,
				"security find-certificate -a -p /Library/Keychains/System.keychain":                        leaf.pem + other.pem,
			}},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{
					{
						Name:        "Root CA",
						Path:        "/System/Library/Keychains/SystemRootCertificates.keychain",
						Source:      "system",
						Enabled:     true,
						Subject:     "CN=Root CA,O=Test",
						Fingerprint: root.fingerprint,
						NotAfter:    root.notAfter,
					},
					{
						Name: "Other CA", Path: "/Library/Keychains/System.keychain",
						Source: "local", Enabled: true, Subject: "CN=Other CA,O=Test",
						Fingerprint: other.fingerprint, NotAfter: other.notAfter,
					},
				}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when a conf line after one over 64 KiB turns a CA off, it is off",
			variant: "linux",
			layout:  "debian",
			files: map[string]string{
				"/usr/share/ca-certificates/mozilla/Root_CA.crt": root.pem,
				"/etc/ca-certificates.conf": "# " + strings.Repeat(
					"x",
					70_000,
				) + "\n!mozilla/Root_CA.crt\n",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{{
					Name: "mozilla/Root_CA", Path: "/usr/share/ca-certificates/mozilla/Root_CA.crt",
					Source: "system", Enabled: false, Subject: "CN=Root CA,O=Test",
					Fingerprint: root.fingerprint, NotAfter: root.notAfter,
				}}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when a CA directory cannot be read, it is an error",
			variant: "linux",
			layout:  "debian",
			files:   map[string]string{"/usr/share": "not a directory"},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /usr/share/ca-certificates: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "when a CA file cannot be read, the walk goes on to the next directory",
			variant: "linux",
			layout:  "debian",
			files: map[string]string{
				"/usr/share/ca-certificates/mozilla/Root_CA.crt": root.pem,
				"/usr/local/share/ca-certificates/Local.crt":     root.pem,
			},
			links: map[string]string{
				"/usr/share/ca-certificates/mozilla/Loop.crt": "/usr/share/ca-certificates/mozilla/Loop.crt",
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /usr/share/ca-certificates/mozilla/Loop.crt: ")
				info, ok := got.(*cacertificates.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Require().Len(info.Certificates, 2)
				s.Equal("local", info.Certificates[1].Source)
			},
		},
		{
			name:    "when a CA file cannot be read, the other CAs are kept",
			variant: "linux",
			layout:  "debian",
			files:   map[string]string{"/usr/share/ca-certificates/mozilla/Root_CA.crt": root.pem},
			links: map[string]string{
				"/usr/share/ca-certificates/mozilla/Loop.crt": "/usr/share/ca-certificates/mozilla/Loop.crt",
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /usr/share/ca-certificates/mozilla/Loop.crt: ")
				info, ok := got.(*cacertificates.Info)
				s.Require().True(ok)
				s.Require().NotNil(info)
				s.Require().Len(info.Certificates, 1)
				s.Equal("mozilla/Root_CA", info.Certificates[0].Name)
			},
		},
		{
			name:    "when a CA link points at nothing, the CA is left out",
			variant: "linux",
			layout:  "debian",
			files:   map[string]string{"/usr/share/ca-certificates/mozilla/Root_CA.crt": root.pem},
			links: map[string]string{
				"/usr/share/ca-certificates/mozilla/Gone.crt": "/nowhere/Gone.crt",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{{
					Name: "mozilla/Root_CA", Path: "/usr/share/ca-certificates/mozilla/Root_CA.crt",
					Source: "system", Enabled: true, Subject: "CN=Root CA,O=Test",
					Fingerprint: root.fingerprint, NotAfter: root.notAfter,
				}}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when the conf file cannot be read, it is an error",
			variant: "linux",
			layout:  "debian",
			links:   map[string]string{"/etc/ca-certificates.conf": "/etc/ca-certificates.conf"},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /etc/ca-certificates.conf: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "when a blocklist directory cannot be read, it is an error",
			variant: "linux",
			layout:  "rhel",
			files:   map[string]string{"/usr/share/pki/ca-trust-source": "not a directory"},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /usr/share/pki/ca-trust-source/blocklist: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "when a blocklist file cannot be read, it is an error",
			variant: "linux",
			layout:  "rhel",
			links: map[string]string{
				"/etc/pki/ca-trust/source/blocklist/bad.crt": "/etc/pki/ca-trust/source/blocklist/bad.crt",
			},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read /etc/pki/ca-trust/source/blocklist/bad.crt: ")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "when a blocklist link points at nothing, it distrusts nothing",
			variant: "linux",
			layout:  "rhel",
			files:   map[string]string{"/etc/pki/ca-trust/source/anchors/ours.pem": root.pem},
			links: map[string]string{
				"/etc/pki/ca-trust/source/blocklist/gone.crt": "/nowhere/gone.crt",
			},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{{
					Name: "ours", Path: "/etc/pki/ca-trust/source/anchors/ours.pem",
					Source: "local", Enabled: true, Subject: "CN=Root CA,O=Test",
					Fingerprint: root.fingerprint, NotAfter: root.notAfter,
				}}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when security fails to read a keychain, it is an error",
			variant: "darwin",
			runner: sourcetest.Commands{Err: map[string]error{
				"security find-certificate -a -p /System/Library/Keychains/SystemRootCertificates.keychain": errors.New(
					"denied",
				),
			}},
			validateFunc: func(got any, err error) {
				s.Require().ErrorContains(err, "read keychain")
				s.Exactly(nil, got)
			},
		},
		{
			name:    "when the Darwin variant has no Exec, there are no CAs",
			variant: "darwin",
			nilExec: true,
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "when the host has no security command, there are no CAs",
			variant: "darwin",
			runner:  sourcetest.Commands{},
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal([]cacertificates.Certificate{}, got.(*cacertificates.Info).Certificates)
			},
		},
		{
			name:    "ubuntu-24.04: real mozilla CAs and ca-certificates.conf",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*cacertificates.Info)
				// One CA in each captured file. The CAs that the conf turns
				// off are not on the host, so each one read is enabled.
				s.Len(info.Certificates, 13)
				for _, c := range info.Certificates {
					s.True(c.Enabled, c.Name)
				}
				// The values that openssl x509 gives for this file.
				s.Contains(info.Certificates, cacertificates.Certificate{
					Name:        "mozilla/DigiCert_Global_Root_G2",
					Path:        "/usr/share/ca-certificates/mozilla/DigiCert_Global_Root_G2.crt",
					Source:      cacertificates.SourceSystem,
					Enabled:     true,
					Subject:     "CN=DigiCert Global Root G2,OU=www.digicert.com,O=DigiCert Inc,C=US",
					Fingerprint: "cb3ccbb76031e5e0138f8dd39a23f9de47ffc35e43c1144cea27d46a5ab1cb5f",
					NotAfter:    "2038-01-15T12:00:00Z",
				})
			},
		},
		{
			name:    "debian-13: real mozilla CAs and ca-certificates.conf",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				info := got.(*cacertificates.Info)
				// One CA in each captured file. The CAs that the conf turns
				// off are not on the host, so each one read is enabled.
				s.Len(info.Certificates, 16)
				for _, c := range info.Certificates {
					s.True(c.Enabled, c.Name)
				}
				// The values that openssl x509 gives for this file.
				s.Contains(info.Certificates, cacertificates.Certificate{
					Name:        "mozilla/DigiCert_Global_Root_G2",
					Path:        "/usr/share/ca-certificates/mozilla/DigiCert_Global_Root_G2.crt",
					Source:      cacertificates.SourceSystem,
					Enabled:     true,
					Subject:     "CN=DigiCert Global Root G2,OU=www.digicert.com,O=DigiCert Inc,C=US",
					Fingerprint: "cb3ccbb76031e5e0138f8dd39a23f9de47ffc35e43c1144cea27d46a5ab1cb5f",
					NotAfter:    "2038-01-15T12:00:00Z",
				})
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = cacertificates.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				fs := sourcetest.FS(s.T(), tt.files)
				if tt.links != nil {
					fs = sourcetest.Links(s.T(), fs, tt.links)
				}
				c = &cacertificates.Linux{FS: fs, Layout: cacertificates.LayoutFor(tt.layout)}
			case "darwin":
				d := &cacertificates.Darwin{Exec: tt.runner.Runner(s.T())}
				if tt.nilExec {
					d.Exec = nil
				}
				c = d
			}

			tt.validateFunc(c.Collect(context.Background(), collector.PriorResults{}))
		})
	}
}

func TestCACertificatesPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CACertificatesPublicTestSuite))
}
