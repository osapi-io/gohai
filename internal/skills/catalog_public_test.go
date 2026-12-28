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

package skills_test

import (
	"errors"
	"io/fs"
	"regexp"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/skills"
)

type CatalogPublicTestSuite struct {
	suite.Suite
}

func TestCatalogPublicTestSuite(t *testing.T) {
	suite.Run(t, new(CatalogPublicTestSuite))
}

// twoSkills is a directory of two skills, one with a reference file, and a
// file that is not a skill.
var twoSkills = fstest.MapFS{
	"write-it/SKILL.md": {
		Data: []byte("---\nname: write-it\ndescription: \"Write it.\"\n---\n\n# Write it\n"),
	},
	"write-it/references/rules.md": {Data: []byte("# Rules\n")},
	"read-it/SKILL.md":             {Data: []byte("# Read it, with no front matter\n")},
	"README.md":                    {Data: []byte("not a skill\n")},
}

// failFS fails to open each name in fail, as a directory that cannot be
// read does.
type failFS struct {
	fs.FS
	fail map[string]bool
}

func (f failFS) Open(
	name string,
) (fs.File, error) {
	if f.fail[name] {
		return nil, errors.New("permission denied")
	}

	return f.FS.Open(name)
}

func (s *CatalogPublicTestSuite) TestCatalog() {
	tests := []struct {
		name         string
		src          fs.FS
		validateFunc func([]skills.Skill, error)
	}{
		{
			name: "each skill, sorted, with its description and its other files",
			src:  twoSkills,
			validateFunc: func(got []skills.Skill, err error) {
				s.Require().NoError(err)
				s.Equal([]skills.Skill{
					{Name: "read-it", References: []string{}},
					{
						Name:        "write-it",
						Description: "Write it.",
						References:  []string{"references/rules.md"},
					},
				}, got)
			},
		},
		{
			name: "the skills of the binary each have a description",
			src:  skills.Embedded(),
			validateFunc: func(got []skills.Skill, err error) {
				s.Require().NoError(err)
				names := make([]string, 0, len(got))
				for _, sk := range got {
					names = append(names, sk.Name)
					s.NotEmpty(sk.Description)
				}
				s.Equal([]string{"gohai", "gohai-extension"}, names)
			},
		},
		{
			// osapi skill install writes to the same directory, so a name
			// without the prefix can replace a skill of osapi.
			name: "the name of each skill of the binary starts with gohai",
			src:  skills.Embedded(),
			validateFunc: func(got []skills.Skill, err error) {
				s.Require().NoError(err)
				prefixed := regexp.MustCompile(`^gohai(-|$)`)
				var unprefixed []string
				for _, sk := range got {
					if !prefixed.MatchString(sk.Name) {
						unprefixed = append(unprefixed, sk.Name)
					}
					data, err := skills.Read(skills.Embedded(), sk.Name, "")
					s.Require().NoError(err)
					s.Contains(string(data), "\nname: "+sk.Name+"\n")
				}
				s.Empty(unprefixed)
			},
		},
		{
			name: "a directory that cannot be read is an error",
			src:  failFS{FS: twoSkills, fail: map[string]bool{".": true}},
			validateFunc: func(_ []skills.Skill, err error) {
				s.ErrorContains(err, "list skills: permission denied")
			},
		},
		{
			name: "a skill with no SKILL.md is an error",
			src:  fstest.MapFS{"broken/notes.md": {Data: []byte("x")}},
			validateFunc: func(_ []skills.Skill, err error) {
				s.ErrorContains(err, `skill "broken"`)
			},
		},
		{
			name: "a skill whose files cannot be listed is an error",
			src:  failFS{FS: twoSkills, fail: map[string]bool{"write-it/references": true}},
			validateFunc: func(_ []skills.Skill, err error) {
				s.ErrorContains(err, `skill "write-it": permission denied`)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(skills.Catalog(tt.src))
		})
	}
}

func (s *CatalogPublicTestSuite) TestRead() {
	tests := []struct {
		name         string
		skill        string
		reference    string
		validateFunc func([]byte, error)
	}{
		{
			name:  "the SKILL.md of a skill",
			skill: "write-it",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Contains(string(b), "# Write it")
			},
		},
		{
			name:      "a reference file of a skill",
			skill:     "write-it",
			reference: "references/rules.md",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Equal("# Rules\n", string(b))
			},
		},
		{
			name:  "a skill the binary does not have",
			skill: "nope",
			validateFunc: func(_ []byte, err error) {
				s.ErrorIs(err, skills.ErrNotFound)
			},
		},
		{
			name:      "a reference the skill does not have",
			skill:     "write-it",
			reference: "references/nope.md",
			validateFunc: func(_ []byte, err error) {
				s.ErrorIs(err, skills.ErrNotFound)
			},
		},
		{
			name:      "a reference outside the skill",
			skill:     "write-it",
			reference: "../read-it/SKILL.md",
			validateFunc: func(_ []byte, err error) {
				s.ErrorIs(err, skills.ErrNotFound)
			},
		},
		{
			name:  "a name with a slash",
			skill: "write-it/references",
			validateFunc: func(_ []byte, err error) {
				s.ErrorIs(err, skills.ErrNotFound)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(skills.Read(twoSkills, tt.skill, tt.reference))
		})
	}
}
