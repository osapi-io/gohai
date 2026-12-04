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

// Package registry runs the collectors that gohai knows: it holds them by name,
// orders them by their dependencies, runs each with a timeout, and records why
// each has its fact or has none. It is internal to pkg/gohai.
package registry

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// Hooks are optional per-run observability callbacks. Both fields may
// be nil.
type Hooks struct {
	// OnError is invoked when a collector's Collect returns an error or
	// panics.
	// Called from the collector's goroutine, concurrent with other
	// collectors.
	OnError func(name string, err error)
	// OnComplete is invoked after every collector's Collect returns,
	// regardless of success or failure, with the wall-clock duration
	// of that call. Useful for --debug timing output.
	OnComplete func(name string, dur time.Duration, err error)
	// OnStatus is invoked once for each collector that ran, or that did not
	// run because a dependency failed, with its status and its error. The
	// error of StatusUnsupported is ErrUnsupported. Called from the
	// collector's goroutine, concurrent with other collectors.
	OnStatus func(name string, status collector.Status, err error)
}

// ErrDependencyFailed is the error of a collector that did not run because
// a collector it depends on failed. The error names the dependency and wraps
// its error.
var ErrDependencyFailed = errors.New("dependency failed")

// PanicError is the error of a collector that panicked. Error names the
// collector and the panic value, and Stack holds the goroutine's stack at the
// panic, so that a caller can find where it was.
type PanicError struct {
	Collector string
	Value     any
	Stack     []byte
}

// Registry holds the set of registered collectors.
type Registry struct {
	mu         sync.RWMutex
	collectors map[string]collector.Collector
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		collectors: make(map[string]collector.Collector),
	}
}

// Register adds a collector to the registry. Returns an error if the name is
// empty or already registered.
func (r *Registry) Register(
	c collector.Collector,
) error {
	if c.Name() == "" {
		return errors.New("collector name must not be empty")
	}
	if err := collector.CheckSources(c); err != nil {
		return fmt.Errorf("collector %q: %w", c.Name(), err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.collectors[c.Name()]; exists {
		return fmt.Errorf("collector %q already registered", c.Name())
	}
	r.collectors[c.Name()] = c
	return nil
}

// Get returns the collector with the given name, if registered.
func (r *Registry) Get(
	name string,
) (collector.Collector, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.collectors[name]
	return c, ok
}

// NamesInCategory returns the names, sorted, of every collector whose
// Category matches cat. Returns an empty slice (never nil) when no collector
// has that category. Callers should treat that as a user error
// ("unknown category") rather than silently running nothing.
func (r *Registry) NamesInCategory(
	cat collector.Category,
) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []string{}
	for name, c := range r.collectors {
		if c.Category() == cat {
			out = append(out, name)
		}
	}
	slices.Sort(out)

	return out
}

// Names returns the names of all registered collectors, sorted.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.collectors))
	for n := range r.collectors {
		names = append(names, n)
	}
	slices.Sort(names)

	return names
}

// SelectedWith returns the collectors that should run. When
// useDefaults is true, every collector with DefaultEnabled()==true is
// included. The enable list adds names regardless of DefaultEnabled.
// The disable list subtracts names. Unknown names in enable/disable
// return an error. The collectors are in name order.
func (r *Registry) SelectedWith(
	useDefaults bool,
	enable []string,
	disable []string,
) ([]collector.Collector, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, n := range enable {
		if _, ok := r.collectors[n]; !ok {
			return nil, fmt.Errorf("unknown collector %q in enable list", n)
		}
	}
	for _, n := range disable {
		if _, ok := r.collectors[n]; !ok {
			return nil, fmt.Errorf("unknown collector %q in disable list", n)
		}
	}

	enableSet := make(map[string]bool, len(enable))
	for _, n := range enable {
		enableSet[n] = true
	}
	disableSet := make(map[string]bool, len(disable))
	for _, n := range disable {
		disableSet[n] = true
	}

	out := make([]collector.Collector, 0, len(r.collectors))
	for name, c := range r.collectors {
		if disableSet[name] {
			continue
		}
		if (useDefaults && c.DefaultEnabled()) || enableSet[name] {
			out = append(out, c)
		}
	}
	slices.SortFunc(
		out,
		func(a, b collector.Collector) int { return strings.Compare(a.Name(), b.Name()) },
	)

	return out, nil
}

