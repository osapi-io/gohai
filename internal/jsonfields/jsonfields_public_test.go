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

package jsonfields_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/jsonfields"
)

type JsonfieldsPublicTestSuite struct {
	suite.Suite
}

func TestJsonfieldsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(JsonfieldsPublicTestSuite))
}

// plain has a tagged field, a field with no tag, a field that JSON skips,
// and an unexported field.
type plain struct {
	Disks  int `json:"disks,omitempty"`
	Level  string
	Secret string `json:"-"`
	note   string
}

// Slots is a struct that the facts below embed.
type Slots struct {
	Slot int `json:"slot"`
	Bay  int
}

// slots is an unexported struct that a fact embeds.
type slots struct {
	Spare int `json:"spare"`
}

// embedsStruct embeds a struct, and an unexported struct, with no JSON name.
type embedsStruct struct {
	Slots
	slots
	Disks int `json:"disks"`
}

// embedsPointer embeds a pointer to a struct with no JSON name.
type embedsPointer struct {
	*Slots
	Disks int `json:"disks"`
}

// embedsNamed embeds a struct with a JSON name.
type embedsNamed struct {
	Slots `    json:"slots"`
	Disks int `json:"disks"`
}

// shadows has a field with the JSON name of a field of the struct that it
// embeds, at a smaller depth.
type shadows struct {
	Slots
	Slot string `json:"slot"`
}

// Size and Tagged are two structs with a field of the JSON name Size: one
// field has a json tag, and one has none.
type (
	Size   struct{ Size int }
	Tagged struct {
		Count int `json:"Size"`
	}
)

// tagWins embeds two structs whose fields have one name at one depth, and
// only one of them has a json tag.
type tagWins struct {
	Size
	Tagged
}

// Other is a struct with a field of the JSON name Size, and no json tag.
type Other struct{ Size int }

// ambiguous embeds two structs whose fields have one name at one depth, and
// neither has a json tag.
type ambiguous struct {
	Size
	Other
	Disks int `json:"disks"`
}

// Left and Right both embed Size, so a struct that embeds both has the
// fields of Size two times at one depth.
type (
	Left  struct{ Size }
	Right struct{ Size }
)

// twice has the fields of Size two times at one depth, through Left and
// Right.
type twice struct {
	Left
	Right
	Disks int `json:"disks"`
}

// Node embeds a pointer to its own type.
type Node struct {
	*Node
	Value int `json:"value"`
}

// names is the JSON name of each field.
func names(
	fields []jsonfields.Field,
) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Name)
	}

	return out
}

func (s *JsonfieldsPublicTestSuite) TestOf() {
	tests := []struct {
		name         string
		value        any
		validateFunc func([]jsonfields.Field)
	}{
		{
			name:  "a struct gives its exported fields that JSON has, by their JSON names",
			value: plain{Disks: 1, note: "not in the JSON"},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"disks", "Level"}, names(got))
			},
		},
		{
			name: "a json tag name that encoding/json ignores keeps the Go name",
			// A struct of the run, so that the lint does not refuse the tag.
			value: reflect.New(reflect.StructOf([]reflect.StructField{{
				Name: "Odd",
				Type: reflect.TypeFor[int](),
				Tag:  `json:"'"`,
			}})).Elem().Interface(),
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"Odd"}, names(got))
			},
		},
		{
			name:  "an embedded struct with no JSON name gives its fields",
			value: embedsStruct{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"slot", "Bay", "spare", "disks"}, names(got))
			},
		},
		{
			name:  "an embedded pointer to a struct with no JSON name gives its fields, each with the struct that declares it",
			value: embedsPointer{Slots: &Slots{}},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"slot", "Bay", "disks"}, names(got))
				s.Equal("Slot", got[0].Field.Name)
				s.Equal(reflect.TypeFor[Slots](), got[0].Struct)
				s.Equal(reflect.TypeFor[embedsPointer](), got[2].Struct)
			},
		},
		{
			name:  "an embedded struct with a JSON name is one field",
			value: embedsNamed{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"slots", "disks"}, names(got))
			},
		},
		{
			name:  "a field at a smaller depth shadows the field of an embedded struct",
			value: shadows{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"Bay", "slot"}, names(got))
			},
		},
		{
			name:  "at one depth, the field with a json tag wins",
			value: tagWins{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"Size"}, names(got))
				s.Equal("Count", got[0].Field.Name)
			},
		},
		{
			name:  "at one depth, two fields with no json tag are both left out",
			value: ambiguous{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"disks"}, names(got))
			},
		},
		{
			name:  "a struct that is embedded two times at one depth gives no field",
			value: twice{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"disks"}, names(got))
			},
		},
		{
			name:  "a struct that embeds itself gives each field one time",
			value: Node{},
			validateFunc: func(got []jsonfields.Field) {
				s.Equal([]string{"value"}, names(got))
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			fields := jsonfields.Of(reflect.TypeOf(tt.value))
			tt.validateFunc(fields)

			// The names are the keys of the JSON of the same value.
			b, err := json.Marshal(tt.value)
			s.Require().NoError(err)
			var keys map[string]any
			s.Require().NoError(json.Unmarshal(b, &keys))
			s.Len(keys, len(fields))
			for _, n := range names(fields) {
				s.Contains(keys, n)
			}
		})
	}
}
