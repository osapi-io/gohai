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

package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/internal/catalog"
)

// The markers of the table of fields in the page of each built-in
// collector. writeFields writes the table between them, from the doc tag
// of each field: the fields that gohai collector get lists.
const (
	fieldsBegin = "<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->"
	fieldsEnd   = "<!-- END fields -->"
)

// writeFields writes the table of the fields of each built-in collector
// into its page, dir/<name>.md, between the markers. A page with no
// markers is an error, so each built-in has its table.
func writeFields(
	fs avfs.VFS,
	dir string,
) error {
	specs, err := catalog.Specs()
	if err != nil {
		return err
	}
	for _, c := range specs {
		p := fs.Join(dir, c.Name+".md")
		b, err := fs.ReadFile(p)
		if err != nil {
			return fmt.Errorf("read the page of %s: %w", c.Name, err)
		}
		page := string(b)
		begin := strings.Index(page, fieldsBegin)
		end := strings.Index(page, fieldsEnd)
		if begin < 0 || end < begin {
			return fmt.Errorf("%s has no %q and %q", p, fieldsBegin, fieldsEnd)
		}
		page = page[:begin+len(fieldsBegin)] + "\n\n" + fieldsTable(c.Fields) + "\n" + page[end:]
		if err := fs.WriteFile(p, []byte(page), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", p, err)
		}
	}

	return nil
}

// markdown escapes the | of a doc, which ends a cell. A doc has no other
// Markdown: just md-fmt-check fails on a doc that mdformat changes, such
// as one with [ or *.
var markdown = strings.NewReplacer("|", `\|`)

// fieldsTable is the Markdown table of fields, as mdformat formats it.
func fieldsTable(
	fields []catalog.Field,
) string {
	rows := make([][]string, 0, len(fields)+1)
	rows = append(rows, []string{"Field", "Type", "Description"})
	for _, f := range fields {
		rows = append(rows, []string{
			"`" + f.Name + "`",
			"`" + f.Type + "`",
			markdown.Replace(f.Doc),
		})
	}
	width := make([]int, 3)
	for _, r := range rows {
		for i, c := range r {
			width[i] = max(width[i], utf8.RuneCountInString(c), 3)
		}
	}
	line := func(cells []string) string {
		var b strings.Builder
		for i, c := range cells {
			b.WriteString("| " + c + strings.Repeat(" ", width[i]-utf8.RuneCountInString(c)) + " ")
		}

		return b.String() + "|\n"
	}
	var b strings.Builder
	b.WriteString(line(rows[0]))
	sep := make([]string, 3)
	for i := range sep {
		sep[i] = strings.Repeat("-", width[i])
	}
	b.WriteString(line(sep))
	for _, r := range rows[1:] {
		b.WriteString(line(r))
	}

	return b.String()
}
