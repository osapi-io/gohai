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

package load_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/load"
	"github.com/osapi-io/gohai/pkg/gohai/internal/platform"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

var (
	_ collector.Collector = (*load.Linux)(nil)
	_ collector.Collector = (*load.Darwin)(nil)
)

type LoadPublicTestSuite struct {
	suite.Suite
}

func TestLoadPublicTestSuite(t *testing.T) {
	suite.Run(t, new(LoadPublicTestSuite))
}

func (s *LoadPublicTestSuite) TestNew() {
	orig := platform.Detect
	defer func() { platform.Detect = orig }()

	tests := []struct {
		name         string
		detect       string
		validateFunc func(collector.Collector)
	}{
		{
			name:   "darwin dispatches to Darwin",
			detect: "darwin",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*load.Darwin)
				s.True(ok)
			},
		},
		{
			name:   "debian dispatches to Linux",
			detect: "debian",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*load.Linux)
				s.True(ok)
			},
		},
		{
			name:   "rhel dispatches to Linux",
			detect: "rhel",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*load.Linux)
				s.True(ok)
			},
		},
		{
			name:   "arch dispatches to Linux",
			detect: "arch",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*load.Linux)
				s.True(ok)
			},
		},
		{
			name:   "unknown dispatches to Linux",
			detect: "",
			validateFunc: func(c collector.Collector) {
				_, ok := c.(*load.Linux)
				s.True(ok)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			platform.Detect = func() string { return tt.detect }
			c := load.New()
			s.Equal("load", c.Name())
			s.Equal("misc", string(c.Category()))
			s.True(c.DefaultEnabled())
			s.Empty(c.Dependencies())
			tt.validateFunc(c)
		})
	}
}

func (s *LoadPublicTestSuite) TestCollect() {
	is := func(want *load.Info) func(any, error) {
		return func(got any, err error) {
			s.Require().NoError(err)
			s.Equal(want, got)
		}
	}
	// A failed read or parse gives no fact: an untyped nil, not a nil *Info
	// in an any.
	fails := func(msg string) func(any, error) {
		return func(got any, err error) {
			s.ErrorContains(err, msg)
			s.Exactly(nil, got)
		}
	}
	noFact := func(got any, err error) {
		s.Require().NoError(err)
		s.Exactly(nil, got)
	}
	tests := []struct {
		name         string
		variant      string
		host         string // a real host, as sourcetest.Host reads it
		files        map[string]string
		runner       sourcetest.Commands
		nilExec      bool
		validateFunc func(any, error)
	}{
		{
			name:         "linux: /proc/loadavg",
			variant:      "linux",
			files:        map[string]string{"/proc/loadavg": "0.25 0.50 1.00 1/412 12345\n"},
			validateFunc: is(&load.Info{One: 0.25, Five: 0.5, Fifteen: 1.0}),
		},
		{
			name:         "linux: no /proc/loadavg",
			variant:      "linux",
			validateFunc: fails("read /proc/loadavg"),
		},
		{
			name:    "linux: too few fields",
			variant: "linux",
			files: map[string]string{
				"/proc/loadavg": "0.25 0.50",
			},
			validateFunc: fails("no load averages"),
		},
		{
			name:    "linux: a field that is not a number",
			variant: "linux",
			files: map[string]string{
				"/proc/loadavg": "0.25 x 1.00",
			},
			validateFunc: fails(`load average "x"`),
		},
		{
			name:    "darwin: vm.loadavg",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{"sysctl -n vm.loadavg": "{ 1.50 2.00 2.50 }\n"},
			},
			validateFunc: is(&load.Info{One: 1.5, Five: 2.0, Fifteen: 2.5}),
		},
		{
			name:    "darwin: a vm.loadavg that does not parse",
			variant: "darwin",
			runner: sourcetest.Commands{
				Out: map[string]string{"sysctl -n vm.loadavg": "{ 1.50 }\n"},
			},
			validateFunc: fails("no load averages"),
		},
		{
			name:         "darwin: no Exec gives no fact",
			variant:      "darwin",
			nilExec:      true,
			validateFunc: noFact,
		},
		{
			name:    "darwin: sysctl fails",
			variant: "darwin",
			runner: sourcetest.Commands{
				Err: map[string]error{"sysctl -n vm.loadavg": errors.New("boom")},
			},
			validateFunc: fails("sysctl vm.loadavg: boom"),
		},
		{
			name:    "ubuntu-24.04: the real /proc/loadavg",
			variant: "host",
			host:    "testdata/ubuntu-24.04",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&load.Info{One: 0.08, Five: 0.20, Fifteen: 0.17}, got)
			},
		},
		{
			name:    "debian-13: the real /proc/loadavg",
			variant: "host",
			host:    "testdata/debian-13",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&load.Info{One: 0.23, Five: 0.16, Fifteen: 0.07}, got)
			},
		},
		{
			name:    "fedora-42: the real /proc/loadavg",
			variant: "host",
			host:    "testdata/fedora-42",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&load.Info{One: 0.30, Five: 0.09, Fifteen: 0.02}, got)
			},
		},
		{
			name:    "opensuse-leap-16.0: the real /proc/loadavg",
			variant: "host",
			host:    "testdata/opensuse-leap-16.0",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&load.Info{One: 0.20, Five: 0.19, Fifteen: 0.17}, got)
			},
		},
		{
			name:    "macos-26.5: the real sysctl vm.loadavg",
			variant: "host",
			host:    "testdata/macos-26.5",
			validateFunc: func(got any, err error) {
				s.Require().NoError(err)
				s.Equal(&load.Info{One: 5.36, Five: 6.42, Fifteen: 5.74}, got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			var c collector.Collector
			switch tt.variant {
			case "host":
				c = load.NewWith(sourcetest.Host(s.T(), tt.host))
			case "linux":
				c = &load.Linux{FS: sourcetest.FS(s.T(), tt.files)}
			case "darwin":
				d := &load.Darwin{Exec: tt.runner.Runner(s.T())}
				if tt.nilExec {
					d.Exec = nil
				}
				c = d
			}
			tt.validateFunc(c.Collect(context.Background(), nil))
		})
	}
}
