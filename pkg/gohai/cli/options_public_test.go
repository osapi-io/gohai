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

package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/cli"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

type OptionsPublicTestSuite struct {
	suite.Suite
}

func TestOptionsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(OptionsPublicTestSuite))
}

// raidInfo is the fact of the test extension.
type raidInfo struct {
	Disks int `json:"disks"`
}

// raidExtension is an extension as a program writes one for its own gohai
// binary. WithExtension takes only a type that embeds gohai.Extension, which
// a generated mock cannot, so it is the extension under test.
type raidExtension struct {
	gohai.Extension[raidInfo]
}

// newRaid is the acme.raid extension.
func newRaid() *raidExtension {
	return &raidExtension{Extension: gohai.NewExtension[raidInfo]("acme.raid")}
}

// Category is hardware.
func (*raidExtension) Category() collector.Category {
	return collector.CategoryHardware
}

// Collect gives two disks.
func (*raidExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return &raidInfo{Disks: 2}, nil
}

// factsWith is a facts document with value under acme.raid.
func factsWith(
	value string,
) string {
	return `{"collect_time":"2026-04-11T12:00:00Z","collect_duration_ns":1,"acme.raid":` +
		value + `}`
}

func (s *OptionsPublicTestSuite) TestWithExtension() {
	raid := newRaid()
	tests := []executeCase{
		{
			name: "collect runs an extension by its flag, and its fact reads back typed",
			args: []string{"collect", "--no-defaults", "--collector.acme.raid"},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				var facts gohai.Facts
				s.Require().NoError(json.Unmarshal([]byte(out), &facts))
				info, ok := raid.From(&facts)
				s.Require().True(ok)
				s.Equal(&raidInfo{Disks: 2}, info)
			},
		},
		{
			name: "collect runs an extension by its category",
			args: []string{"collect", "--no-defaults", "--category", "hardware"},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				s.Contains(out, `"acme.raid":{"disks":2}`)
			},
		},
		{
			name: "collect leaves out an extension that its flag disables",
			args: []string{
				"collect", "--no-defaults", "--category", "hardware", "--no-collector.acme.raid",
			},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				s.NotContains(out, "acme.raid")
			},
		},
		{
			name: "collect --list-collectors has the extension",
			args: []string{"collect", "--list-collectors"},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "acme.raid")
			},
		},
		{
			name: "collector get shows the extension",
			args: []string{"collector", "get", "--name", "acme.raid", "--json"},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				var got gohai.CollectorSpec
				s.Require().NoError(json.Unmarshal([]byte(out), &got))
				s.True(got.Extension)
				s.Equal([]gohai.Field{{Name: "disks", Type: "int"}}, got.Fields)
			},
		},
		{
			name: "collector get names an extension, which has no constructor",
			args: []string{"collector", "get", "--name", "acme.raid"},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				s.Contains(out, "Extension:    true")
				s.NotContains(out, "Constructor:")
			},
		},
		{
			name: "collector validate checks the extension with the built-ins",
			args: []string{"collector", "validate", "--json"},
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code, errOut)
				s.JSONEq(`[]`, out)
			},
		},
		{
			name: "collector validate gives the problems of an extension",
			args: []string{"collector", "validate", "--json"},
			opts: []cli.Option{cli.WithExtension(&countExtension{
				Extension: gohai.NewExtension[int]("acme.count"),
			})},
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				s.Contains(out, `"collector": "acme.count"`)
				s.Contains(out, `"rule": "facts"`)
			},
		},
		{
			name: "validate passes the fact of an extension of its type",
			args: []string{"validate"},
			in:   strings.NewReader(factsWith(`{"disks":2}`)),
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, _ string, errOut string) {
				s.Zero(code, errOut)
			},
		},
		{
			name: "validate fails the fact of an extension of another type",
			args: []string{"validate"},
			in:   strings.NewReader(factsWith(`"two disks"`)),
			opts: []cli.Option{cli.WithExtension(raid)},
			validateFunc: func(code int, _ string, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "acme.raid")
			},
		},
		{
			name: "validate with no extension passes the fact of one it does not know",
			args: []string{"validate"},
			in:   strings.NewReader(factsWith(`"two disks"`)),
			validateFunc: func(code int, _ string, errOut string) {
				s.Zero(code, errOut)
			},
		},
		{
			name: "validate whose schema cannot be built is an error",
			args: []string{"validate"},
			in:   strings.NewReader(factsWith(`{"disks":2}`)),
			setup: func() func() {
				return cli.SetSchemaFn(func(...gohai.Option) ([]byte, error) {
					return nil, errors.New("type taken")
				})
			},
			validateFunc: func(code int, _ string, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "build the schema: type taken")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *OptionsPublicTestSuite) TestNewCollectorCommand() {
	tests := []struct {
		name         string
		opts         []cli.Option
		validateFunc func(out string, err error)
	}{
		{
			name: "a program that mounts the command lists its extensions",
			opts: []cli.Option{cli.WithExtension(newRaid())},
			validateFunc: func(out string, err error) {
				s.Require().NoError(err)
				s.Contains(out, "acme.raid")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			cmd := cli.NewCollectorCommand("acmectl collector", tt.opts...)
			var out strings.Builder
			cmd.SetOut(&out)
			cmd.SetArgs([]string{"list"})
			err := cmd.Execute()
			tt.validateFunc(out.String(), err)
		})
	}
}

func (s *OptionsPublicTestSuite) TestRun() {
	tests := []struct {
		name         string
		args         []string
		validateFunc func(code int)
	}{
		{
			name: "the binary's name comes first, and the command runs",
			args: []string{"acme-gohai", "version"},
			validateFunc: func(code int) {
				s.Zero(code)
			},
		},
		{
			name: "no arguments prints the help",
			args: nil,
			validateFunc: func(code int) {
				s.Zero(code)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Run writes to the process's streams; a test sends them away.
			devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			s.Require().NoError(err)
			defer func() { _ = devnull.Close() }()
			oldOut, oldErr := os.Stdout, os.Stderr
			os.Stdout, os.Stderr = devnull, devnull
			defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
			tt.validateFunc(cli.Run(tt.args, cli.WithExtension(newRaid())))
		})
	}
}

// countExtension is an extension whose fact is not a struct, which breaks
// the facts rule.
type countExtension struct {
	gohai.Extension[int]
}

// Category is misc.
func (*countExtension) Category() collector.Category {
	return collector.CategoryMisc
}

// Collect gives no fact.
func (*countExtension) Collect(
	context.Context,
	collector.PriorResults,
) (any, error) {
	return nil, nil
}
