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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/osapi-io/gohai/pkg/gohai/internal/pattern"
	"github.com/osapi-io/gohai/pkg/gohai/source"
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

// errNoCollect is the error of a collector with no collect function: one
// that New got nil for, or the zero Of.
var errNoCollect = errors.New("no collect function")

// Key is the name of a collector in the facts of a run. Only New makes
// one, so a caller reads the fact of a collector through its Of, not
// through a string. The zero Key names no collector, and no facts have it.
type Key struct {
	name string
}

// Name is the name of the collector, such as "dmi" or "acme.raid".
func (k Key) Name() string {
	return k.name
}

// FactReader is what From reads: the facts of a run, such as *gohai.Facts,
// or the prior of a collect function, which holds the facts of the
// collectors that finished before it. Fact is the fact of the collector k,
// and true, or false when there is none. The fact is the *T that the
// collect function of k returned, or its JSON as a json.RawMessage.
type FactReader interface {
	Fact(k Key) (any, bool)
}

// CollectFunc reads the fact of a collector. It reads the host only
// through src: its files, its commands, its clock, its family, its resolver
// and its HTTP transport. A zero field of src is the real host's, except
// HTTP, which is nil for the default transport. prior holds the facts of
// the collectors that finished before it: the From of the key of a
// dependency reads its fact, such as dmi.Key.From(prior). It returns nil,
// and no error, when the host does not have the fact, and ErrUnsupported
// on a platform with nothing to read.
type CollectFunc[T any] func(
	ctx context.Context,
	src source.Sources,
	prior FactReader,
) (*T, error)

// Option changes a collector that New makes.
type Option func(*options)

// options are the settings of a collector that its Options give.
type options struct {
	optIn        bool
	deps         []string
	privilege    Privilege
	contentReads func(platform string) Reads
	network      string
}

// OptIn makes the collector run only when a caller names it, such as with
// gohai.WithCollectors or gohai.WithEnabled, not with the default set. Use
// it for a read that is slow, needs privilege, or returns a lot.
func OptIn() Option {
	return func(o *options) {
		o.optIn = true
	}
}

// Unprivileged says that the collector reads nothing that only root can
// read. A collector gives Unprivileged or Privileged: gohai extension
// validate and gohai collector validate refuse one that gives neither.
func Unprivileged() Option {
	return func(o *options) {
		o.privilege = NoPrivilege()
	}
}

// Privileged says what the collector reads that only root can read: needs
// is what it reads, without is what the fact of a run that is not root
// lacks, and status is the status of that run.
func Privileged(
	needs string,
	without string,
	status Status,
) Option {
	return func(o *options) {
		o.privilege = NeedsPrivilege(needs, without, status)
	}
}

// DependsOn runs the collectors of keys before the collector, such as
// DependsOn(dmi.Key). A key, not a name, so the compiler checks each
// dependency. The collect function reads their facts from prior with the
// same keys, such as dmi.Key.From(prior). When one of them fails with no
// fact, the collector does not run, and its error wraps
// ErrDependencyFailed. A nil key names no collector: gohai.New refuses it
// as a dependency that is not registered.
func DependsOn(
	keys ...Extension,
) Option {
	return func(o *options) {
		for _, k := range keys {
			name := ""
			if k != nil && !reflect.ValueOf(k).IsNil() {
				name = k.Name()
			}
			o.deps = append(o.deps, name)
		}
	}
}

// ContentReads declares what the collector reads on a host with content,
// more than what it reads on the empty host where gohai extension get and
// gohai collector get measure its reads. reads gives them for a platform,
// as family.Detect names it: debian, rhel or darwin. An example is mdadm
// --detail <device> for each array that /proc/mdstat lists. A socket is a
// file. gohai extension get and gohai collector get add the reads to those
// of each platform.
func ContentReads(
	reads func(platform string) Reads,
) Option {
	return func(o *options) {
		o.contentReads = reads
	}
}

