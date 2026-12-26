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

package spec_test

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/spec"
)

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// TestExtensionChecks checks that the rules of an extension are the rules of
// the SDK, then the rule of a schema file.
func (s *ExtensionPublicTestSuite) TestExtensionChecks() {
	checks := spec.ExtensionChecks()
	rules := make([]string, 0, len(checks))
	for _, c := range checks {
		rules = append(rules, c.Rule)
		s.NotEmpty(c.Requires)
		s.NotEmpty(c.Fix)
	}
	s.Equal([]string{
		"name",
		"category",
		"collect",
		"dependency",
		"privilege",
		"reads",
		"panic",
		"host",
		"fact",
		"doc",
		spec.RuleSchema,
	}, rules)
}
