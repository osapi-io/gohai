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
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
)

type VersionPublicTestSuite struct {
	suite.Suite
}

func TestVersionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(VersionPublicTestSuite))
}

func (s *VersionPublicTestSuite) TestBuildVersion() {
	info := func() func() {
		return cmd.SetBuildInfo("v1.2.3", "abc123", "clean", "2026-11-26", "goreleaser")
	}
	tests := []executeCase{
		{
			name:  "version prints a table of the build, and no extension",
			args:  []string{"version"},
			setup: both(info, with()),
			validateFunc: func(code int, out, errOut string) {
				s.Zero(code)
				s.Empty(errOut)
				s.Contains(out, "VERSION     v1.2.3\n")
				s.Contains(out, "COMMIT      abc123\n")
				s.Contains(out, "TREE STATE  clean\n")
				s.Contains(out, "BUILD DATE  2026-11-26\n")
				s.Contains(out, "EXTENSIONS  none\n")
			},
		},
		{
			name:  "version prints a row for each extension",
			args:  []string{"version"},
			setup: both(info, both(with(raidExt), buildInfo(gohaiAt("v1.27.0", nil)))),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.NotContains(out, "EXTENSIONS")
				s.Contains(out, "acme.raid  collector  github.com/osapi-io/gohai  v1.27.0")
			},
		},
		{
			name:  "version --json has the snake_case keys and the extensions",
			args:  []string{"version", "--json"},
			setup: both(info, both(with(raidExt), buildInfo(gohaiAt("v1.27.0", nil)))),
			validateFunc: func(code int, out, _ string) {
				s.Require().Zero(code)
				var v map[string]any
				s.Require().NoError(json.Unmarshal([]byte(out), &v))
				s.Equal("v1.2.3", v["version"])
				s.Equal("abc123", v["commit"])
				s.Equal("clean", v["tree_state"])
				s.Equal("2026-11-26", v["build_date"])
				s.Equal("goreleaser", v["built_by"])
				s.Contains(v, "go_version")
				s.Equal([]any{map[string]any{
					"name":           "acme.raid",
					"kind":           "collector",
					"module":         "github.com/osapi-io/gohai",
					"module_version": "v1.27.0",
				}}, v["extensions"])
			},
		},
		{
			name:  "version --json of a binary with no extension has an empty list",
			args:  []string{"version", "-j"},
			setup: with(),
			validateFunc: func(code int, out, _ string) {
				s.Require().Zero(code)
				s.Contains(out, `"extensions": []`)
			},
		},
		{
			name: "version fails when its output fails",
			args: []string{"version"},
			out:  failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "write version")
			},
		},
		{
			name:  "version fails when the table of the extensions fails",
			args:  []string{"version"},
			out:   &failAfter{n: 1},
			setup: both(info, with(raidExt)),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "write version")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

// failAfter writes n times, then fails each write, as a pipe that closes.
type failAfter struct {
	n int
}

func (f *failAfter) Write(
	p []byte,
) (int, error) {
	if f.n == 0 {
		return 0, errors.New("broken pipe")
	}
	f.n--

	return len(p), nil
}
