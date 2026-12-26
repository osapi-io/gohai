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

package cmd_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/spec"
)

type CollectorPublicTestSuite struct {
	suite.Suite
}

func TestCollectorPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CollectorPublicTestSuite))
}

func (s *CollectorPublicTestSuite) TestWriteProblems() {
	problems := []spec.Problem{{
		Collector: "bad", Rule: "name", Message: "is not lowercase.", Fix: "rename it.",
	}}
	tests := []struct {
		name         string
		asJSON       bool
		validateFunc func(out string, err error)
	}{
		{
			name: "a problem prints its fix and fails",
			validateFunc: func(out string, err error) {
				s.Error(err)
				s.Equal("bad [name]: is not lowercase. Fix: rename it.\n", out)
			},
		},
		{
			name:   "a problem as JSON is the validation, with the fix of its rule, and fails",
			asJSON: true,
			validateFunc: func(out string, err error) {
				s.Error(err)
				s.JSONEq(`{
					"collectors": 3,
					"valid": false,
					"problems": [{"collector": "bad", "rule": "name", "message": "is not lowercase.", "fix": "rename it."}],
					"fixes": {"name": "rename it."}
				}`, out)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var out bytes.Buffer
			err := cmd.WriteProblems(&out, 3, problems, tt.asJSON)
			tt.validateFunc(out.String(), err)
		})
	}
}

func (s *CollectorPublicTestSuite) TestNewCollectorCommand() {
	tests := []executeCase{
		{
			name: "collector validate passes every collector",
			args: []string{"collector", "validate"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "Every collector passes each rule.")
			},
		},
		{
			name: "collector validate --json is valid, with the number of collectors",
			args: []string{"collector", "validate", "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				var doc map[string]any
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Equal(true, doc["valid"])
				s.Positive(doc["collectors"])
				s.NotContains(doc, "problems")
				s.NotContains(doc, "fixes")
			},
		},
		{
			name: "collector validate fails when the collectors cannot be listed",
			args: []string{"collector", "validate"},
			setup: func() func() {
				return cmd.SetCollectorsFn(func() ([]catalog.Spec, error) {
					return nil, errors.New("the empty host cannot be made")
				})
			},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(out)
				s.Contains(errOut, "validate the collectors: the empty host cannot be made")
			},
		},
		{
			name: "collector validate --json fails when its output fails",
			args: []string{"collector", "validate", "--json"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *CollectorPublicTestSuite) TestWriteCollectorList() {
	tests := []executeCase{
		{
			name: "collector list prints a table",
			args: []string{"collector", "list"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "NAME")
				s.Contains(out, "DEPENDS ON")
				s.Contains(out, "none")
			},
		},
		{
			name: "collector list --json prints each collector",
			args: []string{"collector", "list", "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				var doc struct {
					Items []catalog.Spec `json:"items"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.NotEmpty(doc.Items)
			},
		},
		{
			name: "collector list fails when its output fails",
			args: []string{"collector", "list"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
		{
			name: "collector list fails when the collectors cannot be listed",
			args: []string{"collector", "list"},
			setup: func() func() {
				return cmd.SetCollectorsFn(func() ([]catalog.Spec, error) {
					return nil, errors.New("the empty host cannot be made")
				})
			},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(out)
				s.Contains(errOut, "list the collectors: the empty host cannot be made")
			},
		},
		{
			name: "collector list --json fails when its output fails",
			args: []string{"collector", "list", "--json"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *CollectorPublicTestSuite) TestWriteCollector() {
	tests := []executeCase{
		{
			name: "collector get shows the fields and the reads",
			args: []string{"collector", "get", "--name", "uptime"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "Collector:    uptime")
				s.Contains(out, "Privilege:    none")
				s.Contains(out, "Reads on")
			},
		},
		{
			name: "collector get of a collector that needs privilege says what a run without it gives",
			args: []string{"collector", "get", "--name", "users"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "Privilege:    /etc/shadow")
				s.Contains(
					out,
					"Without it:   locked is unset for each account on Linux (status ok)",
				)
			},
		},
		{
			name: "collector get of a cloud collector names its network",
			args: []string{"collector", "get", "--name", "ec2"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "Network:")
				s.Contains(out, "nothing")
			},
		},
		{
			name: "collector get --json",
			args: []string{"collector", "get", "--name", "uptime", "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, `"name": "uptime"`)
			},
		},
		{
			name: "collector get refuses an unknown name",
			args: []string{"collector", "get", "--name", "nope"},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, `no collector named "nope"`)
			},
		},
		{
			name: "collector get refuses no --name, as a usage error",
			args: []string{"collector", "get"},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(2, code)
				s.Empty(out)
				s.Contains(errOut, `required flag(s) "name" not set`)
			},
		},
		{
			name: "collector get fails when the collectors cannot be listed",
			args: []string{"collector", "get", "--name", "uptime"},
			setup: func() func() {
				return cmd.SetCollectorsFn(func() ([]catalog.Spec, error) {
					return nil, errors.New("the empty host cannot be made")
				})
			},
			validateFunc: func(code int, out, errOut string) {
				s.Equal(1, code)
				s.Empty(out)
				s.Contains(errOut, "get the collector: the empty host cannot be made")
			},
		},
		{
			name: "collector get fails when its output fails",
			args: []string{"collector", "get", "--name", "uptime"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *CollectorPublicTestSuite) TestWriteTerms() {
	tests := []executeCase{
		{
			name: "collector spec get prints each part",
			args: []string{"collector", "spec", "get"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "Use:")
			},
		},
		{
			name: "collector spec get --json",
			args: []string{"collector", "spec", "get", "--json"},
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				var doc struct {
					Kinds []spec.Section `json:"kinds"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Equal(spec.CollectorSpec().Sections(), doc.Kinds)
			},
		},
		{
			name: "collector spec get fails when its output fails",
			args: []string{"collector", "spec", "get"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
	}

	runExecute(&s.Suite, tests)
}
