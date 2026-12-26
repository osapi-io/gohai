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

package sourcetest_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type TreePublicTestSuite struct {
	suite.Suite
}

func TestTreePublicTestSuite(t *testing.T) {
	suite.Run(t, new(TreePublicTestSuite))
}

func (s *TreePublicTestSuite) TestTree() {
	tree := sourcetest.Tree(map[string]string{
		"http://192.0.2.1/latest/meta-data/instance-id":               "i-0example",
		"http://192.0.2.1/latest/meta-data/placement/region":          "example-1",
		"http://192.0.2.1/latest/meta-data/public-keys/":              "0=example",
		"http://192.0.2.1/latest/meta-data/public-keys/0/openssh-key": "ssh-ed25519 AAAA",
	})
	tests := []struct {
		name         string
		url          string
		validateFunc func(status int, body string)
	}{
		{
			name: "a leaf answers its body",
			url:  "http://192.0.2.1/latest/meta-data/instance-id",
			validateFunc: func(status int, body string) {
				s.Equal(http.StatusOK, status)
				s.Equal("i-0example", body)
			},
		},
		{
			name: "a directory lists its entries, a directory with a slash",
			url:  "http://192.0.2.1/latest/meta-data/",
			validateFunc: func(status int, body string) {
				s.Equal(http.StatusOK, status)
				s.Equal("instance-id\nplacement/\npublic-keys/", body)
			},
		},
		{
			name: "the root lists the first directory",
			url:  "http://192.0.2.1/",
			validateFunc: func(status int, body string) {
				s.Equal(http.StatusOK, status)
				s.Equal("latest/", body)
			},
		},
		{
			name: "a directory that the leaves give keeps its body",
			url:  "http://192.0.2.1/latest/meta-data/public-keys/",
			validateFunc: func(status int, body string) {
				s.Equal(http.StatusOK, status)
				s.Equal("0=example", body)
			},
		},
		{
			name: "a path that is not in the tree answers 404",
			url:  "http://192.0.2.1/latest/user-data",
			validateFunc: func(status int, _ string) {
				s.Equal(http.StatusNotFound, status)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			req, err := http.NewRequest(http.MethodGet, tt.url, nil)
			s.Require().NoError(err)
			resp, err := tree.RoundTrip(req)
			s.Require().NoError(err)
			b, err := io.ReadAll(resp.Body)
			s.Require().NoError(err)
			tt.validateFunc(resp.StatusCode, string(b))
		})
	}
}
