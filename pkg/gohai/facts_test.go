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

package gohai

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collectors/platform"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type FactsTestSuite struct {
	suite.Suite
}

func TestFactsTestSuite(t *testing.T) {
	suite.Run(t, new(FactsTestSuite))
}

func (s *FactsTestSuite) TestFlattenMap() {
	tests := []struct {
		name         string
		in           map[string]any
		validateFunc func(map[string]any)
	}{
		{
			name: "scalars",
			in:   map[string]any{"a": 1, "b": "x"},
			validateFunc: func(got map[string]any) {
				s.Equal(map[string]any{"a": 1, "b": "x"}, got)
			},
		},
		{
			name: "nested map",
			in:   map[string]any{"cpu": map[string]any{"total": 8, "model": "intel"}},
			validateFunc: func(got map[string]any) {
				s.Equal(map[string]any{"cpu.total": 8, "cpu.model": "intel"}, got)
			},
		},
		{
			name: "deep nest",
			in:   map[string]any{"a": map[string]any{"b": map[string]any{"c": 1}}},
			validateFunc: func(got map[string]any) {
				s.Equal(map[string]any{"a.b.c": 1}, got)
			},
		},
		{
			name: "a list's elements get an index key",
			in:   map[string]any{"cpu": map[string]any{"flags": []any{"fpu", "sse"}}},
			validateFunc: func(got map[string]any) {
				s.Equal(map[string]any{"cpu.flags.0": "fpu", "cpu.flags.1": "sse"}, got)
			},
		},
		{
			name: "a list of maps flattens each map under its index",
			in: map[string]any{"disks": []any{
				map[string]any{"name": "vda", "size": 10},
				map[string]any{"name": "vdb", "size": 20},
			}},
			validateFunc: func(got map[string]any) {
				s.Equal(map[string]any{
					"disks.0.name": "vda", "disks.0.size": 10,
					"disks.1.name": "vdb", "disks.1.size": 20,
				}, got)
			},
		},
		{
			name: "an empty list or map has no key",
			in:   map[string]any{"flags": []any{}, "labels": map[string]any{}},
			validateFunc: func(got map[string]any) {
				s.Empty(got)
			},
		},
		{
			name: "empty",
			in:   map[string]any{},
			validateFunc: func(got map[string]any) {
				s.Empty(got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(flattenMap(tt.in))
		})
	}
}

func (s *FactsTestSuite) TestSet() {
	type setCase struct {
		name         string
		collName     string
		result       any
		validateFunc func(f *Facts, ok bool)
	}
	tests := []setCase{
		{
			name:     "platform populated",
			collName: "platform",
			result:   &platform.Info{Name: "ubuntu"},
			validateFunc: func(f *Facts, ok bool) {
				s.True(ok)
				s.Require().NotNil(f.Platform)
				s.Equal("ubuntu", f.Platform.Name)
			},
		},
		{
			name:     "wrong type ignored",
			collName: "platform",
			result:   "not an Info",
			validateFunc: func(f *Facts, ok bool) {
				s.False(ok)
				s.Nil(f.Platform)
			},
		},
		{
			name:     "unknown name ignored",
			collName: "nope",
			result:   &platform.Info{Name: "x"},
			validateFunc: func(f *Facts, ok bool) {
				s.False(ok)
				s.Equal(&Facts{}, f)
			},
		},
	}
	// A row for each collector field of Facts, by reflection, so that a new
	// collector is a row with no edit here: set fills the field of the name,
	// and only that field.
	ft := reflect.TypeFor[Facts]()
	for i := range ft.NumField() {
		field := ft.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.Type.Kind() != reflect.Pointer || strings.HasPrefix(name, "_") {
			continue
		}
		value := reflect.New(field.Type.Elem())
		tests = append(tests, setCase{
			name:     "every collector field: " + name,
			collName: name,
			result:   value.Interface(),
			validateFunc: func(f *Facts, ok bool) {
				s.True(ok)
				want := &Facts{}
				reflect.ValueOf(want).Elem().Field(i).Set(value)
				s.Equal(want, f)
			},
		})
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			f := &Facts{}
			ok := f.set(tt.collName, tt.result)
			tt.validateFunc(f, ok)
		})
	}
}

func (s *FactsTestSuite) TestBuiltin() {
	type builtinCase struct {
		name         string
		facts        *Facts
		collName     string
		validateFunc func(v any, ok bool)
	}
	tests := []builtinCase{
		{
			name:     "unknown name has no fact",
			facts:    &Facts{Platform: &platform.Info{Name: "ubuntu"}},
			collName: "nope",
			validateFunc: func(v any, ok bool) {
				s.False(ok)
				s.Nil(v)
			},
		},
	}
	// Two rows for each collector field of Facts, by reflection, so that a
	// new collector is a row with no edit here: builtin gives the field of
	// the name, and false for a nil field.
	ft := reflect.TypeFor[Facts]()
	for i := range ft.NumField() {
		field := ft.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.Type.Kind() != reflect.Pointer || strings.HasPrefix(name, "_") {
			continue
		}
		value := reflect.New(field.Type.Elem())
		f := &Facts{}
		reflect.ValueOf(f).Elem().Field(i).Set(value)
		tests = append(tests, builtinCase{
			name:     "every collector field: " + name,
			facts:    f,
			collName: name,
			validateFunc: func(v any, ok bool) {
				s.True(ok)
				s.Same(value.Interface(), v)
			},
		}, builtinCase{
			name:     "every collector field, with no fact: " + name,
			facts:    &Facts{},
			collName: name,
			validateFunc: func(_ any, ok bool) {
				s.False(ok)
			},
		})
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.facts.builtin(tt.collName))
		})
	}
}

func (s *FactsTestSuite) TestCountPopulated() {
	tests := []struct {
		name         string
		facts        *Facts
		validateFunc func(got int)
	}{
		{
			name:  "empty",
			facts: &Facts{},
			validateFunc: func(got int) {
				s.Zero(got)
			},
		},
		{
			name:  "platform only",
			facts: &Facts{Platform: &platform.Info{}},
			validateFunc: func(got int) {
				s.Equal(1, got)
			},
		},
		{
			// Every collector field set, by reflection, so a field that
			// countPopulated does not count fails here. The want is the
			// count of the built-in collectors, one for each field.
			name:  "every collector field populated",
			facts: everyCollectorField(),
			validateFunc: func(got int) {
				s.Equal(len(builtinCollectors(source.Sources{})), got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.facts.countPopulated())
		})
	}
}

// everyCollectorField is a Facts with each collector field set, and
// _timings, which is not a collector, set too.
func everyCollectorField() *Facts {
	f := &Facts{Timings: &Timings{}}
	v := reflect.ValueOf(f).Elem()
	for i := range v.NumField() {
		field := v.Type().Field(i)
		if field.Type.Kind() == reflect.Pointer && field.Name != "Timings" {
			v.Field(i).Set(reflect.New(field.Type.Elem()))
		}
	}

	return f
}
