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

package registry_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/internal/registry"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type RegistryPublicTestSuite struct {
	suite.Suite
	reg  *registry.Registry
	ctrl *gomock.Controller
}

func TestRegistryPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RegistryPublicTestSuite))
}

func (s *RegistryPublicTestSuite) SetupTest() {
	s.reg = registry.NewRegistry()
	s.ctrl = gomock.NewController(s.T())
}

// newCollector returns a generated Collector mock reporting the given identity.
// Collect succeeds, returning "<name>-result".
func newCollector(
	ctrl *gomock.Controller,
	name string,
	category collector.Category,
	defaultEnabled bool,
	deps ...string,
) *mocks.MockCollector {
	if category == "" {
		category = "misc"
	}

	if len(deps) == 0 {
		deps = nil
	}

	m := mocks.NewMockCollector(ctrl)
	m.EXPECT().Name().Return(name).AnyTimes()
	m.EXPECT().Category().Return(category).AnyTimes()
	m.EXPECT().DefaultEnabled().Return(defaultEnabled).AnyTimes()
	m.EXPECT().Dependencies().Return(deps).AnyTimes()
	m.EXPECT().
		Collect(gomock.Any(), gomock.Any()).
		Return(name+"-result", nil).
		AnyTimes()

	return m
}

// newCollectorWith is a Collector mock with the given identity and no
// Collect, which the test sets.
func newCollectorWith(
	ctrl *gomock.Controller,
	name string,
	deps ...string,
) *mocks.MockCollector {
	if len(deps) == 0 {
		deps = nil
	}

	m := mocks.NewMockCollector(ctrl)
	m.EXPECT().Name().Return(name).AnyTimes()
	m.EXPECT().Category().Return(collector.CategoryMisc).AnyTimes()
	m.EXPECT().DefaultEnabled().Return(true).AnyTimes()
	m.EXPECT().Dependencies().Return(deps).AnyTimes()

	return m
}

// newFailingCollector is newCollector with Collect returning err.
func newFailingCollector(
	ctrl *gomock.Controller,
	name string,
	err error,
	deps ...string,
) *mocks.MockCollector {
	if len(deps) == 0 {
		deps = nil
	}

	m := mocks.NewMockCollector(ctrl)
	m.EXPECT().Name().Return(name).AnyTimes()
	m.EXPECT().Category().Return(collector.CategoryMisc).AnyTimes()
	m.EXPECT().DefaultEnabled().Return(true).AnyTimes()
	m.EXPECT().Dependencies().Return(deps).AnyTimes()
	m.EXPECT().
		Collect(gomock.Any(), gomock.Any()).
		Return(nil, err).
		AnyTimes()

	return m
}

func (s *RegistryPublicTestSuite) TestRegister() {
	tests := []struct {
		name          string
		collector     collector.Collector
		registerTwice bool
		validateFunc  func(*registry.Registry, collector.Collector, error)
	}{
		{
			name:      "registers a new collector",
			collector: newCollector(s.ctrl, "alpha", "", true),
			validateFunc: func(reg *registry.Registry, c collector.Collector, err error) {
				s.NoError(err)
				got, ok := reg.Get(c.Name())
				s.True(ok)
				s.Equal(c, got)
			},
		},
		{
			name:      "rejects empty name",
			collector: newCollector(s.ctrl, "", "", true),
			validateFunc: func(reg *registry.Registry, _ collector.Collector, err error) {
				s.EqualError(err, "collector name must not be empty")
				s.Empty(reg.Names())
			},
		},
		{
			name:          "rejects duplicate registration",
			collector:     newCollector(s.ctrl, "dup", "", true),
			registerTwice: true,
			validateFunc: func(reg *registry.Registry, _ collector.Collector, err error) {
				s.EqualError(err, `collector "dup" already registered`)
				s.Equal([]string{"dup"}, reg.Names())
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			reg := registry.NewRegistry()
			if tt.registerTwice {
				s.Require().NoError(reg.Register(tt.collector))
			}

			tt.validateFunc(reg, tt.collector, reg.Register(tt.collector))
		})
	}
}