// Network says what the collector reads over the network through src.HTTP,
// such as "the API of the RAID controller, over HTTPS", or the metadata
// service of a cloud collector. gohai extension get and gohai collector
// get print it as its network. Each collector that New made has the same
// type and the same sources, so gohai cannot find this from the type. A
// run on an empty host also cannot find it: a collector can send a request
// only after it finds content.
func Network(
	what string,
) Option {
	return func(o *options) {
		o.network = what
	}
}

// Of is a collector whose fact is a T, and the typed key of that fact. New
// makes one. Each built-in collector of gohai is one, as Key of its
// package, such as dmi.Key, and so is an extension: a collector of a
// program that uses gohai. A caller registers an extension with
// gohai.WithExtension, then reads its fact with From, with no name and no
// type assertion:
//
//	var Raid = collector.New("acme.raid", collector.CategoryHardware, collectRaid)
//
//	g, err := gohai.New(gohai.WithExtension(Raid), gohai.WithDefaults())
//	if err != nil {
//		return err
//	}
//
//	facts, err := g.Collect(ctx)
//	if err != nil {
//		return err
//	}
//
//	info, err := Raid.From(facts)
type Of[T any] struct {
	key      Key
	category Category
	collect  CollectFunc[T]
	options
}

// New is the collector called name, in category, whose fact collect
// reads. The name of an extension is <vendor>.<name>, in lower case, such
// as "acme.raid", and a built-in name has no dot. category is one of the
// Category constants: gohai.New refuses another. The collector runs with
// the default set, and depends on no collector, unless opts say otherwise.
// gohai.New refuses a nil collect, a dependency that is not registered,
// the collector itself, and a cycle.
func New[T any](
	name string,
	category Category,
	collect CollectFunc[T],
	opts ...Option,
) *Of[T] {
	o := &Of[T]{key: Key{name: name}, category: category, collect: collect}
	for _, opt := range opts {
		opt(&o.options)
	}

	return o
}

// Name is the name that New got.
func (o *Of[T]) Name() string {
	return o.key.name
}

// Collect runs the collector on the host of src, as gohai runs it, and
// gives its fact as a *T: nil, with no error, when the host does not have
// it. A zero field of src is the real host's. prior holds the facts of its
// dependencies, or is nil. A program that reads one collector, with no
// gohai.New, reads its fact typed with Collect, with no type assertion:
//
//	info, err := docker.Key.Collect(ctx, src, nil)
//
// A panic of the collect function is not recovered, as it is in a run of
// gohai.New.
func (o *Of[T]) Collect(
	ctx context.Context,
	src source.Sources,
	prior FactReader,
) (*T, error) {
	if o.collect == nil {
		return nil, errNoCollect
	}
	src.Family = Family(src)

	return o.collect(ctx, src.Defaults(), prior)
}

// FactType is T, the type of the fact. The validate package builds the
// schema of an extension from it.
func (o *Of[T]) FactType() reflect.Type {
	return reflect.TypeFor[T]()
}

// NewWith is the collector that reads the host through src. gohai.New
// calls it with the sources of WithSources. A test runs it on a fake host.
func (o *Of[T]) NewWith(
	src source.Sources,
) Collector {
	src.Family = Family(src)

	return &collectorOf[T]{of: o, src: src.Defaults()}
}

