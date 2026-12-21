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

package xbuild_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/xbuild"
)

type ToolchainPublicTestSuite struct {
	suite.Suite
}

func TestToolchainPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ToolchainPublicTestSuite))
}

// TestExecute runs the go command that runs this test, so it is on PATH.
func (s *ToolchainPublicTestSuite) TestExecute() {
	tests := []struct {
		name         string
		cmd          string
		args         []string
		validateFunc func([]byte, error)
	}{
		{
			name: "a command that works gives its stdout",
			cmd:  "go",
			args: []string{"env", "GOWORK"},
			validateFunc: func(out []byte, err error) {
				s.Require().NoError(err)
				s.Equal("off\n", string(out))
			},
		},
		{
			name: "a GOFLAGS of the user is empty for the command",
			cmd:  "go",
			args: []string{"env", "GOFLAGS"},
			validateFunc: func(out []byte, err error) {
				s.Require().NoError(err)
				s.Equal("\n", string(out))
			},
		},
		{
			name: "a command that fails gives its stderr in the error",
			cmd:  "go",
			args: []string{"no-such-subcommand"},
			validateFunc: func(_ []byte, err error) {
				s.ErrorContains(err, "exec go: exit status")
				s.ErrorContains(err, "no-such-subcommand")
			},
		},
		{
			name: "a command that is not on PATH is an error with no stderr",
			cmd:  "gohai-test-no-such-command",
			validateFunc: func(_ []byte, err error) {
				s.ErrorContains(err, "exec gohai-test-no-such-command:")
			},
		},
	}

	s.T().Setenv("GOFLAGS", "-mod=vendor")
	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(xbuild.Toolchain().Execute(context.Background(), tt.cmd, tt.args...))
		})
	}
}
