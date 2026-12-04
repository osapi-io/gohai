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
	"encoding/json"
	"reflect"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// Extension gives a collector of a program that uses gohai the parts that
// make it an extension: its name, its default selection, no dependencies,
// and From, which reads its fact back as a T. Embed it in the collector, and
// write Category and Collect. Collect returns a *T, or nil for no fact.
//
//	type Collector struct {
//		gohai.Extension[Info]
//		FS avfs.VFS
//	}
//
//	func New() *Collector {
//		return &Collector{Extension: gohai.NewExtension[Info]("acme.raid")}
//	}
//
// A caller registers it with WithExtension, then reads its fact with From,
// with no name and no type assertion:
//
//	r := raid.New()
//	g, _ := gohai.New(gohai.WithExtension(r))
//	facts, _ := g.Collect(ctx)
//	info, ok := r.From(facts)
type Extension[T any] struct {
	name string
}

// NewExtension is the Extension of the collector named name. The name is
// <vendor>.<name>, in lower case, such as "acme.raid": gohai.New refuses
// another form.
func NewExtension[T any](
	name string,
) Extension[T] {
	return Extension[T]{name: name}
}

// Name is the name that NewExtension got.
func (e Extension[T]) Name() string {
	return e.name
}

// DefaultEnabled is true: a caller that registers an extension wants it to
// run with the default set. A collector overrides it to be opt-in.
func (e Extension[T]) DefaultEnabled() bool {
	return true
}

// Dependencies is none. A collector that reads a built-in overrides it.
func (e Extension[T]) Dependencies() []string {
	return nil
}

// From is the fact of the extension in f, and true, or false when f has no
// fact of it. f can come from Collect, or from JSON that Facts encoded.
func (e Extension[T]) From(
	f *Facts,
) (*T, bool) {
	if f == nil {
		return nil, false
	}
	switch v := f.ext[e.name].(type) {
	case *T:
		return v, true
	case json.RawMessage:
		var out T
		if err := json.Unmarshal(v, &out); err != nil {
			return nil, false
		}

		return &out, true
	default:
		return nil, false
	}
}

// holds reports whether v is a fact of the extension: a *T.
func (e Extension[T]) holds(
	v any,
) bool {
	_, ok := v.(*T)

	return ok
}

// extensionName is the name that NewExtension gave, which From reads. A
// collector that writes its own Name method gives another, and gohai.New
// refuses it.
func (e Extension[T]) extensionName() string {
	return e.name
}

// factType is T, the type of the extension's fact, which the specs and the
// schema of an extension read.
func (e Extension[T]) factType() reflect.Type {
	return reflect.TypeFor[T]()
}

// ExtensionCollector is a collector that embeds Extension, which
// WithExtension takes. Only a type that embeds Extension has holds, so each
// extension reads its fact back with From, typed.
type ExtensionCollector interface {
	collector.Collector
	extensionMethods
}

// extensionMethods are the methods that Extension gives to ExtensionCollector,
// and that no other type can give. The check keeps them in the build.
type extensionMethods interface {
	holds(v any) bool
	factType() reflect.Type
	extensionName() string
}

var _ extensionMethods = Extension[struct{}]{}

// copyOf is a new value of the extension c with the fields of c, so a spec
// gives it other sources and leaves c as the caller made it. c is a pointer
// to a struct, as an extension that embeds Extension is; another c is c.
func copyOf(
	c ExtensionCollector,
) ExtensionCollector {
	v := reflect.ValueOf(c)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return c
	}
	cp := reflect.New(v.Elem().Type())
	cp.Elem().Set(v.Elem())
	out, _ := cp.Interface().(ExtensionCollector) //nolint:errcheck // cp has c's type.

	return out
}
