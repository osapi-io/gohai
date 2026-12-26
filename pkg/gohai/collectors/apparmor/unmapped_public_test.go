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
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/apparmor"
	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// The source is two files of the kernel: the enabled switch of the module,
// and the profiles of securityfs, one "name (mode)" on each line
// (https://docs.kernel.org/admin-guide/LSM/apparmor.html). A line has no
// key, so the keys are its two fields. The fixtures come from ubuntu-1 and
// debian-1 of the lab, through scripts/fixtures/capture.sh.
var (
	sourceKeys = []string{"enabled", "profiles[].mode", "profiles[].name"}

	// mapped is the field of the fact that maps each key of the source.
	mapped = map[string]string{
		"enabled":         "status",
		"profiles[].mode": "profiles[].mode",
		"profiles[].name": "profiles[].name",
	}

	// dropped is each key of the source that the fact drops, and why.
	dropped = map[string]string{}
)

type UnmappedPublicTestSuite struct {
	suite.Suite
}

func TestUnmappedPublicTestSuite(t *testing.T) {
	suite.Run(t, new(UnmappedPublicTestSuite))
}

func (s *UnmappedPublicTestSuite) TestCollect() {
	decided := func(got any, err error) {
		s.Require().NoError(err)
		fact, err := unmapped.Keys(got)
		s.Require().NoError(err)
		s.Empty(unmapped.Problems(sourceKeys, fact, mapped, dropped))
	}
	tests := []struct {
		name         string
		host         string
		validateFunc func(any, error)
	}{
		{
			name:         "ubuntu-24.04 maps each key of its profiles",
			host:         "testdata/ubuntu-24.04",
			validateFunc: decided,
		},
		{
			name:         "debian-13 maps each key of its profiles",
			host:         "testdata/debian-13",
			validateFunc: decided,
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			c := apparmor.Key.NewWith(sourcetest.Host(s.T(), tt.host))
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
