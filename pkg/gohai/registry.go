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
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/registry"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Registry describes the built-in collectors: their names and categories.
// The CLI reads it to list the collectors and to build its flags.
type Registry interface {
	// Names returns the name of each collector, sorted.
	Names() []string
	// NamesInCategory returns the names, sorted, of each collector in cat,
	// or an empty slice when no collector is in cat.
	NamesInCategory(cat string) []string
	// CategoryOf returns the category of the collector called name, or ""
	// when no collector has that name.
	CategoryOf(name string) string
}

// builtinRegistry is the Registry of NewRegistry.
type builtinRegistry struct {
	reg *registry.Registry
}

// NewRegistry returns a Registry of the built-in collectors and of each
// extension that WithExtension gives, or the error of a collector that does
// not register. It reads only the options that add collectors.
func NewRegistry(
	opts ...Option,
) (Registry, error) {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}
	r := registry.NewRegistry()
	if err := registerBuiltins(r, source.Sources{}); err != nil {
		return nil, err
	}
	if _, err := registerExtensions(r, cfg.extensions, source.Sources{}); err != nil {
		return nil, err
	}

	return &builtinRegistry{reg: r}, nil
}

// Names returns the name of each collector, sorted.
func (r *builtinRegistry) Names() []string {
	return r.reg.Names()
}

// NamesInCategory returns the names, sorted, of each collector in cat, or an
// empty slice when no collector is in cat.
func (r *builtinRegistry) NamesInCategory(
	cat string,
) []string {
	return r.reg.NamesInCategory(collector.Category(cat))
}

// CategoryOf returns the category of the collector called name, or "" when
// no collector has that name.
func (r *builtinRegistry) CategoryOf(
	name string,
) string {
	c, ok := r.reg.Get(name)
	if !ok {
		return ""
	}

	return string(c.Category())
}
