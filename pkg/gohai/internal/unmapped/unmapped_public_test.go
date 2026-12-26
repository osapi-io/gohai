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

package unmapped_test

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/internal/unmapped"
)

type UnmappedPublicTestSuite struct {
	suite.Suite
}

func TestUnmappedPublicTestSuite(t *testing.T) {
	suite.Run(t, new(UnmappedPublicTestSuite))
}

func (s *UnmappedPublicTestSuite) TestKeys() {
	type fact struct {
		Name  string            `json:"name"`
		Disks []string          `json:"disks"`
		Tags  map[string]string `json:"tags"`
	}
	tests := []struct {
		name         string
		v            any
		validateFunc func([]string, error)
	}{
		{
			name: "a JSON document gives the path of each leaf, an array item as []",
			v:    []byte(`{"b": {"c": 1, "d": [{"e": true}, {"f": null}]}, "a": "x"}`),
			validateFunc: func(got []string, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"a", "b.c", "b.d[].e", "b.d[].f"}, got)
			},
		},
		{
			name: "a value is encoded first, and an empty object or array keeps its key",
			v:    fact{Name: "example", Disks: []string{}, Tags: map[string]string{}},
			validateFunc: func(got []string, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"disks[]", "name", "tags"}, got)
			},
		},
		{
			name: "an item of each array gives its key one time",
			v:    []byte(`[["a", "b"], ["c"]]`),
			validateFunc: func(got []string, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"[][]"}, got)
			},
		},
		{
			name: "a value that JSON cannot encode is an error",
			v:    make(chan int),
			validateFunc: func(got []string, err error) {
				s.ErrorContains(err, "encode")
				s.Nil(got)
			},
		},
		{
			name: "a document that is not JSON is an error",
			v:    []byte(`{"a":`),
			validateFunc: func(got []string, err error) {
				s.ErrorContains(err, "decode")
				s.Nil(got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(unmapped.Keys(tt.v))
		})
	}
}

func (s *UnmappedPublicTestSuite) TestProblems() {
	tests := []struct {
		name         string
		source       []string
		fact         []string
		mapped       map[string]string
		dropped      map[string]string
		validateFunc func([]string)
	}{
		{
			name:    "each key decided one time, and each field in the fact, is no problem",
			source:  []string{"instance-id", "user-data"},
			fact:    []string{"id"},
			mapped:  map[string]string{"instance-id": "id"},
			dropped: map[string]string{"user-data": "secret"},
			validateFunc: func(got []string) {
				s.Empty(got)
			},
		},
		{
			name:    "each kind of problem is named, sorted",
			source:  []string{"a", "b", "c"},
			fact:    []string{"x"},
			mapped:  map[string]string{"a": "x", "b": "y", "z": "x"},
			dropped: map[string]string{"a": "secret", "w": "gone"},
			validateFunc: func(got []string) {
				s.Equal([]string{
					"key a is mapped and dropped",
					"key b maps to y, which is not a key of the fact",
					"key c of the source is not mapped or dropped",
					"key w is not a key of the source",
					"key z is not a key of the source",
				}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(unmapped.Problems(tt.source, tt.fact, tt.mapped, tt.dropped))
		})
	}
}
