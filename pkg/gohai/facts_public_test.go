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

package gohai_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/cpu"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/load"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/memory"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/platform"
	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type FactsPublicTestSuite struct {
	suite.Suite
	facts *gohai.Facts
}

func TestFactsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(FactsPublicTestSuite))
}

func (s *FactsPublicTestSuite) SetupTest() {
	s.facts = &gohai.Facts{
		Platform: &platform.Info{
			OS:              "linux",
			Name:            "ubuntu",
			Version:         "24.04",
			Family:          "debian",
			CPUArchitecture: "amd64",
		},
		CPU: &cpu.Info{
			Count: 8,
			Cores: 4,
		},
		CollectTime:     time.Date(2026, 4, 11, 12, 0, 0, 0, time.UTC),
		CollectDuration: 100 * time.Millisecond,
	}
}

func (s *FactsPublicTestSuite) TestJSON() {
	tests := []struct {
		name         string
		fn           func() ([]byte, error)
		validateFunc func([]byte, error)
	}{
		{
			name: "compact",
			fn:   s.facts.JSON,
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)

				var got map[string]any
				s.Require().NoError(json.Unmarshal(b, &got))
				s.Contains(got, "platform")
				s.Contains(got, "cpu")
				s.Contains(got, "collect_time")
				s.NotContains(string(b), "\n")
			},
		},
		{
			name: "pretty",
			fn:   s.facts.PrettyJSON,
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)

				var got map[string]any
				s.Require().NoError(json.Unmarshal(b, &got))
				s.Contains(got, "platform")
				s.Contains(got, "cpu")
				s.Contains(got, "collect_time")
				s.Contains(string(b), "{\n  \"platform\": {\n    \"os\": \"linux\",")
			},
		},
		{
			name: "facts with no _gohai have no _gohai key",
			fn:   s.facts.JSON,
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.NotContains(string(b), "_gohai")
			},
		},
		{
			name: "the _gohai of the facts has its version and an empty list",
			fn: (&gohai.Facts{
				Gohai: &gohai.Build{Version: "devel", Extensions: []gohai.ExtensionModule{}},
			}).JSON,
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Contains(string(b), `"_gohai":{"version":"devel","extensions":[]}`)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.fn())
		})
	}
}

// TestUnmarshalStoredBlob pins the on-the-wire JSON schema. If any Info
// struct's JSON tag gets renamed or a Facts field changes without bumping
// the schema, this test fails. It catches backward-incompatible changes
// for consumers that store serialized Facts (e.g., OSAPI's agent→server
// fact handoff).
func (s *FactsPublicTestSuite) TestUnmarshalStoredBlob() {
	const storedBlob = `{
  "platform": {
    "os": "linux",
    "name": "ubuntu",
    "version": "24.04",
    "family": "debian",
    "cpu_architecture": "amd64"
  },
  "hostname": {
    "name": "web01",
    "fqdn": "web01.example.com",
    "domain": "example.com"
  },
  "kernel": {
    "name": "Linux",
    "release": "6.8.0-31-generic",
    "machine": "x86_64"
  },
  "cpu": {
    "count": 8,
    "cores": 4,
    "model_name": "Intel Core i7"
  },
  "virtualization": {
    "system": "docker",
    "role": "guest"
  },
  "collect_time": "2026-04-12T00:00:00Z",
  "collect_duration_ns": 12345,
  "_gohai": {
    "version": "v1.32.0",
    "extensions": [
      {
        "name": "acme.raid",
        "kind": "collector",
        "module": "github.com/acme/gohai-raid",
        "module_version": "v1.2.0"
      }
    ]
  }
}`

	tests := []struct {
		name         string
		validateFunc func(*gohai.Facts)
	}{
		{
			name: "platform typed fields",
			validateFunc: func(f *gohai.Facts) {
				s.Require().NotNil(f.Platform)
				s.Equal("linux", f.Platform.OS)
				s.Equal("ubuntu", f.Platform.Name)
				s.Equal("24.04", f.Platform.Version)
				s.Equal("debian", f.Platform.Family)
				s.Equal("amd64", f.Platform.CPUArchitecture)
			},
		},
		{
			name: "hostname typed fields",
			validateFunc: func(f *gohai.Facts) {
				s.Require().NotNil(f.Hostname)
				s.Equal("web01", f.Hostname.Name)
				s.Equal("web01.example.com", f.Hostname.FQDN)
				s.Equal("example.com", f.Hostname.Domain)
			},
		},
		{
			name: "kernel typed fields",
			validateFunc: func(f *gohai.Facts) {
				s.Require().NotNil(f.Kernel)
				s.Equal("Linux", f.Kernel.Name)
				s.Equal("6.8.0-31-generic", f.Kernel.Release)
				s.Equal("x86_64", f.Kernel.Machine)
			},
		},
		{
			name: "cpu typed fields",
			validateFunc: func(f *gohai.Facts) {
				s.Require().NotNil(f.CPU)
				s.Equal(8, f.CPU.Count)
				s.Equal(4, f.CPU.Cores)
				s.Equal("Intel Core i7", f.CPU.ModelName)
			},
		},
		{
			name: "virtualization typed fields",
			validateFunc: func(f *gohai.Facts) {
				s.Require().NotNil(f.Virtualization)
				s.Equal("docker", f.Virtualization.System)
				s.Equal("guest", f.Virtualization.Role)
			},
		},
		{
			name: "the time and the duration of the run",
			validateFunc: func(f *gohai.Facts) {
				s.Equal(time.Date(2026, 4, 12, 0, 0, 0, 0, time.UTC), f.CollectTime)
				s.Equal(12345*time.Nanosecond, f.CollectDuration)
			},
		},
		{
			name: "the gohai that collected the facts, and its extensions",
			validateFunc: func(f *gohai.Facts) {
				s.Equal(&gohai.Build{
					Version: "v1.32.0",
					Extensions: []gohai.ExtensionModule{{
						Name:          "acme.raid",
						Kind:          "collector",
						Module:        "github.com/acme/gohai-raid",
						ModuleVersion: "v1.2.0",
					}},
				}, f.Gohai)
			},
		},
		{
			name: "omitted collectors leave fields nil",
			validateFunc: func(f *gohai.Facts) {
				s.Nil(f.Memory)
				s.Nil(f.Disk)
				s.Nil(f.Network)
				s.Nil(f.Process)
				s.Nil(f.Users)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var f gohai.Facts
			s.Require().NoError(json.Unmarshal([]byte(storedBlob), &f))
			tt.validateFunc(&f)
		})
	}
}

