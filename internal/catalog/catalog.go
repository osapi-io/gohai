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

// Package catalog describes the built-in collectors for the gohai CLI:
// their names and categories, what each returns, and what each reads from a
// host. It runs each collector on an empty host to find its reads. It is not
// part of the SDK.
package catalog

import (
	"context"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/osapi-io/gohai/internal/jsonfields"
	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Spec is what one collector is: what it returns, how a caller
// builds it on a host of its own, and what it reads from the host. A
// program that reads a host through gohai, such as osapi, gets its facts
// from these collectors, and a fake host of its tests gives each one what
// it reads.
type Spec struct {
	// Name is the collector and the key of its facts, such as services.
	Name string `json:"name"`
	// Category is the group it belongs to, such as software.
	Category string `json:"category"`
	// DefaultEnabled is true when it runs with no --collector flag.
	DefaultEnabled bool `json:"default_enabled"`
	// Dependencies are the collectors that run before it.
	Dependencies []string `json:"dependencies"`
	// Package is its Go package.
	Package string `json:"package"`
	// Constructor builds it on a host of the caller's, such as
	// services.NewWith(src), with src a source.Sources.
	Constructor string `json:"constructor"`
	// Fields are the fields of its facts.
	Fields []Field `json:"fields"`
	// Reads are what it reads from a host of each platform.
	Reads []Reads `json:"reads"`
	// Network is what it reads over the network, through source.Sources'
	// HTTP, such as the metadata service of a cloud, or what
	// collector.Network of an extension says. Empty for a collector that
	// reads only the host.
	Network string `json:"network,omitempty"`
	// Privilege is what it reads that only root can read, and what a run
	// that is not root gives.
	Privilege collector.Privilege `json:"privilege"`
}

// Field is one field of a collector's facts.
type Field struct {
	// Name is the field's JSON name.
	Name string `json:"name"`
	// Type is its Go type.
	Type string `json:"type"`
	// Doc is what it holds, from its doc tag. A field of an extension has
	// one: gohai extension validate refuses a field with none. A built-in
	// field has none, and the page of its collector describes it.
	Doc string `json:"doc,omitempty"`
}

// Reads are what a collector reads from a host of one platform, when the
// host has none of it: the files it opens or looks at and the commands it
// runs, before anything that it reads tells it to read more. With content,
// it also reads under these paths, such as each device under
// /sys/class/net. A collector that reads more on a host with content, a
// collector.ContentReader, adds those reads: ~/ in a file is the home of
// each user.
type Reads struct {
	// Platform is the family, as family.Detect names it, such as debian.
	Platform string `json:"platform"`
	// Files are the files and directories.
	Files []string `json:"files"`
	// Commands are the commands, each with its arguments.
	Commands []string `json:"commands"`
}

// Specs are the built-in collectors, in the order that gohai runs them. The
// reads come from running each collector on an empty host of each platform,
// so they are always what the code does. The list is built once, on the
// first call, and each call returns its own deep copy, so a caller that
// changes a result does not change the next one. The error is of the build:
// the empty host that cannot be made, or a collector that panics.
func Specs() ([]Spec, error) {
	return cloneSpecs(builtSpecs())
}

// cloneSpecs is a deep copy of specs, or err.
func cloneSpecs(
	specs []Spec,
	err error,
) ([]Spec, error) {
	if err != nil {
		return nil, err
	}
	out := make([]Spec, len(specs))
	for i, c := range specs {
		out[i] = c.clone()
	}

	return out, nil
}

// clone is c with copies of its slices.
func (c Spec) clone() Spec {
	c.Dependencies = slices.Clone(c.Dependencies)
	c.Fields = slices.Clone(c.Fields)
	reads := make([]Reads, len(c.Reads))
	for i, r := range c.Reads {
		r.Files = slices.Clone(r.Files)
		r.Commands = slices.Clone(r.Commands)
		reads[i] = r
	}
	c.Reads = reads

	return c
}

// builtSpecs builds the list of Specs once, since each build runs every
// collector on three platforms.
var builtSpecs = sync.OnceValues(func() ([]Spec, error) {
	return builtinSpecs(builtins(), readlog.Sources)
})

// builtinSpecs is buildSpecs of the built-in collectors of keys, with the
// constructor of each, such as dmi.Key.NewWith(src), and the fields of its
// field of gohai.Facts.
func builtinSpecs(
	keys []collector.Extension,
	host func(platform string) (source.Sources, *readlog.Log, error),
) ([]Spec, error) {
	specs, err := buildSpecs(keys, host)
	if err != nil {
		return nil, err
	}
	fields := factFields()
	for i, c := range specs {
		specs[i].Constructor = path.Base(c.Package) + ".Key.NewWith(src)"
		specs[i].Fields = fields[c.Name]
	}

	return specs, nil
}

// buildSpecs is the list of Specs of the collectors of keys, with the empty
// host of each platform from host. The caller sets the constructor and the
// fields of each one.
func buildSpecs(
	keys []collector.Extension,
	host func(platform string) (source.Sources, *readlog.Log, error),
) ([]Spec, error) {
	probe, _, err := host(family.Debian)
	if err != nil {
		return nil, fmt.Errorf("build the collector list: %w", err)
	}
	out := make([]Spec, 0, len(keys))
	for _, k := range keys {
		c := k.NewWith(probe)
		spec := Spec{
			Name:           c.Name(),
			Category:       string(c.Category()),
			DefaultEnabled: c.DefaultEnabled(),
			Dependencies:   append([]string{}, c.Dependencies()...),
			Package:        k.FactType().PkgPath(),
			Privilege:      c.Privilege(),
		}
		// collector.Network says it.
		if n, ok := c.(interface{ Network() string }); ok {
			spec.Network = n.Network()
		}
		for _, platform := range family.Listed() {
			src, log, err := host(platform)
			if err != nil {
				return nil, fmt.Errorf("build the collector list: %w", err)
			}
			more, err := readsOf(k.NewWith(src), platform)
			if err != nil {
				return nil, fmt.Errorf("build the collector list: %w", err)
			}
			spec.Reads = append(spec.Reads, Reads{
				Platform: platform,
				Files:    union(log.Files(), more.Files),
				Commands: union(log.Commands(), more.Commands),
			})
		}
		out = append(out, spec)
	}

	return out, nil
}

// union is the sorted strings of a and b, each one time.
func union(
	a []string,
	b []string,
) []string {
	out := append(make([]string, 0, len(a)+len(b)), a...)
	out = append(out, b...)
	slices.Sort(out)

	return slices.Compact(out)
}

// readsOf runs c on its empty host, so that the log of the host has what c
// reads, and gives the ContentReads of platform of a collector.ContentReader.
// The error of Collect is not a failure: on a host with nothing on it most
// collectors fail, and the log, not the result, is the output. A panic is a
// failure, since c then stops at a read that the log does not show. The
// registry recovers a panic in a run, and this run is not in a registry. The
// ContentReads of an extension is the code of its author, so a panic there
// is a failure too.
func readsOf(
	c collector.Collector,
	platform string,
) (more collector.Reads, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("collector %s panicked: %v", c.Name(), r)
		}
	}()
	_, _ = c.Collect(context.Background(), nil) //nolint:errcheck
	if cr, ok := c.(collector.ContentReader); ok {
		more = cr.ContentReads(platform)
	}

	return more, nil
}

