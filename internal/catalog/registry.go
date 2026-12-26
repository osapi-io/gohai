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

package catalog

import (
	"slices"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Registry is the names and the categories of the built-in collectors and
// of the registered extensions. The CLI reads it to list the collectors and
// to build its flags.
type Registry struct {
	category map[string]collector.Category
}

// extensionsFn is gohai.Extensions, which a test replaces.
var extensionsFn = gohai.Extensions

// NewRegistry is the Registry of the built-in collectors, and of each
// extension that gohai.Register got, such as in a binary that gohai xbuild
// built.
func NewRegistry() *Registry {
	r := &Registry{category: map[string]collector.Category{}}
	for _, k := range builtins() {
		r.category[k.Name()] = k.NewWith(source.Sources{}).Category()
	}
	for _, e := range extensionsFn() {
		r.category[e.Name()] = e.NewWith(source.Sources{}).Category()
	}

	return r
}

// Names returns the name of each collector, sorted.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.category))
	for n := range r.category {
		names = append(names, n)
	}
	slices.Sort(names)

	return names
}

// NamesInCategory returns the names, sorted, of each collector in cat, or an
// empty slice when no collector is in cat.
func (r *Registry) NamesInCategory(
	cat string,
) []string {
	names := []string{}
	for _, n := range r.Names() {
		if string(r.category[n]) == cat {
			names = append(names, n)
		}
	}

	return names
}

// CategoryOf returns the category of the collector called name, or "" when
// no collector has that name.
func (r *Registry) CategoryOf(
	name string,
) string {
	return string(r.category[name])
}
