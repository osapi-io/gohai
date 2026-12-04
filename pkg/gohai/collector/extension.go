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

package collector

import (
	"encoding/json"
	"reflect"

	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
)

// ExtensionPattern is the form of the name of an extension:
// <vendor>.<name>, in lower case, such as "acme.raid". A built-in name has
// no dot, so the two cannot meet.
const ExtensionPattern = `^[a-z0-9]+(-[a-z0-9]+)*\.[a-z0-9]+([_-][a-z0-9]+)*$`

// extensionName is ExtensionPattern, compiled.
var extensionName = pattern.New(ExtensionPattern)

// IsExtensionName reports whether name has the form of the name of an
// extension: <vendor>.<name>, in lower case, such as "acme.raid".
func IsExtensionName(
	name string,
) bool {
	return extensionName.MatchString(name)
}

// Key is the name of an extension in the facts of a run. Only NewOf makes
// one, so a caller reads the fact of an extension through its Of, not
// through a string.
type Key struct {
	name string
}

// Name is the name of the extension, such as "acme.raid".
func (k Key) Name() string {
	return k.name
}

// FactReader is what From reads: the facts of a run, such as *gohai.Facts.
// Fact is the fact of the extension k, as Collect returned it or as JSON
// gave it back, and true, or false when the facts have none.
type FactReader interface {
	Fact(k Key) (any, bool)
}

// Of gives a collector of a program that uses gohai the parts that make it
// an extension: its name, its default selection, no dependencies, and From,
// which reads its fact back as a T. Embed it in the collector, and write
// Category and Collect. Collect returns a *T, or nil for no fact.
//
//	type Collector struct {
//		collector.Of[Info]
//		FS avfs.VFS
//	}
//
//	func New() *Collector {
//		return &Collector{Of: collector.NewOf[Info]("acme.raid")}
//	}
//
// A caller registers it with gohai.WithExtension, then reads its fact with
// From, with no name and no type assertion:
//
//	r := raid.New()
//	g, _ := gohai.New(gohai.WithExtension(r), gohai.WithDefaults())
//	facts, _ := g.Collect(ctx)
//	info, ok := r.From(facts)
type Of[T any] struct {
	key Key
}

// NewOf is the Of of the extension called name. The name is
// <vendor>.<name>, in lower case, such as "acme.raid": gohai.New refuses
// another form.
func NewOf[T any](
	name string,
) Of[T] {
	return Of[T]{key: Key{name: name}}
}

// Name is the name that NewOf got.
func (o Of[T]) Name() string {
	return o.key.name
}

// Key is the key of the extension's fact, which gohai stores the fact under.
func (o Of[T]) Key() Key {
	return o.key
}

// DefaultEnabled is true: a caller that registers an extension wants it to
// run with the default set. A collector overrides it to be opt-in.
func (o Of[T]) DefaultEnabled() bool {
	return true
}

// Dependencies is none. A collector that reads a built-in overrides it.
func (o Of[T]) Dependencies() []string {
	return nil
}

// FactType is T, the type of the extension's fact. gohai checks the result
// of Collect against it, and builds the spec and the schema from it.
func (o Of[T]) FactType() reflect.Type {
	return reflect.TypeFor[T]()
}

// From is the fact of the extension in f, and true, or false when f has no
// fact of it. f can come from a run, or from JSON that the facts encoded.
func (o Of[T]) From(
	f FactReader,
) (*T, bool) {
	if f == nil {
		return nil, false
	}
	if rv := reflect.ValueOf(f); rv.Kind() == reflect.Pointer && rv.IsNil() {
		return nil, false
	}
	v, ok := f.Fact(o.key)
	if !ok {
		return nil, false
	}
	switch v := v.(type) {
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

// Extension is a collector of a program that uses gohai, which
// gohai.WithExtension takes. It embeds Of, which gives it Key and FactType.
type Extension interface {
	Collector
	Key() Key
	FactType() reflect.Type
}
