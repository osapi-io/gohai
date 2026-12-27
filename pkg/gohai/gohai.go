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
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/registry"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Gohai is the SDK entry point for collecting system facts.
type Gohai struct {
	registry    *registry.Registry
	selected    []collector.Collector
	withTimings bool
	extensions  map[string]bool
	build       Build
}

// New constructs a Gohai instance with the given options.
func New(
	opts ...Option,
) (*Gohai, error) {
	return newWith(builtinCollectors, opts...)
}

// newWith is New with builtins as the built-in collectors.
func newWith(
	builtins func(source.Sources) []collector.Collector,
	opts ...Option,
) (*Gohai, error) {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}

	// Each of the collectors picks its variant by the family, so find it
	// once, not once for each collector.
	cfg.sources.Family = collector.Family(cfg.sources)
	g := &Gohai{registry: registry.NewRegistry()}
	if err := registerBuiltins(g.registry, builtins(cfg.sources)); err != nil {
		return nil, err
	}
	if err := checkRegistered(Extensions()); err != nil {
		return nil, err
	}
	exts := extensionsOf(cfg)
	extensions, err := registerExtensions(g.registry, exts, cfg.sources)
	if err != nil {
		return nil, err
	}
	g.extensions = extensions
	g.build = Build{Version: Version(), Extensions: ExtensionModules(exts)}

	sel, err := selectCollectors(g.registry, cfg)
	if err != nil {
		return nil, err
	}
	g.selected = sel
	g.withTimings = cfg.withTimings
	return g, nil
}

// Collect runs all selected collectors and returns Facts. Each collector's
// typed result is written to the matching field on Facts. A collector that
// is not selected, or that failed with no fact, leaves its field nil. A
// partial collector keeps the fact it read. Facts.Status has the status of
// each collector that ran, and Facts.Errors has the error of each that has
// one. Facts.Gohai has the version of gohai and each extension of g. A
// cancelled ctx is an error, and Collect then returns the Facts of
// the collectors that finished with it, so a caller with a deadline keeps
// what was collected. Any other error returns nil Facts. When the instance
// was built with WithTimings, per-collector durations are embedded in
// Facts.Timings.
func (g *Gohai) Collect(
	ctx context.Context,
) (*Facts, error) {
	names := make([]string, 0, len(g.selected))
	for _, c := range g.selected {
		names = append(names, c.Name())
	}
	start := time.Now()

	var (
		samples   map[string]CollectorTiming
		errorsMu  sync.Mutex
		errs      map[string]string
		errValues map[string]error
		statusMu  sync.Mutex
		status    = make(map[string]Status, len(names))
		durations = make(map[string]time.Duration, len(names))
	)
	hooks := registry.Hooks{
		OnError: func(name string, err error) {
			errorsMu.Lock()
			defer errorsMu.Unlock()
			if errs == nil {
				errs = make(map[string]string)
				errValues = make(map[string]error)
			}
			errs[name] = err.Error()
			errValues[name] = err
		},
		OnComplete: func(name string, dur time.Duration, _ error) {
			statusMu.Lock()
			defer statusMu.Unlock()
			durations[name] = dur
		},
		OnStatus: func(name string, s collector.Status, _ error) {
			statusMu.Lock()
			defer statusMu.Unlock()
			status[name] = s
		},
	}

	results, runErr := g.registry.Run(ctx, names, hooks)
	if runErr != nil && results == nil {
		return nil, fmt.Errorf("run collectors: %w", runErr)
	}

	// Each Facts gets its own copy, so a change to one does not reach another.
	build := g.build
	build.Extensions = slices.Clone(build.Extensions)
	facts := &Facts{
		CollectTime:     start,
		CollectDuration: time.Since(start),
		Gohai:           &build,
		Errors:          errs,
		Status:          status,
		errs:            errValues,
	}
	if len(status) == 0 {
		facts.Status = nil
	}
	// The registry keeps only the results that are not nil.
	for name, result := range results {
		err := facts.add(name, result, g.extensions[name])
		if err == nil {
			continue
		}
		if facts.Errors == nil {
			facts.Errors = make(map[string]string)
		}
		if facts.errs == nil {
			facts.errs = make(map[string]error)
		}
		facts.Errors[name] = err.Error()
		facts.errs[name] = err
		facts.Status[name] = StatusFailed
	}
	if g.withTimings {
		samples = make(map[string]CollectorTiming, len(durations))
		for name, dur := range durations {
			samples[name] = CollectorTiming{
				DurationNs: dur.Nanoseconds(),
				Status:     facts.Status[name],
				Error:      facts.Errors[name],
			}
		}
		facts.Timings = &Timings{Collectors: samples}
	}
	if runErr != nil {
		return facts, fmt.Errorf("run collectors: %w", runErr)
	}
	return facts, nil
}

