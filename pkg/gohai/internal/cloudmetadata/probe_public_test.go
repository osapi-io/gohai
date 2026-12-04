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

package cloudmetadata_test

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/cloudmetadata"
)

type ProbePublicTestSuite struct {
	suite.Suite
}

func TestProbePublicTestSuite(t *testing.T) {
	suite.Run(t, new(ProbePublicTestSuite))
}

func (s *ProbePublicTestSuite) TestProbeWithoutDMI() {
	tests := []struct {
		name         string
		fam          string
		validateFunc func(got bool)
	}{
		{
			name: "a Linux host with no dmi fact asks",
			fam:  family.Debian,
			validateFunc: func(got bool) {
				s.True(got)
			},
		},
		{
			name: "a host of no known family is not macOS, and asks",
			fam:  "",
			validateFunc: func(got bool) {
				s.True(got)
			},
		},
		{
			name: "macOS does not ask",
			fam:  family.Darwin,
			validateFunc: func(got bool) {
				s.False(got)
			},
		},
	}
	for _, tc := range tests {
		s.Run(tc.name, func() {
			tc.validateFunc(cloudmetadata.ProbeWithoutDMI(tc.fam))
		})
	}
}
