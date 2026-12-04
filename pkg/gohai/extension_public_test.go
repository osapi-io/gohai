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

package gohai_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
)

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

func (s *ExtensionPublicTestSuite) TestDefaults() {
	tests := []struct {
		name         string
		ext          gohai.ExtensionCollector
		validateFunc func(gohai.ExtensionCollector)
	}{
		{
			name: "an extension that writes only Category and Collect runs by default, with no dependencies",
			ext:  &countExtension{Extension: gohai.NewExtension[int]("acme.count")},
			validateFunc: func(e gohai.ExtensionCollector) {
				s.Equal("acme.count", e.Name())
				s.True(e.DefaultEnabled())
				s.Nil(e.Dependencies())
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.ext)
		})
	}
}

func (s *ExtensionPublicTestSuite) TestFrom() {
	raid := newRaidExtension("acme.raid", giving(nil, nil))
	decoded := func(b string) *gohai.Facts {
		var f gohai.Facts
		s.Require().NoError(json.Unmarshal([]byte(b), &f))

		return &f
	}
	tests := []struct {
		name         string
		facts        *gohai.Facts
		validateFunc func(*raidInfo, bool)
	}{
		{
			name:  "nil facts have no fact",
			facts: nil,
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
		{
			name:  "facts with no entry of the extension have no fact",
			facts: decoded(`{"collect_time":"2026-04-11T12:00:00Z","collect_duration_ns":1}`),
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
		{
			name: "a decoded entry reads back typed",
			facts: decoded(
				`{"collect_time":"2026-04-11T12:00:00Z","collect_duration_ns":1,` +
					`"acme.raid":{"disks":3}}`,
			),
			validateFunc: func(info *raidInfo, ok bool) {
				s.True(ok)
				s.Equal(&raidInfo{Disks: 3}, info)
			},
		},
		{
			name: "a decoded entry that is not the extension's type has no fact",
			facts: decoded(
				`{"collect_time":"2026-04-11T12:00:00Z","collect_duration_ns":1,` +
					`"acme.raid":"three disks"}`,
			),
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(raid.From(tt.facts))
		})
	}
}
