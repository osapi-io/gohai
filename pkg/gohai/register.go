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
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// registered holds the extensions that Register got, in the order of the
// calls. It is the one global state of gohai.
var registered struct {
	sync.Mutex
	list []collector.Extension
}

// Register adds e to every Gohai that New builds, and to what the gohai CLI
// lists, collects and validates. An extension module calls it from init:
//
//	var Raid = collector.New("acme.raid", collector.CategoryHardware, collect)
//
//	func init() { gohai.Register(Raid) }
//
// Thus a program that imports the module, or a gohai binary that
// gohai xbuild built with it, has the extension with no other code.
//
// It is the one global state of gohai, as sql.Register is the one of
// database/sql: an import that registers is how a binary gets a module with
// no code that names it. Register runs in init, so it returns no error, and
// gohai code does not panic. New returns the error instead, and names
// Register as its cause: for a nil extension, and for two registered
// extensions with one name, such as two modules that use one name. New
// checks the rest of a registered extension as it checks one of
// WithExtension. Register keeps e once: another call with e, or
// WithExtension(e) for a registered e, adds nothing. It is safe to call
// from more than one goroutine.
func Register(
	e collector.Extension,
) {
	registered.Lock()
	defer registered.Unlock()
	if e != nil && slices.Contains(registered.list, e) {
		return
	}
	registered.list = append(registered.list, e)
}

// checkRegistered is the error of the extensions that Register got, or
// nil: a nil extension, or two extensions with one name. Register cannot
// return it, so New does, with Register as the cause.
func checkRegistered(
	list []collector.Extension,
) error {
	seen := map[string]bool{}
	for _, e := range list {
		if e == nil || reflect.ValueOf(e).IsNil() {
			return errors.New(
				"gohai.Register got a nil extension, not the result of collector.New",
			)
		}
		if seen[e.Name()] {
			return fmt.Errorf(
				"gohai.Register got two extensions named %q: "+
					"two modules in this binary register one name, and each needs its own",
				e.Name(),
			)
		}
		seen[e.Name()] = true
	}

	return nil
}

// Extensions are the extensions that Register got, in the order of the
// calls. The slice is a copy.
func Extensions() []collector.Extension {
	registered.Lock()
	defer registered.Unlock()

	return slices.Clone(registered.list)
}

// extensionsOf is the registered extensions, then each extension of
// WithExtension that is not one of them.
func extensionsOf(
	cfg config,
) []collector.Extension {
	out := Extensions()
	for _, e := range cfg.extensions {
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}

	return out
}

// BuiltinNames are the names of the built-in collectors, in the order of
// the catalog. An extension can depend on one of them. extensiontest reads
// them to check the dependencies of an extension.
func BuiltinNames() []string {
	// Each collector is built for one family, so nothing reads the host.
	src := source.Sources{Family: family.Debian}
	cs := builtinCollectors(src)
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Name())
	}

	return out
}
