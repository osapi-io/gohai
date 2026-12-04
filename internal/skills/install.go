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
	"bytes"
	// embed gives Section its text, from section.md.
	_ "embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/avfs/avfs"
)

// Tool is an agent tool that gohai installs its skills for.
type Tool struct {
	// Name is what --tool takes.
	Name string
	// SkillsDir is where the tool reads skills, relative to the repository.
	SkillsDir string
	// Pointer is the file that the tool reads in each session in place of
	// AGENTS.md, which gets a section that imports AGENTS.md, or "" for a
	// tool that reads AGENTS.md.
	Pointer string
}

// Tools are the tools that gohai installs its skills for, by name.
var Tools = map[string]Tool{
	"claude": {Name: "claude", SkillsDir: ".claude/skills", Pointer: "CLAUDE.md"},
	"codex":  {Name: "codex", SkillsDir: ".agents/skills"},
}

// Instructions is the file of each tool where gohai keeps its section.
const Instructions = "AGENTS.md"

// ToolNames are the names of Tools, sorted.
func ToolNames() []string {
	names := make([]string, 0, len(Tools))
	for n := range Tools {
		names = append(names, n)
	}
	slices.Sort(names)

	return names
}

// Status is what Install did to one file, or with check, what it would do.
type Status string

// The statuses of a file that Install looked at.
const (
	// Created is a file that did not exist.
	Created Status = "created"
	// Updated is a file that existed with other content.
	Updated Status = "updated"
	// Unchanged is a file that already had this content.
	Unchanged Status = "unchanged"
	// Removed is a file of an older gohai that this one does not have.
	Removed Status = "removed"
)

// Result is one file that Install looked at.
type Result struct {
	Path   string `json:"path"`
	Status Status `json:"status"`
}

// The markers around the section of gohai in an instructions file. The
// text between them is gohai's, and each install writes it again. The text
// outside them is the repository's, and Install does not change it.
const (
	beginMarker = "<!-- gohai:begin -->"
	endMarker   = "<!-- gohai:end -->"
)

// Section is the section of gohai in AGENTS.md, between the markers. It
// names the commands and the skills, and copies no rule, so it changes
// only when they move. just test formats section.md as markdown, so a
// repository that formats its markdown with mdformat does not change it.
//
//go:embed section.md
var Section string

// pointer is the section of a Pointer file: an import of AGENTS.md.
const pointer = beginMarker + "\n\n@" + Instructions + "\n\n" + endMarker + "\n"

// Install writes each skill of src, a directory of skills, into root for
// each tool, removes the files of an older gohai that this one does not
// have, writes the section of gohai in AGENTS.md, and a section that
// imports AGENTS.md in the Pointer file of each tool that has one. Run it
// again after an upgrade of gohai, to make the files agree with the
// binary. With check, Install changes no file, and gives the status that
// each file would get: each one that is not Unchanged is not current.
func Install(
	vfs avfs.VFS,
	root string,
	tools []Tool,
	src fs.FS,
	check bool,
) ([]Result, error) {
	// An absolute root, so that the path of a file under it, less the
	// root, is its path in the repository: with root ".", the old files of
	// .claude were read as claude, and each install removed its skills.
	abs, err := vfs.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("the repository %s: %w", root, err)
	}
	root = abs
	var results []Result
	for _, tool := range tools {
		r, err := installSkills(vfs, root, tool, src, check)
		results = append(results, r...)
		if err != nil {
			return results, err
		}
	}
	if len(tools) == 0 {
		return results, nil
	}
	status, err := writeSection(vfs, vfs.Join(root, Instructions), Section, check)
	if err != nil {
		return results, err
	}
	results = append(results, Result{Path: Instructions, Status: status})
	for _, tool := range tools {
		if tool.Pointer == "" {
			continue
		}
		status, err := writePointer(vfs, vfs.Join(root, tool.Pointer), check)
		if err != nil {
			return results, err
		}
		results = append(results, Result{Path: tool.Pointer, Status: status})
	}

	return results, nil
}

