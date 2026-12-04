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
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collector/mocks"
)

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// raidInfo is the fact of the test extension.
type raidInfo struct {
	Disks int `json:"disks"`
}

func (s *ExtensionPublicTestSuite) TestIsExtensionName() {
	tests := []struct {
		name         string
		in           string
		validateFunc func(bool)
	}{
		{
			name:         "a vendor and a name is an extension name",
			in:           "acme.raid",
			validateFunc: func(ok bool) { s.True(ok) },
		},
		{
			name:         "a vendor and a name with a hyphen and an underscore is an extension name",
			in:           "acme-corp.raid_array",
			validateFunc: func(ok bool) { s.True(ok) },
		},
		{
			name:         "a built-in name has no vendor",
			in:           "kernel_modules",
			validateFunc: func(ok bool) { s.False(ok) },
		},
		{
			name:         "an upper case letter is not in an extension name",
			in:           "Acme.raid",
			validateFunc: func(ok bool) { s.False(ok) },
		},
		{
			name:         "two dots are not an extension name",
			in:           "acme.raid.disks",
			validateFunc: func(ok bool) { s.False(ok) },
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(collector.IsExtensionName(tt.in))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestOf() {
	tests := []struct {
		name         string
		of           collector.Of[raidInfo]
		validateFunc func(collector.Of[raidInfo])
	}{
		{
			name: "an Of runs by default, with no dependencies, under its name",
			of:   collector.NewOf[raidInfo]("acme.raid"),
			validateFunc: func(o collector.Of[raidInfo]) {
				s.Equal("acme.raid", o.Name())
				s.Equal("acme.raid", o.Key().Name())
				s.True(o.DefaultEnabled())
				s.Nil(o.Dependencies())
				s.Equal(reflect.TypeFor[raidInfo](), o.FactType())
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.of)
		})
	}
}

func (s *ExtensionPublicTestSuite) TestFrom() {
	of := collector.NewOf[raidInfo]("acme.raid")
	tests := []struct {
		name         string
		reader       func(*gomock.Controller) collector.FactReader
		validateFunc func(*raidInfo, bool)
	}{
		{
			name:   "no facts have no fact",
			reader: func(*gomock.Controller) collector.FactReader { return nil },
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
		{
			name: "a nil pointer to facts has no fact",
			reader: func(*gomock.Controller) collector.FactReader {
				var m *mocks.MockFactReader

				return m
			},
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
		{
			name: "facts with no entry of the extension have no fact",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(of.Key()).Return(nil, false)

				return m
			},
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
		{
			name: "the fact of a run reads back as the same value",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(of.Key()).Return(&raidInfo{Disks: 2}, true)

				return m
			},
			validateFunc: func(info *raidInfo, ok bool) {
				s.True(ok)
				s.Equal(&raidInfo{Disks: 2}, info)
			},
		},
		{
			name: "a fact from JSON reads back typed",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(of.Key()).Return(json.RawMessage(`{"disks":3}`), true)

				return m
			},
			validateFunc: func(info *raidInfo, ok bool) {
				s.True(ok)
				s.Equal(&raidInfo{Disks: 3}, info)
			},
		},
		{
			name: "a fact from JSON that is not the type of the extension has no fact",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(of.Key()).Return(json.RawMessage(`"three disks"`), true)

				return m
			},
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
		{
			name: "a fact of another type has no fact",
			reader: func(ctrl *gomock.Controller) collector.FactReader {
				m := mocks.NewMockFactReader(ctrl)
				m.EXPECT().Fact(of.Key()).Return(3, true)

				return m
			},
			validateFunc: func(info *raidInfo, ok bool) {
				s.False(ok)
				s.Nil(info)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			ctrl := gomock.NewController(s.T())
			tt.validateFunc(of.From(tt.reader(ctrl)))
		})
	}
}
