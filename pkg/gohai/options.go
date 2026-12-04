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
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Option configures a Gohai instance.
type Option func(*config)

type config struct {
	useDefaults bool
	enabled     []string
	disabled    []string
	only        []string
	categories  []collector.Category
	withTimings bool
	sources     source.Sources
	extensions  []collector.Extension
}

// WithSources makes each collector read the host through src: its
// filesystem, its commands, its clock, its family, its resolver and the
// transport of the cloud collectors' metadata reads. A zero field is the
// real host's, except a zero family with a given filesystem, which is the
// family of that filesystem's /etc/os-release. Without it, collectors read
// the real host. A caller with a fake host, such as osapi in its tests, gets
// the same collectors reading that host, and its src.HTTP answers the
// metadata services, so no test reads the network.
func WithSources(
	src source.Sources,
) Option {
	return func(c *config) {
		c.sources = src
	}
}

// WithExtension registers e, an extension that collector.New made, next to
// the built-in collectors, for this Gohai only. Register adds an extension
// to each Gohai instead, from the init of its module. gohai.New refuses a nil e, a name that is not
// <vendor>.<name> in lower case, such as "acme.raid", a category that is
// not one of the collector.Category constants, and a name that is already
// registered. e reads the host of WithSources, as the built-ins do, and it
// runs, is selected and can depend on built-ins as they do. Its fact is in
// the JSON of Facts under its name, beside the built-ins, its status is in
// Facts.Status, and its From reads the fact back as its type.
func WithExtension(
	e collector.Extension,
) Option {
	return func(cfg *config) {
		cfg.extensions = append(cfg.extensions, e)
	}
}

// WithDefaults opts in to the recommended default collector set:
// every collector whose DefaultEnabled() is true. Without this option
// (and without WithCollectors / WithEnabled), gohai.New() returns an
// empty registry and Collect() runs nothing. The CLI wires this in at
// the command layer; SDK consumers opt in explicitly.
func WithDefaults() Option {
	return func(c *config) { c.useDefaults = true }
}

// WithEnabled explicitly enables one or more collectors on top of
// whatever WithDefaults selects (or in isolation when WithDefaults
// isn't passed).
func WithEnabled(
	names ...string,
) Option {
	return func(c *config) { c.enabled = append(c.enabled, names...) }
}

// WithDisabled explicitly disables one or more collectors. Subtracts
// from the WithDefaults / WithEnabled set. New refuses it with
// WithCollectors, and when a selected collector depends on a disabled
// one: the registry would run the dependency anyway.
func WithDisabled(
	names ...string,
) Option {
	return func(c *config) { c.disabled = append(c.disabled, names...) }
}

// WithCollectors restricts collection to ONLY the named collectors and
// their dependencies. Overrides any default-set selection. New refuses it
// with WithDisabled.
func WithCollectors(
	names ...string,
) Option {
	return func(c *config) { c.only = append(c.only, names...) }
}

// WithCategory enables every collector in one of cats, such as
// collector.CategoryCloud. Stacks with WithEnabled / WithDefaults:
// categories add collectors, and WithDisabled still subtracts. A category
// with no collector is an error of New, so a typo surfaces immediately.
func WithCategory(
	cats ...collector.Category,
) Option {
	return func(c *config) { c.categories = append(c.categories, cats...) }
}

// WithTimings embeds per-collector timing data into Facts under a
// top-level `_timings` object. Each entry records the collector's
// wall-clock duration, its status (ok, absent, unsupported, failed or
// partial), and the error string of a collector that has one. A failed
// collector has no fact, and a partial one keeps the fact it read. It is
// off by default, and Facts.Status and Facts.Errors hold the status and
// the errors either way.
func WithTimings() Option {
	return func(c *config) { c.withTimings = true }
}
