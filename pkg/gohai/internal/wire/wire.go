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

// Package wire gives a built-in collector variant its sources. A variant
// holds each source in an exported field of a fixed name and type, and Wire
// sets the fields by reflection. The contract is internal to gohai: the
// collect function of a built-in gets its sources as an argument, as an
// extension's does, and gives them to its variant with Wire.
package wire

import (
	"net/http"
	"reflect"
	"time"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

var (
	fsType       = reflect.TypeFor[avfs.VFS]()
	execType     = reflect.TypeFor[source.Runner]()
	nowType      = reflect.TypeFor[func() time.Time]()
	resolverType = reflect.TypeFor[source.Resolver]()
	httpType     = reflect.TypeFor[http.RoundTripper]()
	familyType   = reflect.TypeFor[string]()
)

// sourceFields are the exported fields of a collector variant that hold a
// source, and the type each must have.
var sourceFields = []struct {
	name string
	typ  reflect.Type
}{
	{"FS", fsType},
	{"Exec", execType},
	{"Now", nowType},
	{"Resolver", resolverType},
	{"HTTP", httpType},
	{"Family", familyType},
}

// Wired is nil, or a func that Wire calls with each variant that it gave
// its sources. The test of the built-in collectors of gohai sets it, and
// checks that each source field of each variant has the source of the
// caller: a field that Wire does not set reads the real host under a fake
// host, and nothing else would say so.
var Wired func(c any)

// Wire gives the collector variant c the sources of src, and returns c. It
// sets the exported fields of the variant that hold a source: FS (an
// avfs.VFS), Exec (a source.Runner), Now (a func() time.Time), Resolver
// (a source.Resolver), HTTP (an http.RoundTripper) and Family (a string,
// the family that collector.Family gives for src). A field the variant does not have
// is not set. A zero source in src is the real host's, except
// a zero HTTP, which stays nil: the shared transport of the cloud
// collectors. A field with one of those names and a different type gets
// its zero value, so the variant cannot read the real host through it with
// nothing to say so: its tests on a fake host fail.
func Wire[C any](
	c C,
	src source.Sources,
) C {
	v := reflect.ValueOf(c)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return c
	}
	src.Family = collector.Family(src)
	src = src.Defaults()
	s := v.Elem()
	values := map[string]any{
		"FS": src.FS, "Exec": src.Exec, "Now": src.Now, "Resolver": src.Resolver,
		"HTTP": src.HTTP, "Family": src.Family,
	}
	for _, sf := range sourceFields {
		f := s.FieldByName(sf.name)
		if !f.IsValid() || !f.CanSet() {
			continue
		}
		if f.Type() != sf.typ {
			f.Set(reflect.Zero(f.Type()))
			continue
		}
		// A zero HTTP stays zero: the cloud collectors' shared transport.
		if values[sf.name] == nil {
			continue
		}
		f.Set(reflect.ValueOf(values[sf.name]))
	}
	if Wired != nil {
		Wired(c)
	}

	return c
}
