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

// Package jsonfields lists the fields of a struct as encoding/json encodes
// them. A gohai extension get lists these fields, and a program such as osapi
// makes a fact key of each, so the list is the keys of the JSON of the fact.
package jsonfields

import (
	"cmp"
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// Field is one field of the JSON of a struct.
type Field struct {
	// Name is its JSON name.
	Name string
	// Field is the Go field.
	Field reflect.StructField
	// Struct is the struct that declares the field: the struct itself, or a
	// struct that it embeds.
	Struct reflect.Type
	// index is the path of the field from the struct, as reflect gives it.
	index []int
	// tagged is true when a json tag gives the name.
	tagged bool
}

// Of is the fields of the struct t, in the order of encoding/json, or nil
// when it has none. It follows the rules of encoding/json. A field with the
// tag json:"-" is not in the JSON. The exported fields of an embedded struct,
// or of a pointer to one, with no JSON name, are fields of t. Of two fields
// with one name, the field at the smaller depth wins, then the field whose
// json tag gives the name. Two fields that are still equal are both left out.
func Of(
	t reflect.Type,
) []Field {
	type embedded struct {
		t     reflect.Type
		index []int
	}
	var fields []Field
	visited := map[reflect.Type]bool{}
	var count map[reflect.Type]int
	nextCount := map[reflect.Type]int{}
	next := []embedded{{t: t}}
	for len(next) > 0 {
		current := next
		next = nil
		count, nextCount = nextCount, map[reflect.Type]int{}
		for _, e := range current {
			if visited[e.t] {
				continue
			}
			visited[e.t] = true
			for i := range e.t.NumField() {
				sf := e.t.Field(i)
				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}
				// An unexported embedded struct gives its exported fields.
				if !sf.IsExported() && (!sf.Anonymous || ft.Kind() != reflect.Struct) {
					continue
				}
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				name, _, _ := strings.Cut(tag, ",")
				if !validName(name) {
					name = ""
				}
				index := append(slices.Clone(e.index), i)
				if name != "" || !sf.Anonymous || ft.Kind() != reflect.Struct {
					f := Field{
						Name:   cmp.Or(name, sf.Name),
						Field:  sf,
						Struct: e.t,
						index:  index,
						tagged: name != "",
					}
					fields = append(fields, f)
					// A struct that t embeds two times at one depth gives
					// each field two times, so the field is left out below.
					if count[e.t] > 1 {
						fields = append(fields, f)
					}

					continue
				}
				nextCount[ft]++
				if nextCount[ft] == 1 {
					next = append(next, embedded{t: ft, index: index})
				}
			}
		}
	}

	return dominant(fields)
}

// dominant is the field that wins for each name of fields, in the order of
// their index: the field at the smaller depth, then the tagged field. A name
// with two fields that are equal has no field.
func dominant(
	fields []Field,
) []Field {
	untagged := func(f Field) int {
		if f.tagged {
			return 0
		}

		return 1
	}
	slices.SortFunc(fields, func(a, b Field) int {
		return cmp.Or(
			strings.Compare(a.Name, b.Name),
			cmp.Compare(len(a.index), len(b.index)),
			cmp.Compare(untagged(a), untagged(b)),
			slices.Compare(a.index, b.index),
		)
	})
	var out []Field
	for i := 0; i < len(fields); {
		j := i + 1
		for j < len(fields) && fields[j].Name == fields[i].Name {
			j++
		}
		if j-i == 1 || len(fields[i].index) != len(fields[i+1].index) ||
			fields[i].tagged != fields[i+1].tagged {
			out = append(out, fields[i])
		}
		i = j
	}
	slices.SortFunc(out, func(a, b Field) int { return slices.Compare(a.index, b.index) })

	return out
}

// validName is the check of encoding/json on the name of a json tag. A field
// whose name has another character keeps its Go name.
func validName(
	name string,
) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r) &&
			!unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