func (s *FactsPublicTestSuite) TestFlat() {
	tests := []struct {
		name         string
		facts        *gohai.Facts
		validateFunc func(map[string]any, error)
	}{
		{
			name:  "nested fields get dot-separated keys",
			facts: s.facts,
			validateFunc: func(flat map[string]any, err error) {
				s.Require().NoError(err)
				s.Equal("ubuntu", flat["platform.name"])
				s.Equal("24.04", flat["platform.version"])
				s.Equal(json.Number("8"), flat["cpu.count"])
			},
		},
		{
			name:  "each element of a list gets its index",
			facts: &gohai.Facts{CPU: &cpu.Info{Flags: []string{"fpu", "sse2"}}},
			validateFunc: func(flat map[string]any, err error) {
				s.Require().NoError(err)
				s.Equal("fpu", flat["cpu.flags.0"])
				s.Equal("sse2", flat["cpu.flags.1"])
				s.NotContains(flat, "cpu.flags")
			},
		},
		{
			name:  "an integer above 2^53 keeps every digit",
			facts: &gohai.Facts{Memory: &memory.Info{Total: 9007199254740993}},
			validateFunc: func(flat map[string]any, err error) {
				s.Require().NoError(err)
				s.Equal(json.Number("9007199254740993"), flat["memory.total"])
			},
		},
		{
			name:  "facts that do not encode return the error",
			facts: &gohai.Facts{Load: &load.Info{One: math.NaN()}},
			validateFunc: func(flat map[string]any, err error) {
				s.Nil(flat)
				s.EqualError(err, "flatten facts: json: unsupported value: NaN")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.facts.Flat())
		})
	}
}

func (s *FactsPublicTestSuite) TestGet() {
	tests := []struct {
		name         string
		facts        *gohai.Facts
		path         string
		validateFunc func(any, error)
	}{
		{
			name:  "a string",
			facts: s.facts,
			path:  "platform.name",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal("ubuntu", got)
			},
		},
		{
			name:  "a number is a json.Number",
			facts: s.facts,
			path:  "cpu.count",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(json.Number("8"), got)
			},
		},
		{
			name:  "a missing path is nil",
			facts: s.facts,
			path:  "missing",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Exactly(nil, got)
			},
		},
		{
			name:  "facts that do not encode return the error",
			facts: &gohai.Facts{Load: &load.Info{One: math.NaN()}},
			path:  "load.one",
			validateFunc: func(got any, err error) {
				s.Exactly(nil, got)
				s.EqualError(err, "flatten facts: json: unsupported value: NaN")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.facts.Get(tt.path))
		})
	}
}

