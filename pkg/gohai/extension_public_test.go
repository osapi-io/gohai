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

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/collectors/dmi"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

// raidInfo is the fact of the test extension.
type raidInfo struct {
	Disks int     `json:"disks"`
	Ratio float64 `json:"ratio,omitempty"`
}

// newRaid is an extension called name whose fact is what read gives, as a
// program makes one with collector.New.
func newRaid(
	name string,
	read collector.CollectFunc[raidInfo],
	opts ...collector.Option,
) *collector.Of[raidInfo] {
	return collector.New(name, collector.CategoryMisc, read, opts...)
}

// giving is a collect function that gives out and err.
func giving(
	out *raidInfo,
	err error,
) collector.CollectFunc[raidInfo] {
	return func(context.Context, source.Sources, collector.PriorResults) (*raidInfo, error) {
		return out, err
	}
}

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// collect runs gohai with only the collectors of opts, and returns the facts.
func (s *ExtensionPublicTestSuite) collect(
	opts ...gohai.Option,
) (*gohai.Facts, error) {
	g, err := gohai.New(opts...)
	if err != nil {
		return nil, err
	}

	return g.Collect(context.Background())
}

func (s *ExtensionPublicTestSuite) TestWithExtension() {
	raid := newRaid("acme.raid", giving(&raidInfo{Disks: 2}, nil))
	tests := []struct {
		name         string
		opts         []gohai.Option
		validateFunc func(*gohai.Facts, error)
	}{
		{
			name: "the fact of an extension reads back typed, with its status",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithEnabled("acme.raid")},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				info, err := raid.From(f)
				s.Require().NoError(err)
				s.Equal(&raidInfo{Disks: 2}, info)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
				s.Contains(f.String(), "1 collectors")
			},
		},
		{
			name: "the fact of an extension is in the JSON under its name, and reads back typed",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithEnabled("acme.raid")},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				b, err := f.JSON()
				s.Require().NoError(err)
				s.Contains(string(b), `"acme.raid":{"disks":2}`)
				var back gohai.Facts
				s.Require().NoError(json.Unmarshal(b, &back))
				info, err := raid.From(&back)
				s.Require().NoError(err)
				s.Equal(&raidInfo{Disks: 2}, info)
			},
		},
		{
			name: "the default set runs an extension",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", giving(&raidInfo{Disks: 1}, nil))),
				gohai.WithCollectors("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
			},
		},
		{
			name: "an extension reads the fact of a built-in that it depends on",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid(
					"acme.raid",
					func(
						_ context.Context,
						_ source.Sources,
						prior collector.PriorResults,
					) (*raidInfo, error) {
						_, ok := collector.GetDep[*dmi.Info](prior, "dmi")
						if !ok {
							return nil, errors.New("no dmi")
						}

						return &raidInfo{Disks: 1}, nil
					},
					collector.DependsOn("dmi"),
				)),
				gohai.WithSources(source.Sources{
					FS: sourcetest.FS(s.T(), map[string]string{
						"/sys/class/dmi/id/sys_vendor": "Example Inc.\n",
					}),
				}),
				gohai.WithCollectors("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
				s.NotNil(f.DMI)
			},
		},
		{
			name: "an extension that gives no fact is absent",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", giving(nil, nil))),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				info, err := raid.From(f)
				s.NoError(err)
				s.Nil(info)
				s.Equal(gohai.StatusAbsent, f.Status["acme.raid"])
			},
		},
		{
			name: "a fact that does not encode fails the extension",
			opts: []gohai.Option{
				gohai.WithExtension(
					newRaid("acme.raid", giving(&raidInfo{Ratio: math.NaN()}, nil)),
				),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusFailed, f.Status["acme.raid"])
				s.Contains(f.Errors["acme.raid"], "encode the fact: json: unsupported value: NaN")
				_, err = f.JSON()
				s.NoError(err)
			},
		},
		{
			name: "an extension reads the sources of WithSources",
			opts: []gohai.Option{
				gohai.WithExtension(newRaid("acme.raid", func(
					_ context.Context,
					src source.Sources,
					_ collector.PriorResults,
				) (*raidInfo, error) {
					b, err := src.FS.ReadFile("/etc/raid")
					if err != nil {
						return nil, err
					}

					return &raidInfo{Disks: len(b)}, nil
				})),
				gohai.WithSources(source.Sources{
					FS: sourcetest.FS(s.T(), map[string]string{"/etc/raid": "abc"}),
				}),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				info, err := raid.From(f)
				s.Require().NoError(err)
				s.Equal(3, info.Disks)
			},
		},
		{
			name: "a nil extension is an error",
			opts: []gohai.Option{gohai.WithExtension((*collector.Of[raidInfo])(nil))},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(err, "extension: nil, not the result of collector.New")
			},
		},
		{
			name: "a name that is not <vendor>.<name> is an error",
			opts: []gohai.Option{gohai.WithExtension(newRaid("raid", giving(nil, nil)))},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(
					err,
					`extension "raid": want a name of the form <vendor>.<name>, in lower case`,
				)
			},
		},
		{
			name: "a category that is not a collector.Category constant is an error",
			opts: []gohai.Option{
				gohai.WithExtension(
					collector.New("acme.raid", collector.Category("kitchen"), giving(nil, nil)),
				),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(
					err,
					`extension "acme.raid": the category "kitchen" is not one of the collector.Category constants`,
				)
			},
		},
		{
			name: "the zero Of is an error, by its empty name",
			opts: []gohai.Option{gohai.WithExtension(&collector.Of[raidInfo]{})},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(
					err,
					`extension "": want a name of the form <vendor>.<name>, in lower case`,
				)
			},
		},
		{
			name: "a nil collect function is an error of New",
			opts: []gohai.Option{
				gohai.WithExtension(
					collector.New[raidInfo]("acme.raid", collector.CategoryMisc, nil),
				),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(err, `extension "acme.raid": no collect function`)
			},
		},
		{
			name: "a dependency that is not registered is an error of New",
			opts: []gohai.Option{
				gohai.WithExtension(
					newRaid("acme.raid", giving(nil, nil), collector.DependsOn("acme.nope")),
				),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(err, `extension "acme.raid": unknown collector "acme.nope"`)
			},
		},
		{
			name: "an extension that depends on itself is an error of New",
			opts: []gohai.Option{
				gohai.WithExtension(
					newRaid("acme.raid", giving(nil, nil), collector.DependsOn("acme.raid")),
				),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(err, `extension "acme.raid": depends on itself`)
			},
		},
		{
			name: "a dependency cycle among extensions is an error of New",
			opts: []gohai.Option{
				gohai.WithExtension(
					newRaid("acme.raid", giving(nil, nil), collector.DependsOn("acme.disk")),
				),
				gohai.WithExtension(
					newRaid("acme.disk", giving(nil, nil), collector.DependsOn("acme.raid")),
				),
			},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.EqualError(
					err,
					`extension "acme.raid": dependency cycle detected among collectors`,
				)
			},
		},
		{
			name: "an extension may depend on a later extension",
			opts: []gohai.Option{
				gohai.WithExtension(
					newRaid(
						"acme.raid",
						giving(&raidInfo{Disks: 1}, nil),
						collector.DependsOn("acme.disk"),
					),
				),
				gohai.WithExtension(newRaid("acme.disk", giving(&raidInfo{Disks: 2}, nil))),
				gohai.WithEnabled("acme.raid"),
			},
			validateFunc: func(f *gohai.Facts, err error) {
				s.Require().NoError(err)
				s.Equal(gohai.StatusOK, f.Status["acme.raid"])
				s.Equal(gohai.StatusOK, f.Status["acme.disk"])
			},
		},
		{
			name: "two extensions with one name are an error",
			opts: []gohai.Option{gohai.WithExtension(raid), gohai.WithExtension(raid)},
			validateFunc: func(_ *gohai.Facts, err error) {
				s.ErrorContains(err, `register extension "acme.raid"`)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(s.collect(tt.opts...))
		})
	}
}

func (s *ExtensionPublicTestSuite) TestFactsJSON() {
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
