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

package apparmor_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/apparmor"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

const (
	enabledPath  = "/sys/module/apparmor/parameters/enabled"
	profilesPath = "/sys/kernel/security/apparmor/profiles"
)

type ApparmorPublicTestSuite struct {
	suite.Suite
}

func TestApparmorPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ApparmorPublicTestSuite))
}

func (s *ApparmorPublicTestSuite) TestKey() {
	tests := []struct {
		name         string
		validateFunc func(collector.Collector)
	}{
		{
			name: "Key gives the apparmor collector, in security, opt-in",
			validateFunc: func(c collector.Collector) {
				s.Equal("apparmor", c.Name())
				s.Equal("security", string(c.Category()))
				s.False(c.DefaultEnabled())
				s.Nil(c.Dependencies())
				s.Empty(c.Privilege().Problem())
				s.Equal(collector.StatusOK, c.Privilege().Status)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(apparmor.Key.NewWith(source.Sources{}))
		})
	}
}

func (s *ApparmorPublicTestSuite) TestCollect() {
	boom := errors.New("boom")
	tests := []struct {
		name    string
		variant string
		files   map[string]string
		fail    map[string]error
		want    *apparmor.Info
		wantErr string
	}{
		{
			name:    "a host with no module of AppArmor",
			variant: "linux",
			want:    &apparmor.Info{Status: "disabled"},
		},
		{
			name:    "a host with AppArmor off",
			variant: "linux",
			files:   map[string]string{enabledPath: "N\n"},
			want:    &apparmor.Info{Status: "disabled"},
		},
		{
			name:    "a host with AppArmor on and its profiles",
			variant: "linux",
			files: map[string]string{
				enabledPath:  "Y\n",
				profilesPath: "osapi-agent (complain)\n/usr/bin/man (enforce)\n\nodd\n",
			},
			want: &apparmor.Info{Status: "enabled", Profiles: []apparmor.Profile{
				{Name: "osapi-agent", Mode: "complain"},
				{Name: "/usr/bin/man", Mode: "enforce"},
				{Name: "odd"},
			}},
		},
		{
			name:    "a run that is not root has no profiles",
			variant: "linux",
			files:   map[string]string{enabledPath: "Y\n", profilesPath: "a (enforce)\n"},
			fail:    map[string]error{profilesPath: fs.ErrPermission},
			want:    &apparmor.Info{Status: "enabled"},
		},
		{
			name:    "a host with no securityfs mounted has no profiles",
			variant: "linux",
			files:   map[string]string{enabledPath: "Y\n"},
			want:    &apparmor.Info{Status: "enabled"},
		},
		{
			name:    "a read of the profiles that fails is an error",
			variant: "linux",
			files:   map[string]string{enabledPath: "Y\n", profilesPath: "a (enforce)\n"},
			fail:    map[string]error{profilesPath: boom},
			want:    &apparmor.Info{Status: "enabled"},
			wantErr: "read " + profilesPath + ": boom",
		},
		{
			name:    "a read of the switch that fails is an error",
			variant: "linux",
			files:   map[string]string{enabledPath: "Y\n"},
			fail:    map[string]error{enabledPath: boom},
			wantErr: "read " + enabledPath + ": boom",
		},
		{
			name:    "darwin has no AppArmor",
			variant: "darwin",
			wantErr: collector.ErrUnsupported.Error(),
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fsys := sourcetest.FS(s.T(), tt.files)
			for path, err := range tt.fail {
				fsys = sourcetest.ReadError(fsys, err, path)
			}
			fam := family.Debian
			if tt.variant == "darwin" {
				fam = family.Darwin
			}
			c := apparmor.Key.NewWith(source.Sources{
				Family: fam, FS: fsys, Exec: sourcetest.Commands{}.Runner(s.T()),
			})
			got, err := c.Collect(context.Background(), nil)
			if tt.wantErr != "" {
				s.EqualError(err, tt.wantErr)
			} else {
				s.Require().NoError(err)
			}
			if tt.want != nil {
				s.Equal(tt.want, got)
			}
		})
	}
}

func (s *ApparmorPublicTestSuite) TestContentReads() {
	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Reads)
	}{
		{
			name:   "Linux reads the loaded profiles when AppArmor is on",
			detect: family.Debian,
			validateFunc: func(r collector.Reads) {
				s.Equal([]string{"/sys/kernel/security/apparmor/profiles"}, r.Files)
				s.Empty(r.Commands)
			},
		},
		{
			name:   "macOS reads nothing more",
			detect: family.Darwin,
			validateFunc: func(r collector.Reads) {
				s.Empty(r)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c, ok := apparmor.Key.NewWith(source.Sources{Family: tt.detect}).(collector.ContentReader)
			s.Require().True(ok)
			tt.validateFunc(c.ContentReads(tt.detect))
		})
	}
}