func (s *FactsPublicTestSuite) TestString() {
	tests := []struct {
		name         string
		validateFunc func(string)
	}{
		{
			name: "names the Facts type, the count of collectors and the duration",
			validateFunc: func(got string) {
				s.Equal("Facts{2 collectors, took 100ms}", got)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(s.facts.String())
		})
	}
}

// newPanickingCollector is a collector named name, depending on deps, whose
// Collect panics with value.
func newPanickingCollector(
	ctrl *gomock.Controller,
	name string,
	value any,
	deps ...string,
) *mocks.MockCollector {
	m := mocks.NewMockCollector(ctrl)
	m.EXPECT().Name().Return(name).AnyTimes()
	m.EXPECT().Category().Return(collector.CategoryMisc).AnyTimes()
	m.EXPECT().DefaultEnabled().Return(false).AnyTimes()
	m.EXPECT().Dependencies().Return(deps).AnyTimes()
	m.EXPECT().
		Collect(gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, collector.FactReader) (any, error) {
			panic(value)
		}).
		AnyTimes()

	return m
}

func (s *FactsPublicTestSuite) TestErr() {
	errBoom := errors.New("boom")
	tests := []struct {
		name         string
		collectors   func(*gomock.Controller) []collector.Collector
		ask          string
		validateFunc func(facts *gohai.Facts, err error)
	}{
		{
			name: "a collector that panicked has a *PanicError with its stack",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{
					newPanickingCollector(ctrl, "crasher", "index out of range"),
				}
			},
			ask: "crasher",
			validateFunc: func(facts *gohai.Facts, err error) {
				var p *collector.PanicError
				s.Require().ErrorAs(err, &p)
				s.Equal("crasher", p.Collector)
				s.Equal("index out of range", p.Value)
				s.Contains(string(p.Stack), "goroutine")
				s.Equal("collector crasher panicked: index out of range", facts.Errors["crasher"])
				s.EqualError(err, facts.Errors["crasher"])
			},
		},
		{
			name: "a collector whose dependency panicked has the dependency's *PanicError",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{
					newPanickingCollector(ctrl, "base", "nil map"),
					newPanickingCollector(ctrl, "top", "never", "base"),
				}
			},
			ask: "top",
			validateFunc: func(_ *gohai.Facts, err error) {
				var p *collector.PanicError
				s.Require().ErrorAs(err, &p)
				s.Equal("base", p.Collector)
				s.Equal("nil map", p.Value)
			},
		},
		{
			name: "a collector that failed has its own error",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{newFailingCollector(ctrl, "failer", errBoom)}
			},
			ask: "failer",
			validateFunc: func(_ *gohai.Facts, err error) {
				s.ErrorIs(err, errBoom)
				var p *collector.PanicError
				s.False(errors.As(err, &p))
			},
		},
		{
			name: "a partial collector keeps its error with its fact",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{
					newCollectorGivingWithError(
						ctrl,
						"platform",
						&platform.Info{Name: "x"},
						errBoom,
					),
				}
			},
			ask: "platform",
			validateFunc: func(facts *gohai.Facts, err error) {
				s.ErrorIs(err, errBoom)
				s.Equal(gohai.StatusPartial, facts.Status["platform"])
				s.Require().NotNil(facts.Platform)
				s.Equal("x", facts.Platform.Name)
			},
		},
		{
			name: "a collector skipped for a dependency that failed wraps ErrDependencyFailed",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{
					newFailingCollector(ctrl, "base", errBoom),
					newDependentCollector(ctrl, "top", "base"),
				}
			},
			ask: "top",
			validateFunc: func(_ *gohai.Facts, err error) {
				s.ErrorIs(err, collector.ErrDependencyFailed)
				s.ErrorIs(err, errBoom)
				var p *collector.PanicError
				s.False(errors.As(err, &p))
			},
		},
		{
			name: "a collector with no error has none",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{newCollectorGiving(ctrl, "fine", nil)}
			},
			ask: "fine",
			validateFunc: func(facts *gohai.Facts, err error) {
				s.NoError(err)
				s.Equal(gohai.StatusAbsent, facts.Status["fine"])
			},
		},
		{
			name: "Facts read back from JSON have only the text",
			collectors: func(ctrl *gomock.Controller) []collector.Collector {
				return []collector.Collector{newPanickingCollector(ctrl, "crasher", "x")}
			},
			ask: "crasher",
			validateFunc: func(facts *gohai.Facts, _ error) {
				data, err := json.Marshal(facts)
				s.Require().NoError(err)
				var back gohai.Facts
				s.Require().NoError(json.Unmarshal(data, &back))
				s.Equal(facts.Errors, back.Errors)
				s.NoError(back.Err("crasher"))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			// No built-in collectors, so a row can register one of their
			// names, such as platform, for a fact that Facts holds.
			g, err := gohai.NewWith(
				func(source.Sources) []collector.Collector { return nil },
			)
			s.Require().NoError(err)
			for _, c := range tt.collectors(gomock.NewController(s.T())) {
				s.Require().NoError(g.Register(c))
				s.Require().NoError(g.Select(c.Name()))
			}
			facts, err := g.Collect(context.Background())
			s.Require().NoError(err)
			tt.validateFunc(facts, facts.Err(tt.ask))
		})
	}
}