// factFields are the fields of each collector's facts, by the collector's
// name: the fields of the type of the gohai.Facts field whose JSON name it is.
func factFields() map[string][]Field {
	out := map[string][]Field{}
	ft := reflect.TypeFor[gohai.Facts]()
	for i := range ft.NumField() {
		f := ft.Field(i)
		name := jsonName(f)
		t := f.Type
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || name == "-" {
			continue
		}
		out[name] = fieldsOf(t)
	}

	return out
}

// fieldsOf is the fields of the JSON of the struct t, as encoding/json
// encodes them, with their Go types and doc tags, or nil when t has none or
// is not a struct. The fields of an embedded struct with no JSON name are
// fields of t, so each name is a key of the JSON. The doc is a tag, not the
// comment of the field, because the binary has no comments.
func fieldsOf(
	t reflect.Type,
) []Field {
	if t.Kind() != reflect.Struct {
		return nil
	}
	var fields []Field
	for _, f := range jsonfields.Of(t) {
		fields = append(fields, Field{
			Name: f.Name,
			Type: f.Field.Type.String(),
			Doc:  f.Field.Tag.Get("doc"),
		})
	}

	return fields
}

// jsonName is the JSON name of f.
func jsonName(
	f reflect.StructField,
) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" {
		return f.Name
	}

	return name
}