func selectCollectors(
	reg *registry.Registry,
	cfg config,
) ([]collector.Collector, error) {
	// WithCollectors wins outright: an explicit roster, no defaults. It
	// names each collector, so a disabled list with it is a mistake.
	if len(cfg.only) > 0 {
		if len(cfg.disabled) > 0 {
			return nil, fmt.Errorf(
				"WithCollectors and WithDisabled together: name only the collectors to run",
			)
		}
		out := make([]collector.Collector, 0, len(cfg.only))
		for _, n := range cfg.only {
			c, ok := reg.Get(n)
			if !ok {
				return nil, fmt.Errorf("unknown collector %q", n)
			}
			out = append(out, c)
		}
		return out, nil
	}
	// Expand WithCategory into an additive enable list. Unknown
	// categories (zero collectors match) error so typos surface
	// immediately rather than silently selecting nothing.
	enabled := cfg.enabled
	for _, cat := range cfg.categories {
		names := reg.NamesInCategory(cat)
		if len(names) == 0 {
			return nil, fmt.Errorf("unknown category %q", cat)
		}
		enabled = append(enabled, names...)
	}
	// Without WithDefaults / WithEnabled / WithCategory, return
	// empty, because gohai.New() is opt-in. Still validate the disabled
	// list so unknown names error consistently.
	if !cfg.useDefaults && len(enabled) == 0 {
		if _, err := reg.SelectedWith(false, nil, cfg.disabled); err != nil {
			return nil, fmt.Errorf("select collectors: %w", err)
		}
		return nil, nil
	}
	sel, err := reg.SelectedWith(cfg.useDefaults, enabled, cfg.disabled)
	if err != nil {
		return nil, fmt.Errorf("select collectors: %w", err)
	}
	if err := disabledDependency(reg, sel, cfg.disabled); err != nil {
		return nil, err
	}
	return sel, nil
}

// disabledDependency is the error of a disabled collector that a selected
// one depends on, directly or through another dependency, or nil. The
// registry adds each dependency to a run, so without this check the disabled
// collector would run and fill its Facts field: the caller asked for no read
// of it. The error names both, so that the caller can change the options.
func disabledDependency(
	reg *registry.Registry,
	sel []collector.Collector,
	disabled []string,
) error {
	if len(disabled) == 0 {
		return nil
	}
	off := make(map[string]bool, len(disabled))
	for _, n := range disabled {
		off[n] = true
	}
	for _, c := range sel {
		seen := map[string]bool{}
		queue := slices.Clone(c.Dependencies())
		for len(queue) > 0 {
			dep := queue[0]
			queue = queue[1:]
			if seen[dep] {
				continue
			}
			seen[dep] = true
			if off[dep] {
				return fmt.Errorf(
					"collector %q is disabled, but %q depends on it: enable it, or disable %q too",
					dep, c.Name(), c.Name(),
				)
			}
			if d, ok := reg.Get(dep); ok {
				queue = append(queue, d.Dependencies()...)
			}
		}
	}

	return nil
}

// registerBuiltins registers every built-in collector. A registration error
// is a duplicate or empty name in builtinCollectors: a bug that would drop a
// collector with no signal, so the caller returns it.
func registerBuiltins(
	reg *registry.Registry,
	builtins []collector.Collector,
) error {
	for _, c := range builtins {
		if err := reg.Register(c); err != nil {
			return fmt.Errorf("register built-in collector %q: %w", c.Name(), err)
		}
	}

	return nil
}

// registerExtensions registers the collector of each extension, on the
// host of src. It returns the name of each extension, or an error for a
// nil extension, a name that is not <vendor>.<name>, a category that is not
// one of the collector.Category constants, no collect function, a name
// already registered, an
// extension that depends on itself, or a dependency that is not registered
// or makes a cycle. Thus Collect does not find these errors later and lose
// the facts of the other collectors.
func registerExtensions(
	reg *registry.Registry,
	extensions []collector.Extension,
	src source.Sources,
) (map[string]bool, error) {
	names := make(map[string]bool, len(extensions))
	for _, e := range extensions {
		if e == nil || reflect.ValueOf(e).IsNil() {
			return nil, errors.New("extension: nil, not the result of collector.New")
		}
		name := e.Name()
		if !collector.IsExtensionName(name) {
			return nil, fmt.Errorf(
				"extension %q: want a name of the form <vendor>.<name>, in lower case",
				name,
			)
		}
		c := e.NewWith(src)
		if !slices.Contains(collector.Categories(), c.Category()) {
			return nil, fmt.Errorf(
				"extension %q: the category %q is not one of the collector.Category constants",
				name,
				c.Category(),
			)
		}
		// collector.New returns a collector, whose Validate method
		// reports a nil collect function. The interface stays sealed.
		if v, ok := c.(interface{ Validate() error }); ok {
			if err := v.Validate(); err != nil {
				return nil, fmt.Errorf("extension %q: %w", name, err)
			}
		}
		if slices.Contains(c.Dependencies(), name) {
			return nil, fmt.Errorf("extension %q: depends on itself", name)
		}
		if err := reg.Register(c); err != nil {
			return nil, fmt.Errorf("register extension %q: %w", name, err)
		}
		names[name] = true
	}
	for _, e := range extensions {
		if err := reg.Check(e.Name()); err != nil {
			return nil, fmt.Errorf("extension %q: %w", e.Name(), err)
		}
	}

	return names, nil
}