func (s *RegistryPublicTestSuite) TestGet() {
	tests := []struct {
		name         string
		register     bool
		lookup       string
		validateFunc func(bool)
	}{
		{
			name:     "registered collector found",
			register: true,
			lookup:   "known",
			validateFunc: func(ok bool) {
				s.True(ok)
			},
		},
		{
			name:     "missing collector not found",
			register: false,
			lookup:   "missing",
			validateFunc: func(ok bool) {
				s.False(ok)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			reg := registry.NewRegistry()
			if tt.register {
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, tt.lookup, "", true)))
			}
			_, ok := reg.Get(tt.lookup)

			tt.validateFunc(ok)
		})
	}
}

func (s *RegistryPublicTestSuite) TestNamesInCategory() {
	for _, n := range []string{"f", "b", "e", "a", "d"} {
		s.Require().NoError(s.reg.Register(newCollector(s.ctrl, n, "cloud", false)))
	}
	s.Require().NoError(s.reg.Register(newCollector(s.ctrl, "c", "system", false)))

	tests := []struct {
		name         string
		category     collector.Category
		validateFunc func([]string)
	}{
		{
			name:     "multiple collectors in category, sorted",
			category: "cloud",
			validateFunc: func(got []string) {
				s.Equal([]string{"a", "b", "d", "e", "f"}, got)
			},
		},
		{
			name:     "single collector in category",
			category: "system",
			validateFunc: func(got []string) {
				s.Equal([]string{"c"}, got)
			},
		},
		{
			name:     "unknown category returns empty",
			category: "missing",
			validateFunc: func(got []string) {
				s.Equal([]string{}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(s.reg.NamesInCategory(tt.category))
		})
	}
}

func (s *RegistryPublicTestSuite) TestNames() {
	tests := []struct {
		name         string
		register     []string
		validateFunc func([]string)
	}{
		{
			name: "an empty registry has no names",
			validateFunc: func(names []string) {
				s.Empty(names)
			},
		},
		{
			name:     "returns the name of each registered collector, sorted",
			register: []string{"e", "b", "d", "a", "c"},
			validateFunc: func(names []string) {
				s.Equal([]string{"a", "b", "c", "d", "e"}, names)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			reg := registry.NewRegistry()
			for _, n := range tt.register {
				s.Require().NoError(reg.Register(newCollector(s.ctrl, n, "", true)))
			}

			tt.validateFunc(reg.Names())
		})
	}
}

func (s *RegistryPublicTestSuite) TestCheck() {
	tests := []struct {
		name         string
		setup        func(*registry.Registry)
		names        []string
		validateFunc func(error)
	}{
		{
			name: "a name whose dependencies are registered plans",
			setup: func(reg *registry.Registry) {
				s.Require().NoError(reg.Register(newCollector(s.ctrl, "a", "", true)))
				s.Require().NoError(reg.Register(newCollector(s.ctrl, "b", "", true, "a")))
			},
			names: []string{"b"},
			validateFunc: func(err error) {
				s.NoError(err)
			},
		},
		{
			name: "a dependency that is not registered is an error",
			setup: func(reg *registry.Registry) {
				s.Require().NoError(reg.Register(newCollector(s.ctrl, "a", "", true, "missing")))
			},
			names: []string{"a"},
			validateFunc: func(err error) {
				s.EqualError(err, `unknown collector "missing"`)
			},
		},
		{
			name: "a dependency cycle is an error",
			setup: func(reg *registry.Registry) {
				s.Require().NoError(reg.Register(newCollector(s.ctrl, "a", "", true, "b")))
				s.Require().NoError(reg.Register(newCollector(s.ctrl, "b", "", true, "a")))
			},
			names: []string{"a"},
			validateFunc: func(err error) {
				s.EqualError(err, "dependency cycle detected among collectors")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			reg := registry.NewRegistry()
			tt.setup(reg)

			tt.validateFunc(reg.Check(tt.names...))
		})
	}
}

func (s *RegistryPublicTestSuite) TestSelected() {
	tests := []struct {
		name         string
		useDefaults  bool
		enable       []string
		disable      []string
		validateFunc func([]collector.Collector, error)
	}{
		{
			name:        "defaults: core+extended on, opt-in off",
			useDefaults: true,
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				names := make([]string, 0, len(got))
				for _, c := range got {
					names = append(names, c.Name())
				}
				s.Equal([]string{"core1", "core2", "ext"}, names)
			},
		},
		{
			name:        "disable a default-on collector",
			useDefaults: true,
			disable:     []string{"core1"},
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				names := make([]string, 0, len(got))
				for _, c := range got {
					names = append(names, c.Name())
				}
				s.Equal([]string{"core2", "ext"}, names)
			},
		},
		{
			name:        "enable an opt-in collector",
			useDefaults: true,
			enable:      []string{"opt"},
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				names := make([]string, 0, len(got))
				for _, c := range got {
					names = append(names, c.Name())
				}
				s.Equal([]string{"core1", "core2", "ext", "opt"}, names)
			},
		},
		{
			name:        "disable wins over enable for same name",
			useDefaults: true,
			enable:      []string{"opt"},
			disable:     []string{"opt"},
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				names := make([]string, 0, len(got))
				for _, c := range got {
					names = append(names, c.Name())
				}
				s.Equal([]string{"core1", "core2", "ext"}, names)
			},
		},
		{
			name:        "unknown in enable list errors",
			useDefaults: true,
			enable:      []string{"missing"},
			validateFunc: func(_ []collector.Collector, err error) {
				s.EqualError(err, `unknown collector "missing" in enable list`)
			},
		},
		{
			name:        "unknown in disable list errors",
			useDefaults: true,
			disable:     []string{"missing"},
			validateFunc: func(_ []collector.Collector, err error) {
				s.EqualError(err, `unknown collector "missing" in disable list`)
			},
		},
		{
			name:   "no defaults: only the enable list runs",
			enable: []string{"opt", "core1"},
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				names := make([]string, 0, len(got))
				for _, c := range got {
					names = append(names, c.Name())
				}
				s.Equal([]string{"core1", "opt"}, names)
			},
		},
		{
			name:    "a disable list with no defaults and no enable list runs nothing",
			disable: []string{"core1"},
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				s.Empty(got)
			},
		},
		{
			name: "no defaults and no enable list runs nothing",
			validateFunc: func(got []collector.Collector, err error) {
				s.Require().NoError(err)
				s.Empty(got)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			reg := registry.NewRegistry()
			s.Require().
				NoError(reg.Register(newCollector(s.ctrl, "core1", "", true)))
			s.Require().
				NoError(reg.Register(newCollector(s.ctrl, "core2", "", true)))
			s.Require().
				NoError(reg.Register(newCollector(s.ctrl, "ext", "", true)))
			s.Require().
				NoError(reg.Register(newCollector(s.ctrl, "opt", "", false)))

			tt.validateFunc(reg.SelectedWith(tt.useDefaults, tt.enable, tt.disable))
		})
	}
}