// From is the fact of the collector in f, as a *T. It is nil, with no
// error, when f has no fact of the collector, and an error when the fact
// does not decode as a T or is not a *T. f can be the prior of a collect
// function, the facts of a run, or facts read back from JSON.
//
// A prior holds the *T that the collect function returned, and so do the
// facts of a run for a built-in collector. The facts of a run hold each
// extension fact as JSON. Thus From gives a copy of the value that the
// collect function of an extension returned, after a JSON round trip, also
// in the process that ran it. A field with the tag json:"-" comes back
// empty, a time.Time loses its monotonic clock reading, and a MarshalJSON
// that UnmarshalJSON does not reverse gives a different value.
//
// From decodes as encoding/json does. A field of the JSON that T does not
// have is ignored, and a field of T that the JSON does not have stays
// zero. Thus an Of with a different T over the same name reads that fact
// with no error, and gives zero values. gohai.New refuses two extensions
// with one name, so a run has one T for each name. Read a fact with the
// Of that collected it, or with one that New made with the same T.
func (o *Of[T]) From(
	f FactReader,
) (*T, error) {
	if f == nil {
		return nil, nil
	}
	v, ok := f.Fact(o.key)
	if !ok {
		return nil, nil
	}
	switch v := v.(type) {
	case *T:
		return v, nil
	case json.RawMessage:
		return o.decode(v)
	default:
		return nil, fmt.Errorf("read the fact of %s: a %T, not a *%s", o.key.name, v, o.FactType())
	}
}

// Decode is the fact of the collector that data holds as JSON, as a *T in
// an any. A program that has only the Extension, such as each one of
// gohai.Extensions, and not its T, reads a fact typed with it.
func (o *Of[T]) Decode(
	data []byte,
) (any, error) {
	v, err := o.decode(data)
	if err != nil {
		return nil, err
	}

	return v, nil
}

// decode is the T that data holds as JSON. From and Decode read a fact with
// it, as encoding/json decodes.
func (o *Of[T]) decode(
	data []byte,
) (*T, error) {
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("read the fact of %s: %w", o.key.name, err)
	}

	return &out, nil
}

// extension marks Of as the one type that is an Extension.
func (o *Of[T]) extension() {}

// Extension is a collector that New made, as an interface: an extension,
// which gohai.WithExtension takes, or the Key of a built-in collector. Only
// Of is one. Decode reads its fact typed, with no T.
type Extension interface {
	Name() string
	FactType() reflect.Type
	NewWith(src source.Sources) Collector
	Decode(data []byte) (any, error)
	extension()
}

// collectorOf is the Collector of an Of on the host of src.
type collectorOf[T any] struct {
	of  *Of[T]
	src source.Sources
}

// Name is the name of the collector.
func (c *collectorOf[T]) Name() string {
	return c.of.key.name
}

// Category is the category of the collector.
func (c *collectorOf[T]) Category() Category {
	return c.of.category
}

// DefaultEnabled is false for a collector that OptIn made opt-in.
func (c *collectorOf[T]) DefaultEnabled() bool {
	return !c.of.optIn
}

// Dependencies are the collectors of DependsOn.
func (c *collectorOf[T]) Dependencies() []string {
	return slices.Clone(c.of.deps)
}

// Privilege is what Unprivileged or Privileged gave, or the zero
// Privilege when the collector gave neither.
func (c *collectorOf[T]) Privilege() Privilege {
	return c.of.privilege
}

// ContentReads are the reads that the option ContentReads gives for
// platform, or none.
func (c *collectorOf[T]) ContentReads(
	platform string,
) Reads {
	if c.of.contentReads == nil {
		return Reads{}
	}

	return c.of.contentReads(platform)
}

// Network is what the option Network gives, or "" for a collector that
// reads only the host.
func (c *collectorOf[T]) Network() string {
	return c.of.network
}

// Validate is the error of a collector that cannot run: one with no
// collect function. gohai.New calls it before it registers an extension,
// so the run does not find the error later.
func (c *collectorOf[T]) Validate() error {
	if c.of.collect == nil {
		return errNoCollect
	}

	return nil
}

// Collect runs the collect function of the collector on its host. A nil
// *T becomes an untyped nil, so the registry records no fact: a typed nil
// pointer in an any is not nil, and would put a null fact in the output.
func (c *collectorOf[T]) Collect(
	ctx context.Context,
	prior FactReader,
) (any, error) {
	v, err := c.of.Collect(ctx, c.src, prior)
	if v == nil {
		return nil, err
	}

	return v, err
}