func (s *FactsPublicTestSuite) TestFactsJSON() {
	raid := newRaid("acme.raid", giving(&raidInfo{Disks: 2}, nil))
	tests := []struct {
		name         string
		run          func() (*raidInfo, error)
		validateFunc func(*raidInfo, error)
	}{
		{
			name: "JSON that is not an object is an error",
			run: func() (*raidInfo, error) {
				var f gohai.Facts

				return nil, json.Unmarshal([]byte(`[1]`), &f)
			},
			validateFunc: func(_ *raidInfo, err error) {
				var typeErr *json.UnmarshalTypeError
				s.True(errors.As(err, &typeErr))
			},
		},
		{
			name: "a field of the wrong type is an error",
			run: func() (*raidInfo, error) {
				var f gohai.Facts

				return nil, json.Unmarshal([]byte(`{"collect_time":5}`), &f)
			},
			validateFunc: func(_ *raidInfo, err error) {
				s.ErrorContains(err, "collect_time")
			},
		},
		{
			name: "a key that is not an extension name is not a fact",
			run: func() (*raidInfo, error) {
				var f gohai.Facts
				s.Require().NoError(json.Unmarshal(
					[]byte(`{"collect_time":"2026-04-11T12:00:00Z","raid":{"disks":1}}`),
					&f,
				))

				return raid.From(&f)
			},
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Nil(info)
			},
		},
		{
			name: "a second document in the same Facts has only its own facts",
			run: func() (*raidInfo, error) {
				var f gohai.Facts
				s.Require().NoError(json.Unmarshal(
					[]byte(`{"collect_time":"2026-04-11T12:00:00Z","acme.raid":{"disks":1}}`),
					&f,
				))
				s.Require().NoError(json.Unmarshal(
					[]byte(`{"collect_time":"2026-04-11T12:00:00Z"}`),
					&f,
				))

				return raid.From(&f)
			},
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Nil(info)
			},
		},
		{
			name: "nil Facts have no fact",
			run: func() (*raidInfo, error) {
				var f *gohai.Facts

				return raid.From(f)
			},
			validateFunc: func(info *raidInfo, err error) {
				s.NoError(err)
				s.Nil(info)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.run())
		})
	}
}

func (s *FactsPublicTestSuite) TestFact() {
	raid := newRaid("acme.raid", giving(&raidInfo{Disks: 2}, nil))
	tests := []struct {
		name         string
		facts        func() *gohai.Facts
		validateFunc func(*gohai.Facts)
	}{
		{
			name:  "nil facts have no fact",
			facts: func() *gohai.Facts { return nil },
			validateFunc: func(f *gohai.Facts) {
				info, err := platform.Key.From(f)
				s.NoError(err)
				s.Nil(info)
			},
		},
		{
			name: "a built-in fact reads typed through the key of its collector",
			facts: func() *gohai.Facts {
				return &gohai.Facts{Platform: &platform.Info{Name: "ubuntu"}}
			},
			validateFunc: func(f *gohai.Facts) {
				info, err := platform.Key.From(f)
				s.NoError(err)
				s.Same(f.Platform, info)
			},
		},
		{
			name:  "a built-in with no fact reads nil",
			facts: func() *gohai.Facts { return &gohai.Facts{} },
			validateFunc: func(f *gohai.Facts) {
				info, err := platform.Key.From(f)
				s.NoError(err)
				s.Nil(info)
			},
		},
		{
			name: "an extension fact reads from its JSON",
			facts: func() *gohai.Facts {
				var f gohai.Facts
				s.Require().NoError(json.Unmarshal(
					[]byte(`{"collect_time":"2026-04-11T12:00:00Z","acme.raid":{"disks":3}}`),
					&f,
				))

				return &f
			},
			validateFunc: func(f *gohai.Facts) {
				info, err := raid.From(f)
				s.NoError(err)
				s.Equal(&raidInfo{Disks: 3}, info)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(tt.facts())
		})
	}
}
