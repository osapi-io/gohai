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

package motd_test

import (
	"context"
	"testing"

	"example.com/extension/motd"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type MotdPublicTestSuite struct {
	suite.Suite
}

func TestMotdPublicTestSuite(t *testing.T) {
	suite.Run(t, new(MotdPublicTestSuite))
}

// TestRules checks the extension against the rules that gohai extension
// validate applies.
func (s *MotdPublicTestSuite) TestRules() {
	extensiontest.Check(s.T(), motd.Motd)
}

// TestCollect runs the extension on a fake host, the way gohai tests its
// built-ins.
func (s *MotdPublicTestSuite) TestCollect() {
	tests := []struct {
		name         string
		files        map[string]string
		validateFunc func(*motd.Info, error)
	}{
		{
			name:  "the fact is the first line of /etc/motd",
			files: map[string]string{"/etc/motd": "Welcome to example-host\nsecond line\n"},
			validateFunc: func(info *motd.Info, err error) {
				s.NoError(err)
				s.Equal("Welcome to example-host", info.FirstLine)
			},
		},
		{
			name:  "no /etc/motd is no fact",
			files: map[string]string{},
			validateFunc: func(info *motd.Info, err error) {
				s.NoError(err)
				s.Nil(info)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			m := motd.Motd
			g, err := gohai.New(
				gohai.WithCollectors(m.Name()),
				gohai.WithSources(source.Sources{FS: sourcetest.FS(s.T(), tt.files)}),
			)
			s.Require().NoError(err)
			facts, err := g.Collect(context.Background())
			s.Require().NoError(err)
			tt.validateFunc(m.From(facts))
		})
	}
}
