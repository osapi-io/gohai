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

// errNoCollect is the error of an extension with no collect function: one
// that New got nil for, or the zero Of.
var errNoCollect = errors.New("no collect function")

// Key is the name of an extension in the facts of a run. Only New makes
// one, so a caller reads the fact of an extension through its Of, not
// through a string. The zero Key names no extension, and no facts have it.
type Key struct {
	name string
}

// Name is the name of the extension, such as "acme.raid".
func (k Key) Name() string {
	return k.name
}

// FactReader is what From reads: the facts of a run, such as *gohai.Facts.
// Fact is the JSON of the fact of the extension k, and true, or false when
// the facts have none.
type FactReader interface {
	Fact(k Key) (json.RawMessage, bool)
}

// CollectFunc reads the fact of an extension. It reads the host only
// through src: its files, its commands, its clock, its family, its resolver
// and its HTTP transport. A zero field of src is the real host's, except
// HTTP, which is nil for the default transport. prior holds the facts of
// the collectors that finished before it, which GetDep reads. It returns
// nil, and no error, when the host does not have the fact, and
// ErrUnsupported on a platform with nothing to read.
type CollectFunc[T any] func(
	ctx context.Context,
	src source.Sources,
	prior PriorResults,
) (*T, error)

// Option changes an extension that New makes.
type Option func(*options)

// options are the settings of an extension that its Options give.
type options struct {
	optIn        bool
	deps         []string
	privilege    Privilege
	contentReads func(platform string) Reads
	network      string
}

// OptIn makes the extension run only when a caller names it, such as with
// gohai.WithCollectors or gohai.WithEnabled, not with the default set. Use
// it for a read that is slow, needs privilege, or returns a lot.
func OptIn() Option {
	return func(o *options) {
		o.optIn = true
	}
}

// Unprivileged says that the extension reads nothing that only root can
// read. An extension gives Unprivileged or Privileged: gohai extension
// validate refuses one that gives neither.
func Unprivileged() Option {
	return func(o *options) {
		o.privilege = NoPrivilege()
	}
}

// Privileged says what the extension reads that only root can read: needs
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

// DependsOn runs the named collectors before the extension. Its collect
// function reads their facts from prior with GetDep. When one of them
// fails with no fact, the extension does not run, and its error wraps
// ErrDependencyFailed.
func DependsOn(
	names ...string,
) Option {
	return func(o *options) {
		o.deps = append(o.deps, names...)
	}
}

// ContentReads declares what the extension reads on a host with content,
// more than what it reads on the empty host where gohai extension get
// measures its reads, as the ContentReads method of a built-in does. reads
// gives them for a platform, as family.Detect names it: debian, rhel or
// darwin. An example is mdadm --detail <device> for each array that
// /proc/mdstat lists. A socket is a file. The collector of the extension is
// then a ContentReader, and gohai extension get adds the reads to those of
// each platform.
func ContentReads(
	reads func(platform string) Reads,
) Option {
	return func(o *options) {
		o.contentReads = reads
	}
}

// Network says what the extension reads over the network through src.HTTP,
// such as "the API of the RAID controller, over HTTPS". gohai extension get
// prints it as the network of the extension, as it prints the metadata
// service of a cloud collector. The collector of each extension has the
// same type and the same sources, so gohai cannot find this from the type,
// as it does for a built-in. A run on an empty host also cannot find it: an
// extension can send a request only after it finds content.
func Network(
	what string,
) Option {
	return func(o *options) {
		o.network = what
	}
}

// Of is an extension: a collector of a program that uses gohai, whose fact
// is a T. New makes one. A caller registers it with gohai.WithExtension,
// then reads its fact with From, with no name and no type assertion:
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

// New is the extension called name, in category, whose fact collect
// reads. The name is <vendor>.<name>, in lower case, such as "acme.raid",
// and category is one of the Category constants: gohai.New refuses
// another. The extension runs with the default set, and depends on no
// collector, unless opts say otherwise. gohai.New refuses a nil collect,
// a dependency that is not registered, the extension itself, and a cycle.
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

// FactType is T, the type of the fact. The validate package builds the
// schema of the extension from it.
func (o *Of[T]) FactType() reflect.Type {
	return reflect.TypeFor[T]()
}

// NewWith is the collector of the extension that reads the host through
// src, as the NewWith of a built-in is. gohai.New calls it with the sources
// of WithSources. A test runs it on a fake host.
func (o *Of[T]) NewWith(
	src source.Sources,
) Collector {
	src.Family = Family(src)

	return &extensionCollector[T]{of: o, src: src.Defaults()}
}

// From is the fact of the extension in f, as a *T. It is nil, with no
// error, when f has no fact of the extension, and an error when the fact
// does not decode as a T. f can come from a run, or from JSON that the
// facts encoded.
//
// The facts of a run hold each extension fact as JSON. Thus From gives a
// copy of the value that the collect function returned, after a JSON round
// trip, also in the process that ran it. A field with the tag json:"-"
// comes back empty, a time.Time loses its monotonic clock reading, and a
// MarshalJSON that UnmarshalJSON does not reverse gives a different value.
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
	b, ok := f.Fact(o.key)
	if !ok {
		return nil, nil
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("read the fact of %s: %w", o.key.name, err)
	}

	return &out, nil
}

// extension marks Of as the one type that is an Extension.
func (o *Of[T]) extension() {}

// Extension is an extension that New made, which gohai.WithExtension takes.
// Only Of is one.
type Extension interface {
	Name() string
	FactType() reflect.Type
	NewWith(src source.Sources) Collector
	extension()
}

// extensionCollector is the Collector of an extension on the host of src.
type extensionCollector[T any] struct {
	of  *Of[T]
	src source.Sources
}

// Name is the name of the extension.
func (c *extensionCollector[T]) Name() string {
	return c.of.key.name
}

// Category is the category of the extension.
func (c *extensionCollector[T]) Category() Category {
	return c.of.category
}

// DefaultEnabled is false for an extension that OptIn made opt-in.
func (c *extensionCollector[T]) DefaultEnabled() bool {
	return !c.of.optIn
}

// Dependencies are the collectors of DependsOn.
func (c *extensionCollector[T]) Dependencies() []string {
	return slices.Clone(c.of.deps)
}

// Privilege is what Unprivileged or Privileged gave, or the zero
// Privilege when the extension gave neither.
func (c *extensionCollector[T]) Privilege() Privilege {
	return c.of.privilege
}

// ContentReads are the reads that the option ContentReads gives for
// platform, or none.
func (c *extensionCollector[T]) ContentReads(
	platform string,
) Reads {
	if c.of.contentReads == nil {
		return Reads{}
	}

	return c.of.contentReads(platform)
}

// Network is what the option Network gives, or "" for an extension that
// reads only the host.
func (c *extensionCollector[T]) Network() string {
	return c.of.network
}

// Validate is the error of an extension that cannot run: one with no
// collect function. gohai.New calls it before it registers the extension,
// so the run does not find the error later.
func (c *extensionCollector[T]) Validate() error {
	if c.of.collect == nil {
		return errNoCollect
	}

	return nil
}

// Collect runs the collect function of the extension on its host.
func (c *extensionCollector[T]) Collect(
	ctx context.Context,
	prior PriorResults,
) (any, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}

	return Result(c.of.collect(ctx, c.src, prior))
}
