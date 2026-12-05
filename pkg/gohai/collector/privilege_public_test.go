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

package collector_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type PrivilegePublicTestSuite struct {
	suite.Suite
}

func TestPrivilegePublicTestSuite(t *testing.T) {
	suite.Run(t, new(PrivilegePublicTestSuite))
}

func (s *PrivilegePublicTestSuite) TestProblem() {
	tests := []struct {
		name string
		p    collector.Privilege
		want string
	}{
		{
			name: "NoPrivilege is complete",
			p:    collector.NoPrivilege(),
		},
		{
			name: "NeedsPrivilege with a status is complete",
			p:    collector.NeedsPrivilege("/etc/shadow", "locked", collector.StatusOK),
		},
		{
			name: "the zero Privilege does not say",
			want: "it does not say what it needs privilege for.",
		},
		{
			name: "None with what it needs says two things",
			p:    collector.Privilege{None: true, Status: collector.StatusOK},
			want: "it says that it needs no privilege, and also what it needs.",
		},
		{
			name: "no Needs",
			p:    collector.Privilege{Without: "locked", Status: collector.StatusOK},
			want: "it does not say what it reads that only root can read.",
		},
		{
			name: "no Without",
			p:    collector.Privilege{Needs: "/etc/shadow", Status: collector.StatusOK},
			want: "it does not say what a run that is not root lacks.",
		},
		{
			name: "a status that a run that is not root cannot have",
			p: collector.NeedsPrivilege(
				"/etc/shadow",
				"locked",
				collector.StatusUnsupported,
			),
			want: "the status of a run that is not root is not ok, partial, failed or absent.",
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.Equal(tt.want, tt.p.Problem())
		})
	}
}

func (s *PrivilegePublicTestSuite) TestExtensionPrivilege() {
	collect := func(context.Context, source.Sources, collector.PriorResults) (*raidInfo, error) {
		return nil, nil
	}
	tests := []struct {
		name string
		opts []collector.Option
		want collector.Privilege
	}{
		{
			name: "an extension that gives no option has the zero Privilege",
		},
		{
			name: "Unprivileged is NoPrivilege",
			opts: []collector.Option{collector.Unprivileged()},
			want: collector.NoPrivilege(),
		},
		{
			name: "Privileged is what it needs, what a run without it lacks, and its status",
			opts: []collector.Option{
				collector.Privileged("raw disks", "no fact", collector.StatusFailed),
			},
			want: collector.NeedsPrivilege("raw disks", "no fact", collector.StatusFailed),
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			ext := collector.New("acme.raid", collector.CategoryHardware, collect, tt.opts...)
			s.Equal(tt.want, ext.NewWith(source.Sources{}).Privilege())
		})
	}
}