// installSkills writes each file of src in the skills directory of tool,
// then removes the files of an older gohai.
func installSkills(
	vfs avfs.VFS,
	root string,
	tool Tool,
	src fs.FS,
	check bool,
) ([]Result, error) {
	var results []Result
	shipped := map[string]bool{}
	skillDirs := map[string]bool{}
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		skill, _, _ := strings.Cut(p, "/")
		skillDirs[skill] = true
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		rel := path.Join(tool.SkillsDir, p)
		shipped[rel] = true
		status, err := writeFile(vfs, vfs.Join(root, rel), data, check)
		if err != nil {
			return err
		}
		results = append(results, Result{Path: rel, Status: status})

		return nil
	})
	if err != nil {
		return results, fmt.Errorf("install skills for %s: %w", tool.Name, err)
	}
	removed, err := removeStale(
		vfs,
		root,
		tool,
		slices.Sorted(maps.Keys(skillDirs)),
		shipped,
		check,
	)

	return append(results, removed...), err
}

// removeStale removes each file in the directory of a skill of gohai that
// this version does not have. A skill of another source in the same tool
// directory is not gohai's, and stays.
func removeStale(
	vfs avfs.VFS,
	root string,
	tool Tool,
	names []string,
	shipped map[string]bool,
	check bool,
) ([]Result, error) {
	var results []Result
	for _, name := range names {
		dir := vfs.Join(root, tool.SkillsDir, name)
		if _, err := vfs.Stat(dir); err != nil {
			// With check, the directory of a skill that is not installed
			// is not there, and has no file of an older gohai.
			continue
		}
		err := avfs.WalkDir(vfs, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
			if shipped[rel] {
				return nil
			}
			if !check {
				if err := vfs.Remove(p); err != nil {
					return err
				}
			}
			results = append(results, Result{Path: rel, Status: Removed})

			return nil
		})
		if err != nil {
			return results, fmt.Errorf("remove stale skill files: %w", err)
		}
	}

	return results, nil
}

// writeFile writes data to p, and tells what changed. With check, it
// tells what would change, and writes nothing.
func writeFile(
	vfs avfs.VFS,
	p string,
	data []byte,
	check bool,
) (Status, error) {
	old, err := vfs.ReadFile(p)
	if err == nil && bytes.Equal(old, data) {
		return Unchanged, nil
	}
	status := Updated
	if err != nil {
		status = Created
	}
	if check {
		return status, nil
	}
	if err := vfs.MkdirAll(vfs.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", vfs.Dir(p), err)
	}
	if err := vfs.WriteFile(p, data, 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", p, err)
	}

	return status, nil
}

// writeSection puts text, a section between the markers, in an
// instructions file: in place of the one between the markers, or after
// the text when there is none.
func writeSection(
	vfs avfs.VFS,
	p string,
	text string,
	check bool,
) (Status, error) {
	old, err := vfs.ReadFile(p)
	if err != nil {
		return writeFile(vfs, p, []byte(text), check)
	}
	content := string(old)
	begin := strings.Index(content, beginMarker)
	end := strings.Index(content, endMarker)
	var next string
	switch {
	case (begin >= 0) != (end >= 0) || (begin >= 0 && end < begin):
		// A second section would leave the broken one in the file, and a
		// replace from one marker could remove text that is not gohai's.
		return "", fmt.Errorf(
			"%s has one of %s and %s, or the end first: correct the markers or remove them, then install again",
			p,
			beginMarker,
			endMarker,
		)
	case begin >= 0:
		after := strings.TrimPrefix(content[end+len(endMarker):], "\n")
		next = content[:begin] + text + after
	case content == "":
		next = text
	case strings.HasSuffix(content, "\n"):
		next = content + "\n" + text
	default:
		next = content + "\n\n" + text
	}

	return writeFile(vfs, p, []byte(next), check)
}

// writePointer puts the section that imports AGENTS.md in the Pointer file
// p, unless the text of the repository in p already imports it.
func writePointer(
	vfs avfs.VFS,
	p string,
	check bool,
) (Status, error) {
	if old, err := vfs.ReadFile(p); err == nil && importsInstructions(string(old)) {
		return Unchanged, nil
	}

	return writeSection(vfs, p, pointer, check)
}

// importsInstructions tells whether content, outside the section of gohai,
// has a line that imports AGENTS.md.
func importsInstructions(
	content string,
) bool {
	if begin, end := strings.Index(content, beginMarker), strings.Index(
		content,
		endMarker,
	); begin >= 0 && end > begin {
		content = content[:begin] + content[end+len(endMarker):]
	}
	for line := range strings.Lines(content) {
		if strings.TrimSpace(line) == "@"+Instructions {
			return true
		}
	}

	return false
}
