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

// Package unmapped finds each key of a collector's source that no field of
// its fact maps. A test of a collector gives the keys of the source and of
// the fact, and decides each key of the source: a field of the fact that
// maps it, or a reason that the fact drops it. Problems then names each key
// with no decision, so a new key of a source fails the test, and a dropped
// key is a decision that the test shows.
package unmapped

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Keys are the paths of the leaves of v, sorted, each one time. v is a JSON
// document as []byte, or a value that encoding/json encodes, such as a
// fact. A key of an object joins its parent with ".", and an item of an
// array adds "[]" to its parent. An empty object or array is a leaf, so
// its key stays.
func Keys(
	v any,
) ([]string, error) {
	doc, ok := v.([]byte)
	if !ok {
		var err error
		if doc, err = json.Marshal(v); err != nil {
			return nil, fmt.Errorf("encode: %w", err)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var tree any
	if err := dec.Decode(&tree); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	keys := map[string]bool{}
	walk(tree, "", keys)

	return slices.Sorted(maps.Keys(keys)), nil
}

// walk adds the key of each leaf of v, below the key at, to keys.
func walk(
	v any,
	at string,
	keys map[string]bool,
) {
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 {
			keys[at] = true
		}
		for k, child := range t {
			if at != "" {
				k = at + "." + k
			}
			walk(child, k, keys)
		}
	case []any:
		if len(t) == 0 {
			keys[at+"[]"] = true
		}
		for _, child := range t {
			walk(child, at+"[]", keys)
		}
	default:
		keys[at] = true
	}
}

// Problems are the problems of the decisions about the keys of a source:
// a key of source that neither mapped nor dropped decides, a key that both
// decide, a decided key that source does not have, and a key of mapped
// whose field is not a key of fact. mapped names the key of the fact for
// each key of the source that it maps, and dropped gives the reason for
// each key that the fact drops. Problems is empty when each key of source
// has one decision, and each mapped field is in fact.
func Problems(
	source []string,
	fact []string,
	mapped map[string]string,
	dropped map[string]string,
) []string {
	var problems []string
	for _, k := range source {
		_, m := mapped[k]
		_, d := dropped[k]
		switch {
		case m && d:
			problems = append(problems, "key "+k+" is mapped and dropped")
		case !m && !d:
			problems = append(problems, "key "+k+" of the source is not mapped or dropped")
		}
	}
	for _, list := range []map[string]string{mapped, dropped} {
		for k := range list {
			if !slices.Contains(source, k) {
				problems = append(problems, "key "+k+" is not a key of the source")
			}
		}
	}
	for k, f := range mapped {
		if !slices.Contains(fact, f) {
			problems = append(problems, "key "+k+" maps to "+f+", which is not a key of the fact")
		}
	}
	slices.Sort(problems)

	return problems
}
