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

// Package skills holds the agent skills that the gohai binary has, and
// writes them into a repository for an agent tool, for gohai skill. Each
// skill sends the agent to the commands of the binary, so what an agent
// reads agrees with the gohai that it runs. It is not part of the SDK.
package skills

import (
	"embed"
	"io/fs"
)

// resources are the skills: one directory for each, with its SKILL.md and
// its other files.
//
//go:embed resources
var resources embed.FS

// Embedded returns the skills of the binary, one directory for each skill.
func Embedded() fs.FS {
	// resources is a directory of the embed, so Sub cannot fail.
	sub, _ := fs.Sub(resources, "resources") //nolint:errcheck

	return sub
}
