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
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/skills"
)

type SkillsPublicTestSuite struct {
	suite.Suite
}

func TestSkillsPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SkillsPublicTestSuite))
}

// userSkillsText is the text that gohai skill install writes for a user:
// each file of each skill, and the gohai section of AGENTS.md.
func (s *SkillsPublicTestSuite) userSkillsText() string {
	var b strings.Builder
	b.WriteString(skills.Section)
	err := fs.WalkDir(skills.Embedded(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(skills.Embedded(), p)
		b.Write(data)

		return err
	})
	s.Require().NoError(err)

	return b.String()
}

// groups is the path of each command under path that has commands under
// it, from help --json, as gohai help prints it: such as "collector spec".
func (s *SkillsPublicTestSuite) groups(
	path []string,
	out map[string]bool,
) {
	var b bytes.Buffer
	args := append(append([]string{"help"}, path...), "--json")
	s.Require().Zero(cmd.Execute(context.Background(), args, strings.NewReader(""), &b, io.Discard))
	var doc cli.HelpDocument
	s.Require().NoError(json.Unmarshal(b.Bytes(), &doc))
	if len(path) > 0 && len(doc.Command.Subcommands) > 0 {
		out[strings.Join(path, " ")] = true
	}
	for _, sub := range doc.Command.Subcommands {
		if sub.Name == "help" || sub.Name == "completion" {
			continue
		}
		s.groups(append(append([]string{}, path...), sub.Name), out)
	}
}

// TestSkillsTeachEachGroup: each command group is named by a skill that a
// user installs, so a person with only the binary can learn it, as the
// skills of osapi do (osapi-io/osapi#1473).
func (s *SkillsPublicTestSuite) TestSkillsTeachEachGroup() {
	text := s.userSkillsText()
	all := map[string]bool{}
	s.groups(nil, all)
	s.NotEmpty(all)
	var missing []string
	for g := range all {
		if !strings.Contains(text, "gohai "+g) {
			missing = append(missing, g)
		}
	}
	sort.Strings(missing)
	for _, g := range missing {
		s.Failf("no skill names the group", "gohai %s: no skill that a user installs names it; "+
			"add it to the gohai skill or the write-an-extension skill, with its --json use", g)
	}
}

// repoPath is a path into the repository of gohai, which a user of the
// binary does not have. A Go import path is the only path that a skill
// has.
var repoPath = regexp.MustCompile(
	`(^|[\s(\x60])(internal|cmd|pkg|docs|examples|scripts|schemas|asset)/[\w./-]+|\.go\b`,
)

// TestSkillsPointAtNoSource: a skill that a user installs names no file of
// the repository of gohai.
func (s *SkillsPublicTestSuite) TestSkillsPointAtNoSource() {
	for _, line := range strings.Split(s.userSkillsText(), "\n") {
		if repoPath.MatchString(line) {
			s.Failf("a user skill points at the source", "%q", strings.TrimSpace(line))
		}
	}
}
