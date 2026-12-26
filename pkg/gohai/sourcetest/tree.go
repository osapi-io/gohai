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

package sourcetest

import (
	"maps"
	"net/http"
	"slices"
	"strings"
)

// Tree is a transport that answers a metadata service that lists its paths
// as a tree, as EC2's does: each URL of leaves with 200 and its body, and
// each directory above a leaf, a URL that ends in "/", with the name of each
// entry in it on a line, a directory with "/" at its end. A directory that
// leaves gives keeps its body. Any other URL answers 404. A cloud collector
// that walks the tree reads it as source.Sources.HTTP.
func Tree(
	leaves map[string]string,
) http.RoundTripper {
	entries := map[string]map[string]bool{}
	for u := range leaves {
		root := strings.Index(u, "://") + len("://")
		root += strings.Index(u[root:], "/")
		for i := strings.LastIndex(u, "/"); i >= root; i = strings.LastIndex(u[:i], "/") {
			name := u[i+1:]
			if j := strings.Index(name, "/"); j >= 0 {
				name = name[:j+1]
			}
			if name == "" {
				continue
			}
			dir := u[:i+1]
			if entries[dir] == nil {
				entries[dir] = map[string]bool{}
			}
			entries[dir][name] = true
		}
	}
	bodies := maps.Clone(leaves)
	for dir, names := range entries {
		if _, ok := bodies[dir]; !ok {
			bodies[dir] = strings.Join(slices.Sorted(maps.Keys(names)), "\n")
		}
	}

	return metadata(bodies)
}