// Run executes the named collectors in dependency order. Dependencies are
// auto-included even if not in the names list. Each collector starts when its
// own dependencies finish, not when every collector of an earlier level does,
// so a dependent does not wait for a slow collector it does not need, and
// collectors with no path between them run concurrently. Returns a map of
// collector name to result. Failed collectors are omitted from the result
// map, and their error goes to hooks.OnError. A panic in a collector is its
// error, a *PanicError. A ctx cancelled before Run returns is ctx's error,
// and no collector starts after it. Run then also returns the results of the
// collectors that finished, so that a caller can tell which facts it has.
// hooks may be zero-valued; any non-nil field is invoked per collector.
func (r *Registry) Run(
	ctx context.Context,
	names []string,
	hooks Hooks,
) (map[string]any, error) {
	levels, collectors, err := r.plan(names)
	if err != nil {
		return nil, err
	}

	// waiting is the number of unfinished dependencies of each collector,
	// and dependents is the collectors that wait for each one.
	waiting := make(map[string]int, len(collectors))
	dependents := make(map[string][]string, len(collectors))
	for name, c := range collectors {
		for _, dep := range c.Dependencies() {
			waiting[name]++
			dependents[dep] = append(dependents[dep], name)
		}
	}

	results := make(map[string]any, len(collectors))
	failed := make(map[string]error, len(collectors))
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)

	var start func(name string)
	start = func(name string) {
		// A cancelled run starts no more collectors, so their dependents
		// do not start either.
		if ctx.Err() != nil {
			return
		}
		c := collectors[name]
		// Each dependency of c has finished, so prior holds the fact of
		// each one that has a fact.
		mu.Lock()
		prior := make(collector.PriorResults, len(results))
		for k, v := range results {
			prior[k] = v
		}
		cerr := dependencyError(c, failed)
		mu.Unlock()

		wg.Add(1)
		go func() {
			defer wg.Done()
			begin := time.Now()
			var out any
			if cerr == nil {
				out, cerr = collect(ctx, c, prior)
			}
			dur := time.Since(begin)
			status := collector.StatusOf(out, cerr)
			if hooks.OnStatus != nil {
				hooks.OnStatus(c.Name(), status, cerr)
			}
			if status == collector.StatusUnsupported {
				// Nothing to read on this platform is not an error of
				// the run, and a dependent runs without the fact.
				out, cerr = nil, nil
			}
			if hooks.OnComplete != nil {
				hooks.OnComplete(c.Name(), dur, cerr)
			}
			if cerr != nil && hooks.OnError != nil {
				hooks.OnError(c.Name(), cerr)
			}

			var ready []string
			mu.Lock()
			// Only a collector with no fact stops its dependents. A partial
			// one gives them the fact it read.
			if cerr != nil && out == nil {
				failed[c.Name()] = cerr
			}
			// A partial result keeps what the collector read before its
			// error.
			if out != nil {
				results[c.Name()] = out
			}
			for _, d := range dependents[c.Name()] {
				waiting[d]--
				if waiting[d] == 0 {
					ready = append(ready, d)
				}
			}
			mu.Unlock()

			slices.Sort(ready)
			for _, d := range ready {
				start(d)
			}
		}()
	}

	// The first level is the collectors with no dependency.
	if len(levels) > 0 {
		for _, name := range levels[0] {
			start(name)
		}
	}
	wg.Wait()

	// A ctx cancelled during the run is an error. The results show which
	// facts finished.
	if err := ctx.Err(); err != nil {
		return results, err
	}
	return results, nil
}

// plan is the levels of names and their dependencies, and the collector of
// each name. The levels find a dependency cycle, and the first level is the
// collectors that Run starts first. It holds the registry's lock only while it reads, so that a
// Register does not wait for a whole run.
func (r *Registry) plan(
	names []string,
) ([][]string, map[string]collector.Collector, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	wanted, err := r.expandWithDeps(names)
	if err != nil {
		return nil, nil, err
	}
	levels, err := r.topoLevels(wanted)
	if err != nil {
		return nil, nil, err
	}
	collectors := make(map[string]collector.Collector, len(wanted))
	for _, level := range levels {
		for _, name := range level {
			collectors[name] = r.collectors[name]
		}
	}

	return levels, collectors, nil
}

// collect runs c. A panic in c is its error, a *PanicError with the stack, so
// that one collector does not stop the process that runs gohai.
func collect(
	ctx context.Context,
	c collector.Collector,
	prior collector.PriorResults,
) (out any, err error) {
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, &PanicError{Collector: c.Name(), Value: p, Stack: debug.Stack()}
		}
	}()

	return c.Collect(ctx, prior)
}

// Error names the collector and the panic value. The stack is in Stack, not in
// the text, because the text goes into the facts' errors.
func (e *PanicError) Error() string {
	return fmt.Sprintf("collector %s panicked: %v", e.Collector, e.Value)
}

func (r *Registry) expandWithDeps(
	names []string,
) (map[string]bool, error) {
	wanted := make(map[string]bool)
	var visit func(string) error
	visit = func(n string) error {
		if wanted[n] {
			return nil
		}
		c, ok := r.collectors[n]
		if !ok {
			return fmt.Errorf("unknown collector %q", n)
		}
		wanted[n] = true
		for _, dep := range c.Dependencies() {
			if err := visit(dep); err != nil {
				return err
			}
		}
		return nil
	}
	for _, n := range names {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return wanted, nil
}

func (r *Registry) topoLevels(
	wanted map[string]bool,
) ([][]string, error) {
	indeg := make(map[string]int, len(wanted))
	for n := range wanted {
		indeg[n] = 0
	}
	for n := range wanted {
		for range r.collectors[n].Dependencies() {
			indeg[n]++
		}
	}

	var levels [][]string
	remaining := len(indeg)
	for remaining > 0 {
		var level []string
		for n, d := range indeg {
			if d == 0 {
				level = append(level, n)
			}
		}
		if len(level) == 0 {
			return nil, errors.New("dependency cycle detected among collectors")
		}
		slices.Sort(level)
		levels = append(levels, level)
		for _, n := range level {
			delete(indeg, n)
			remaining--
			for m := range indeg {
				for _, dep := range r.collectors[m].Dependencies() {
					if dep == n {
						indeg[m]--
					}
				}
			}
		}
	}
	return levels, nil
}

// dependencyError is the error of a collector whose dependency failed with no
// fact, or nil when each dependency succeeded. A collector that
// failed this way is itself failed, so its own dependents do not run either.
func dependencyError(
	c collector.Collector,
	failed map[string]error,
) error {
	for _, dep := range c.Dependencies() {
		if err, ok := failed[dep]; ok {
			return fmt.Errorf("%w: %s: %w", ErrDependencyFailed, dep, err)
		}
	}

	return nil
}
