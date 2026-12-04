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
	// Instructions is the file that the tool reads in each session, where
	// gohai keeps a short section that names its skills.
	Instructions string
}

// Tools are the tools that gohai installs its skills for, by name.
var Tools = map[string]Tool{
	"claude": {Name: "claude", SkillsDir: ".claude/skills", Instructions: "CLAUDE.md"},
	"codex":  {Name: "codex", SkillsDir: ".agents/skills", Instructions: "AGENTS.md"},
}

// ToolNames are the names of Tools, sorted.
func ToolNames() []string {
	names := make([]string, 0, len(Tools))
	for n := range Tools {
		names = append(names, n)
	}
	slices.Sort(names)

	return names
}

// Status is what Install did to one file.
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

// section is the section of gohai in the instructions file of a tool.
func section(
	version string,
) string {
	return beginMarker + `
## gohai

This repository uses gohai (version ` + version + `). Use the gohai skill to read
the facts of a host, and the write-an-extension skill to write an extension.
Read the parts and the rules from the binary: ` + "`gohai collector spec get --json`" + `,
` + "`gohai extension spec get --json`" + ` and ` + "`gohai extension validate --help`" + `.
Pass ` + "`--json`" + ` to each command. ` + "`gohai skill install`" + ` writes this
section; edit outside it.
` + endMarker + "\n"
}

// Install writes each skill of src, a directory of skills, into root for
// each tool, removes the files of an older gohai that this one does not
// have, and writes the section of gohai in the instructions file of each
// tool. Run it again after an upgrade of gohai, to make the skills agree
// with the binary.
func Install(
	vfs avfs.VFS,
	root string,
	tools []Tool,
	src fs.FS,
	version string,
) ([]Result, error) {
	var results []Result
	for _, tool := range tools {
		r, err := installSkills(vfs, root, tool, src)
		results = append(results, r...)
		if err != nil {
			return results, err
		}
		status, err := writeSection(vfs, vfs.Join(root, tool.Instructions), version)
		if err != nil {
			return results, err
		}
		results = append(results, Result{Path: tool.Instructions, Status: status})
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
		status, err := writeFile(vfs, vfs.Join(root, rel), data)
		if err != nil {
			return err
		}
		results = append(results, Result{Path: rel, Status: status})

		return nil
	})
	if err != nil {
		return results, fmt.Errorf("install skills for %s: %w", tool.Name, err)
	}
	removed, err := removeStale(vfs, root, tool, slices.Sorted(maps.Keys(skillDirs)), shipped)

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
) ([]Result, error) {
	var results []Result
	for _, name := range names {
		dir := vfs.Join(root, tool.SkillsDir, name)
		err := avfs.WalkDir(vfs, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
			if shipped[rel] {
				return nil
			}
			if err := vfs.Remove(p); err != nil {
				return err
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

// writeFile writes data to p, and tells what changed.
func writeFile(
	vfs avfs.VFS,
	p string,
	data []byte,
) (Status, error) {
	old, err := vfs.ReadFile(p)
	if err == nil && bytes.Equal(old, data) {
		return Unchanged, nil
	}
	status := Updated
	if err != nil {
		status = Created
	}
	if err := vfs.MkdirAll(vfs.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", vfs.Dir(p), err)
	}
	if err := vfs.WriteFile(p, data, 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", p, err)
	}

	return status, nil
}

// writeSection puts the section of gohai in an instructions file: in place
// of the one between the markers, or after the text when there is none.
func writeSection(
	vfs avfs.VFS,
	p string,
	version string,
) (Status, error) {
	text := section(version)
	old, err := vfs.ReadFile(p)
	if err != nil {
		return writeFile(vfs, p, []byte(text))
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

	return writeFile(vfs, p, []byte(next))
}
