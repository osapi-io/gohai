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
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

type RegisterPublicTestSuite struct {
	suite.Suite
}

func TestRegisterPublicTestSuite(t *testing.T) {
	suite.Run(t, new(RegisterPublicTestSuite))
}

func (s *RegisterPublicTestSuite) TestRegister() {
	tests := []struct {
		name         string
		register     func() []collector.Extension
		opts         func(registered []collector.Extension) []gohai.Option
		validateFunc func(registered []collector.Extension, f *gohai.Facts, err error)
	}{
		{
			name: "a registered extension runs in each Gohai, with no option that names it",
			register: func() []collector.Extension {
				r := newRaid("acme.raid", giving(&raidInfo{Disks: 3}, nil))
				gohai.Register(r)

				return []collector.Extension{r}
			},
			opts: func([]collector.Extension) []gohai.Option {
				return []gohai.Option{gohai.WithEnabled("acme.raid")}
			},
			validateFunc: func(registered []collector.Extension, f *gohai.Facts, err error) {
				s.Require().NoError(err)
				raid, ok := registered[0].(*collector.Of[raidInfo])
				s.Require().True(ok)
				info, err := raid.From(f)
				s.Require().NoError(err)
				s.Equal(&raidInfo{Disks: 3}, info)
			},
		},
		{
			name: "WithExtension of a registered extension adds nothing",
			register: func() []collector.Extension {
				r := newRaid("acme.raid", giving(&raidInfo{Disks: 1}, nil))
				gohai.Register(r)

				return []collector.Extension{r}
			},
			opts: func(registered []collector.Extension) []gohai.Option {
				return []gohai.Option{
					gohai.WithExtension(registered[0]),
					gohai.WithEnabled("acme.raid"),
				}
			},
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
			},
		},
		{
			name: "a registered extension and one of WithExtension both run",
			register: func() []collector.Extension {
				r := newRaid("acme.raid", giving(&raidInfo{Disks: 1}, nil))
				gohai.Register(r)

				return []collector.Extension{r}
			},
			opts: func([]collector.Extension) []gohai.Option {
				other := newRaid("acme.cache", giving(&raidInfo{Disks: 2}, nil))

				return []gohai.Option{
					gohai.WithExtension(other),
					gohai.WithEnabled("acme.raid", "acme.cache"),
				}
			},
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
				s.Equal(gohai.StatusOK, f.Status["acme.cache"])
			},
		},
		{
			name: "a second Register of one extension keeps it once",
			register: func() []collector.Extension {
				r := newRaid("acme.raid", giving(&raidInfo{Disks: 1}, nil))
				gohai.Register(r)
				gohai.Register(r)

				return []collector.Extension{r}
			},
			opts: func([]collector.Extension) []gohai.Option {
				return []gohai.Option{gohai.WithEnabled("acme.raid")}
			},
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Len(gohai.Extensions(), 1)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
			},
		},
		{
			name: "two registered extensions with one name are an error of New that names Register",
			register: func() []collector.Extension {
				a := newRaid("acme.raid", giving(nil, nil))
				b := newRaid("acme.raid", giving(nil, nil))
				gohai.Register(a)
				gohai.Register(b)

				return []collector.Extension{a, b}
			},
			opts: func([]collector.Extension) []gohai.Option {
				return []gohai.Option{gohai.WithCollectors("platform")}
			},
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.EqualError(
					err,
					`gohai.Register got two extensions named "acme.raid": `+
						"two modules in this binary register one name, and each needs its own",
				)
				s.Nil(f)
			},
		},
		{
			name: "a nil Register is an error of New that names Register",
			register: func() []collector.Extension {
				gohai.Register(nil)

				return nil
			},
			opts: func([]collector.Extension) []gohai.Option { return nil },
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.EqualError(
					err,
					"gohai.Register got a nil extension, not the result of collector.New",
				)
				s.Nil(f)
			},
		},
		{
			name: "a typed nil Register is an error of New that names Register",
			register: func() []collector.Extension {
				gohai.Register((*collector.Of[raidInfo])(nil))

				return nil
			},
			opts: func([]collector.Extension) []gohai.Option { return nil },
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.ErrorContains(err, "gohai.Register got a nil extension")
				s.Nil(f)
			},
		},
		{
			name: "New returns the error of a registered extension, since Register cannot",
			register: func() []collector.Extension {
				r := newRaid("raid", giving(nil, nil))
				gohai.Register(r)

				return []collector.Extension{r}
			},
			opts: func([]collector.Extension) []gohai.Option { return nil },
			validateFunc: func(_ []collector.Extension, f *gohai.Facts, err error) {
				s.ErrorContains(err, `extension "raid": want a name of the form <vendor>.<name>`)
				s.Nil(f)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer gohai.SetRegistered()()
			registered := tt.register()
			var (
				f   *gohai.Facts
				err error
			)
			g, err := gohai.New(tt.opts(registered)...)
			if err == nil {
				f, err = g.Collect(context.Background())
			}
			tt.validateFunc(registered, f, err)
		})
	}
}

func (s *RegisterPublicTestSuite) TestExtensions() {
	tests := []struct {
		name         string
		register     func()
		validateFunc func([]collector.Extension)
	}{
		{
			name:     "no Register is no extension",
			register: func() {},
			validateFunc: func(got []collector.Extension) {
				s.Empty(got)
			},
		},
		{
			name: "the extensions are in the order of the calls, and the slice is a copy",
			register: func() {
				gohai.Register(newRaid("acme.raid", giving(nil, nil)))
				gohai.Register(newRaid("acme.cache", giving(nil, nil)))
			},
			validateFunc: func(got []collector.Extension) {
				s.Require().Len(got, 2)
				s.Equal("acme.raid", got[0].Name())
				s.Equal("acme.cache", got[1].Name())
				got[0] = nil
				s.Equal("acme.raid", gohai.Extensions()[0].Name())
			},
		},
		{
			name: "Register from many goroutines keeps each extension",
			register: func() {
				var wg sync.WaitGroup
				for i := range 16 {
					wg.Go(func() {
						gohai.Register(newRaid(fmt.Sprintf("acme.raid%d", i), giving(nil, nil)))
						_ = gohai.Extensions()
					})
				}
				wg.Wait()
			},
			validateFunc: func(got []collector.Extension) {
				s.Len(got, 16)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer gohai.SetRegistered()()
			tt.register()
			tt.validateFunc(gohai.Extensions())
		})
	}
}

func (s *RegisterPublicTestSuite) TestBuiltinNames() {
	got := gohai.BuiltinNames()
	s.Contains(got, "platform")
	s.Contains(got, "cpu")
	s.Len(got, len(gohai.BuiltinCollectors(source.Sources{})))
}
