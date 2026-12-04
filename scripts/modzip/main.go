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

//go:build ignore

// Command modzip fails when a file that git tracks cannot go in the zip of
// the module, as the Go module proxy makes it. The proxy refuses the whole
// version for one bad path, such as a testdata name with ":", and nothing
// in go test or go build sees it. Run it from the root of the repository:
//
//	go run scripts/modzip/main.go
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"

	"golang.org/x/mod/zip"
)

// file is a file that git tracks, as zip.CheckFiles reads it.
type file string

func (f file) Path() string                 { return string(f) }
func (f file) Lstat() (os.FileInfo, error)  { return os.Lstat(string(f)) }
func (f file) Open() (io.ReadCloser, error) { return os.Open(string(f)) }

func main() {
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "modzip: git ls-files:", err)
		os.Exit(1)
	}
	var files []zip.File
	for _, name := range bytes.Split(out, []byte{0}) {
		if len(name) == 0 {
			continue
		}
		if _, err := os.Lstat(string(name)); err != nil {
			// A file that the work tree deleted is not in the next commit.
			continue
		}
		files = append(files, file(name))
	}
	checked, err := zip.CheckFiles(files)
	if err == nil {
		fmt.Printf("modzip: %d files go in the module zip\n", len(checked.Valid))
		return
	}
	for _, f := range checked.Invalid {
		fmt.Fprintf(os.Stderr, "%s: %v\n", f.Path, f.Err)
	}
	if checked.SizeError != nil {
		fmt.Fprintln(os.Stderr, checked.SizeError)
	}
	fmt.Fprintf(
		os.Stderr,
		"modzip: %d files cannot go in the module zip, so the module proxy refuses the version\n",
		len(checked.Invalid),
	)
	os.Exit(1)
}
