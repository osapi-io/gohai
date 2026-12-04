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

package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Skill is one skill that the binary has.
type Skill struct {
	// Name is the directory of the skill, and the name in its front matter.
	Name string `json:"name"`
	// Description is the description in its front matter.
	Description string `json:"description"`
	// References are the other files of the skill, relative to its
	// directory.
	References []string `json:"references"`
}

// ErrNotFound is the error for a skill or a file that the binary does not
// have.
var ErrNotFound = errors.New("not found")

// Catalog lists the skills of src, a directory of skills, sorted by name.
func Catalog(
	src fs.FS,
) ([]Skill, error) {
	dirs, err := fs.ReadDir(src, ".")
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	out := []Skill{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		s, err := describe(src, d.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Skill) int { return strings.Compare(a.Name, b.Name) })

	return out, nil
}

// Read returns a file of the skill name in src: its SKILL.md when reference
// is empty, or the reference file, relative to the directory of the skill.
func Read(
	src fs.FS,
	name string,
	reference string,
) ([]byte, error) {
	file := "SKILL.md"
	if reference != "" {
		file = path.Clean(reference)
	}
	p := path.Join(name, file)
	if name == "" || strings.Contains(name, "/") || !fs.ValidPath(p) ||
		!strings.HasPrefix(p, name+"/") {
		return nil, fmt.Errorf("skill %q, file %q: %w", name, reference, ErrNotFound)
	}
	if _, err := fs.Stat(src, path.Join(name, "SKILL.md")); err != nil {
		return nil, fmt.Errorf("skill %q: %w", name, ErrNotFound)
	}
	data, err := fs.ReadFile(src, p)
	if err != nil {
		return nil, fmt.Errorf("skill %q, file %q: %w", name, reference, ErrNotFound)
	}

	return data, nil
}

// describe reads the description in the front matter and the other files
// of one skill. The front matter is the lines between two --- lines, and
// the description is on one line of it.
func describe(
	src fs.FS,
	name string,
) (Skill, error) {
	data, err := fs.ReadFile(src, path.Join(name, "SKILL.md"))
	if err != nil {
		return Skill{}, fmt.Errorf("skill %q: %w", name, err)
	}
	s := Skill{Name: name, References: []string{}}
	if head, ok := strings.CutPrefix(string(data), "---\n"); ok {
		head, _, _ = strings.Cut(head, "\n---")
		for line := range strings.Lines(head) {
			if d, ok := strings.CutPrefix(line, "description:"); ok {
				s.Description = strings.Trim(strings.TrimSpace(d), `"'`)
			}
		}
	}
	err = fs.WalkDir(src, name, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && p != path.Join(name, "SKILL.md") {
			s.References = append(s.References, strings.TrimPrefix(p, name+"/"))
		}

		return err
	})
	if err != nil {
		return Skill{}, fmt.Errorf("skill %q: %w", name, err)
	}

	return s, nil
}