func (s *RegistryPublicTestSuite) TestRun() {
	type runCase struct {
		name         string
		ctx          context.Context
		setup        func(reg *registry.Registry)
		names        []string
		hooks        func(mu *sync.Mutex, onErr *[]string, onComp *[]string) registry.Hooks
		validateFunc func(map[string]any, []string, []string, error)
	}
	tests := []runCase{
		func() runCase {
			release := make(chan struct{})

			return runCase{
				name: "a dependent starts when its own dependency ends, not after a slow collector",
				setup: func(reg *registry.Registry) {
					// slow ends only when dep runs. With levels, dep would
					// wait for slow to end, and slow would time out.
					slow := newCollectorWith(s.ctrl, "slow")
					slow.EXPECT().
						Collect(gomock.Any(), gomock.Any()).
						DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
							select {
							case <-release:
								return "slow-result", nil
							case <-time.After(5 * time.Second):
								return nil, errors.New("dep did not start before slow ended")
							}
						})
					fast := newCollectorWith(s.ctrl, "fast")
					fast.EXPECT().Collect(gomock.Any(), gomock.Any()).Return("fast-result", nil)
					dep := newCollectorWith(s.ctrl, "dep", "fast")
					dep.EXPECT().
						Collect(gomock.Any(), gomock.Any()).
						DoAndReturn(func(_ context.Context, prior collector.FactReader) (any, error) {
							close(release)

							return prior.(registry.Facts)["fast"], nil
						})
					for _, c := range []collector.Collector{slow, fast, dep} {
						s.Require().NoError(reg.Register(c))
					}
				},
				names: []string{"slow", "dep"},
				validateFunc: func(results map[string]any, errs, _ []string, err error) {
					s.Require().NoError(err)
					s.Empty(errs)
					s.Equal(map[string]any{
						"slow": "slow-result", "fast": "fast-result", "dep": "fast-result",
					}, results)
				},
			}
		}(),
		func() runCase {
			var (
				mu    sync.Mutex
				calls int
				seen  registry.Facts
			)

			return runCase{
				name: "a collector with two dependencies runs once, after both",
				setup: func(reg *registry.Registry) {
					for _, c := range []struct {
						name string
						deps []string
					}{
						{"a", nil}, {"b", []string{"a"}}, {"c", []string{"a"}},
					} {
						m := newCollectorWith(s.ctrl, c.name, c.deps...)
						m.EXPECT().Collect(gomock.Any(), gomock.Any()).Return(c.name+"-result", nil)
						s.Require().NoError(reg.Register(m))
					}
					d := newCollectorWith(s.ctrl, "d", "b", "c")
					d.EXPECT().
						Collect(gomock.Any(), gomock.Any()).
						DoAndReturn(func(_ context.Context, prior collector.FactReader) (any, error) {
							mu.Lock()
							defer mu.Unlock()
							calls++
							seen = prior.(registry.Facts)

							return "d-result", nil
						})
					s.Require().NoError(reg.Register(d))
				},
				names: []string{"d"},
				validateFunc: func(results map[string]any, _, _ []string, err error) {
					s.Require().NoError(err)
					s.Equal(1, calls)
					s.Equal("b-result", seen["b"])
					s.Equal("c-result", seen["c"])
					s.Len(results, 4)
				},
			}
		}(),
		func() runCase {
			var order []string

			return runCase{
				name: "orders by dependency",
				setup: func(reg *registry.Registry) {
					for _, c := range []struct{ name, dep string }{
						{"c", "b"}, {"b", "a"}, {"a", ""},
					} {
						var deps []string
						if c.dep != "" {
							deps = []string{c.dep}
						}
						m := newCollectorWith(s.ctrl, c.name, deps...)
						m.EXPECT().
							Collect(gomock.Any(), gomock.Any()).
							DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
								order = append(order, c.name)

								return c.name + "-result", nil
							})
						s.Require().NoError(reg.Register(m))
					}
				},
				names: []string{"c", "b", "a"},
				validateFunc: func(results map[string]any, _, _ []string, err error) {
					s.Require().NoError(err)
					s.Equal([]string{"a", "b", "c"}, order)
					s.Equal(map[string]any{
						"a": "a-result", "b": "b-result", "c": "c-result",
					}, results)
				},
			}
		}(),
		{
			name: "auto-includes dependencies",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "a", "", false)))
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "b", "", false, "a")))
			},
			names: []string{"b"},
			validateFunc: func(results map[string]any, _, _ []string, err error) {
				s.Require().NoError(err)
				s.Contains(results, "a")
				s.Contains(results, "b")
			},
		},
		{
			name: "detects cycle",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "a", "", true, "b")))
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "b", "", true, "a")))
			},
			names: []string{"a", "b"},
			validateFunc: func(_ map[string]any, _, _ []string, err error) {
				s.EqualError(err, "dependency cycle detected among collectors")
			},
		},
		{
			name: "missing dependency errors",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "a", "", true, "missing")))
			},
			names: []string{"a"},
			validateFunc: func(results map[string]any, _, _ []string, err error) {
				s.EqualError(err, `unknown collector "missing"`)
				s.Nil(results)
			},
		},
		{
			name: "collector error omits from results",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newFailingCollector(s.ctrl, "bad", errors.New("boom"))))
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "good", "", true)))
			},
			names: []string{"bad", "good"},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Contains(results, "good")
				s.Contains(errNames, "bad")
			},
		},
		{
			name: "a failed dependency skips its dependents, and the error names it",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newFailingCollector(s.ctrl, "a", errors.New("boom"))))
				// b and c have no Collect expectation: gomock fails the test
				// if either one runs.
				s.Require().NoError(reg.Register(newCollectorWith(s.ctrl, "b", "a")))
				s.Require().NoError(reg.Register(newCollectorWith(s.ctrl, "c", "b")))
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "good", "", true)))
			},
			names: []string{"c", "good"},
			hooks: func(mu *sync.Mutex, onErr *[]string, _ *[]string) registry.Hooks {
				return registry.Hooks{
					OnError: func(n string, err error) {
						mu.Lock()
						defer mu.Unlock()
						if n != "a" {
							s.ErrorIs(err, collector.ErrDependencyFailed)
						}
						*onErr = append(*onErr, n+": "+err.Error())
					},
				}
			},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]any{"good": "good-result"}, results)
				s.ElementsMatch([]string{
					"a: boom",
					"b: dependency failed: a: boom",
					"c: dependency failed: b: dependency failed: a: boom",
				}, errNames)
			},
		},
		{
			name: "a panic in a collector is its error, and the others run",
			setup: func(reg *registry.Registry) {
				bad := newCollectorWith(s.ctrl, "bad")
				bad.EXPECT().
					Collect(gomock.Any(), gomock.Any()).
					DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
						panic("index out of range")
					})
				s.Require().NoError(reg.Register(bad))
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "good", "", true)))
			},
			names: []string{"bad", "good"},
			hooks: func(mu *sync.Mutex, onErr *[]string, _ *[]string) registry.Hooks {
				return registry.Hooks{
					OnError: func(_ string, err error) {
						mu.Lock()
						defer mu.Unlock()
						var pe *collector.PanicError
						if errors.As(err, &pe) && strings.Contains(string(pe.Stack), "goroutine") {
							*onErr = append(*onErr, err.Error()+" (with stack)")

							return
						}
						*onErr = append(*onErr, err.Error())
					},
				}
			},
			validateFunc: func(results map[string]any, errs, _ []string, err error) {
				s.Require().NoError(err)
				s.Contains(results, "good")
				s.NotContains(results, "bad")
				s.Equal([]string{"collector bad panicked: index out of range (with stack)"}, errs)
			},
		},
		func() runCase {
			ctx, cancel := context.WithCancel(context.Background())

			return runCase{
				name: "a cancelled run starts no next level",
				ctx:  ctx,
				setup: func(reg *registry.Registry) {
					a := newCollectorWith(s.ctrl, "a")
					a.EXPECT().
						Collect(gomock.Any(), gomock.Any()).
						DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
							cancel()

							return "a-result", nil
						})
					b := newCollectorWith(s.ctrl, "b", "a")
					b.EXPECT().Collect(gomock.Any(), gomock.Any()).Times(0)
					s.Require().NoError(reg.Register(a))
					s.Require().NoError(reg.Register(b))
				},
				names: []string{"b"},
				validateFunc: func(results map[string]any, _, _ []string, err error) {
					s.ErrorIs(err, context.Canceled)
					s.Equal(map[string]any{"a": "a-result"}, results)
				},
			}
		}(),
		func() runCase {
			ctx, cancel := context.WithCancel(context.Background())

			return runCase{
				name: "a run cancelled during its last level is an error, with what finished",
				ctx:  ctx,
				setup: func(reg *registry.Registry) {
					a := newCollectorWith(s.ctrl, "a")
					a.EXPECT().
						Collect(gomock.Any(), gomock.Any()).
						DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
							cancel()

							return "a-result", nil
						})
					s.Require().NoError(reg.Register(a))
				},
				names: []string{"a"},
				validateFunc: func(results map[string]any, _, _ []string, err error) {
					s.ErrorIs(err, context.Canceled)
					s.Equal(map[string]any{"a": "a-result"}, results)
				},
			}
		}(),
		func() runCase {
			// running is the registry of the row, which its check reads.
			var running *registry.Registry

			return runCase{
				name: "a collector can register while the run goes on",
				setup: func(reg *registry.Registry) {
					running = reg
					a := newCollectorWith(s.ctrl, "a")
					a.EXPECT().
						Collect(gomock.Any(), gomock.Any()).
						DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
							return "a-result", reg.Register(newCollector(s.ctrl, "late", "", true))
						})
					s.Require().NoError(reg.Register(a))
				},
				names: []string{"a"},
				validateFunc: func(results map[string]any, errNames, _ []string, err error) {
					s.Require().NoError(err)
					s.Equal(map[string]any{"a": "a-result"}, results)
					s.Empty(errNames)
					_, ok := running.Get("late")
					s.True(ok)
				},
			}
		}(),
		{
			name: "unknown collector errors",
			setup: func(_ *registry.Registry) {
			},
			names: []string{"missing"},
			validateFunc: func(results map[string]any, _, _ []string, err error) {
				s.EqualError(err, `unknown collector "missing"`)
				s.Nil(results)
			},
		},
		func() runCase {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			return runCase{
				name: "a context cancelled before the run starts no collector",
				ctx:  ctx,
				setup: func(reg *registry.Registry) {
					// a has no Collect expectation: gomock fails the test if
					// it runs.
					s.Require().NoError(reg.Register(newCollectorWith(s.ctrl, "a")))
				},
				names: []string{"a"},
				validateFunc: func(results map[string]any, errNames, _ []string, err error) {
					s.ErrorIs(err, context.Canceled)
					s.Empty(results)
					s.Empty(errNames)
				},
			}
		}(),
		{
			name: "no names runs nothing",
			setup: func(reg *registry.Registry) {
				s.Require().NoError(reg.Register(newCollectorWith(s.ctrl, "a")))
			},
			names: []string{},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Empty(results)
				s.Empty(errNames)
			},
		},
		{
			name: "a name given twice runs once",
			setup: func(reg *registry.Registry) {
				a := newCollectorWith(s.ctrl, "a")
				a.EXPECT().Collect(gomock.Any(), gomock.Any()).Return("a-result", nil).Times(1)
				s.Require().NoError(reg.Register(a))
			},
			names: []string{"a", "a"},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]any{"a": "a-result"}, results)
				s.Empty(errNames)
			},
		},
		func() runCase {
			// statuses is the status that OnStatus gave each collector.
			statuses := map[string]collector.Status{}

			return runCase{
				name: "a collector skipped for a failed dependency is failed, and completes",
				setup: func(reg *registry.Registry) {
					s.Require().
						NoError(reg.Register(newFailingCollector(s.ctrl, "a", errors.New("boom"))))
					// b has no Collect expectation: gomock fails the test if
					// it runs.
					s.Require().NoError(reg.Register(newCollectorWith(s.ctrl, "b", "a")))
				},
				names: []string{"b"},
				hooks: func(mu *sync.Mutex, _ *[]string, onComp *[]string) registry.Hooks {
					return registry.Hooks{
						OnStatus: func(n string, st collector.Status, _ error) {
							mu.Lock()
							defer mu.Unlock()
							statuses[n] = st
						},
						OnComplete: func(n string, _ time.Duration, err error) {
							mu.Lock()
							defer mu.Unlock()
							*onComp = append(*onComp, n+": "+err.Error())
						},
					}
				},
				validateFunc: func(results map[string]any, _, completeNames []string, err error) {
					s.Require().NoError(err)
					s.Empty(results)
					s.Equal(map[string]collector.Status{
						"a": collector.StatusFailed,
						"b": collector.StatusFailed,
					}, statuses)
					s.ElementsMatch([]string{
						"a: boom",
						"b: dependency failed: a: boom",
					}, completeNames)
				},
			}
		}(),
		{
			name: "zero-value hooks tolerates error without handler",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newFailingCollector(s.ctrl, "bad", errors.New("boom"))))
			},
			names: []string{"bad"},
			hooks: func(*sync.Mutex, *[]string, *[]string) registry.Hooks {
				return registry.Hooks{}
			},
			validateFunc: func(_ map[string]any, _, _ []string, err error) {
				s.Require().NoError(err)
			},
		},
		{
			name: "OnComplete fires for every collector (success and failure)",
			setup: func(reg *registry.Registry) {
				s.Require().
					NoError(reg.Register(newFailingCollector(s.ctrl, "bad", errors.New("boom"))))
				s.Require().
					NoError(reg.Register(newCollector(s.ctrl, "good", "", true)))
			},
			names: []string{"bad", "good"},
			hooks: func(
				mu *sync.Mutex,
				onErr *[]string,
				onComp *[]string,
			) registry.Hooks {
				return registry.Hooks{
					OnError: func(n string, _ error) {
						mu.Lock()
						defer mu.Unlock()
						*onErr = append(*onErr, n)
					},
					OnComplete: func(n string, _ time.Duration, _ error) {
						mu.Lock()
						defer mu.Unlock()
						*onComp = append(*onComp, n)
					},
				}
			},
			validateFunc: func(results map[string]any, errNames, completeNames []string, err error) {
				s.Require().NoError(err)
				s.Contains(results, "good")
				s.Contains(errNames, "bad")
				s.Contains(completeNames, "bad")
				s.Contains(completeNames, "good")
			},
		},
		{
			name: "each collector reports its status, and a partial one keeps its result",
			setup: func(reg *registry.Registry) {
				for _, c := range []struct {
					name string
					out  any
					err  error
				}{
					{"ok", "ok-result", nil},
					{"absent", nil, nil},
					{"unsupported", nil, fmt.Errorf("darwin: %w", collector.ErrUnsupported)},
					{"failed", nil, errors.New("boom")},
					{"partial", "partial-result", errors.New("one read failed")},
				} {
					m := newCollectorWith(s.ctrl, c.name)
					m.EXPECT().Collect(gomock.Any(), gomock.Any()).Return(c.out, c.err)
					s.Require().NoError(reg.Register(m))
				}
			},
			names: []string{"ok", "absent", "unsupported", "failed", "partial"},
			hooks: func(mu *sync.Mutex, onErr *[]string, onComp *[]string) registry.Hooks {
				return registry.Hooks{
					OnError: func(n string, _ error) {
						mu.Lock()
						defer mu.Unlock()
						*onErr = append(*onErr, n)
					},
					OnStatus: func(n string, st collector.Status, err error) {
						mu.Lock()
						defer mu.Unlock()
						entry := n + ": " + string(st)
						if err != nil {
							entry += ": " + err.Error()
						}
						*onComp = append(*onComp, entry)
					},
				}
			},
			validateFunc: func(results map[string]any, errNames, statuses []string, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]any{"ok": "ok-result", "partial": "partial-result"}, results)
				s.ElementsMatch([]string{"failed", "partial"}, errNames)
				s.ElementsMatch([]string{
					"ok: ok",
					"absent: absent",
					"unsupported: unsupported: darwin: not supported on this platform",
					"failed: failed: boom",
					"partial: partial: one read failed",
				}, statuses)
			},
		},
		{
			name: "a dependent reads the fact of a dependency typed, through its key",
			setup: func(reg *registry.Registry) {
				type disks struct{ N int }
				a := collector.New(
					"a",
					collector.CategoryMisc,
					func(context.Context, source.Sources, collector.FactReader) (*disks, error) {
						return &disks{N: 2}, nil
					},
				)
				b := collector.New(
					"b",
					collector.CategoryMisc,
					func(
						_ context.Context,
						_ source.Sources,
						prior collector.FactReader,
					) (*disks, error) {
						d, err := a.From(prior)
						if err != nil {
							return nil, err
						}

						return &disks{N: d.N + 1}, nil
					},
					collector.DependsOn("a"),
				)
				src := source.Sources{Family: family.Debian}
				s.Require().NoError(reg.Register(a.NewWith(src)))
				s.Require().NoError(reg.Register(b.NewWith(src)))
			},
			names: []string{"b"},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Empty(errNames)
				s.Equal("&{N:3}", fmt.Sprintf("%+v", results["b"]))
			},
		},
		{
			name: "a partial dependency gives its dependent the fact it read",
			setup: func(reg *registry.Registry) {
				a := newCollectorWith(s.ctrl, "a")
				a.EXPECT().
					Collect(gomock.Any(), gomock.Any()).
					Return("a-partial", errors.New("one read failed"))
				s.Require().NoError(reg.Register(a))
				b := newCollectorWith(s.ctrl, "b", "a")
				b.EXPECT().
					Collect(gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, prior collector.FactReader) (any, error) {
						return "b saw " + prior.(registry.Facts)["a"].(string), nil
					})
				s.Require().NoError(reg.Register(b))
			},
			names: []string{"b"},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]any{"a": "a-partial", "b": "b saw a-partial"}, results)
				s.Equal([]string{"a"}, errNames)
			},
		},
		{
			name: "an unsupported dependency does not stop its dependent",
			setup: func(reg *registry.Registry) {
				a := newCollectorWith(s.ctrl, "a")
				a.EXPECT().Collect(gomock.Any(), gomock.Any()).Return(nil, collector.ErrUnsupported)
				s.Require().NoError(reg.Register(a))
				b := newCollectorWith(s.ctrl, "b", "a")
				b.EXPECT().Collect(gomock.Any(), gomock.Any()).Return("b-result", nil)
				s.Require().NoError(reg.Register(b))
			},
			names: []string{"b"},
			validateFunc: func(results map[string]any, errNames, _ []string, err error) {
				s.Require().NoError(err)
				s.Equal(map[string]any{"b": "b-result"}, results)
				s.Empty(errNames)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			reg := registry.NewRegistry()
			tt.setup(reg)

			var (
				mu                      sync.Mutex
				errNames, completeNames []string
			)
			hooks := registry.Hooks{
				OnError: func(n string, _ error) {
					mu.Lock()
					defer mu.Unlock()
					errNames = append(errNames, n)
				},
			}
			if tt.hooks != nil {
				hooks = tt.hooks(&mu, &errNames, &completeNames)
			}
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			results, err := reg.Run(ctx, tt.names, hooks)

			mu.Lock()
			defer mu.Unlock()

			tt.validateFunc(results, errNames, completeNames, err)
		})
	}
}
