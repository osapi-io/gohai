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

package cli

import (
	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai"
)

// WriteProblems is writeProblems, for a list of problems: the built-in
// collectors break no rule, so the CLI never reaches one.
var WriteProblems = writeProblems

// SetBuildInfo sets the build's ldflags variables, and returns a func that
// puts them back.
func SetBuildInfo(
	v string,
	c string,
	tree string,
	d string,
	by string,
) func() {
	old := []string{version, commit, treestate, date, builtBy}
	version, commit, treestate, date, builtBy = v, c, tree, d, by

	return func() {
		version, commit, treestate, date, builtBy = old[0], old[1], old[2], old[3], old[4]
	}
}

// SetNewRegistryFn replaces how the collect command builds the registry, and
// returns a func that puts it back.
func SetNewRegistryFn(
	fn func() (gohai.Registry, error),
) func() {
	old := newRegistryFn
	newRegistryFn = func(...gohai.Option) (gohai.Registry, error) { return fn() }

	return func() { newRegistryFn = old }
}

// SetCollectorsFn replaces how the collector commands get the list of
// collectors, and returns a func that puts it back.
func SetCollectorsFn(
	fn func() ([]gohai.CollectorSpec, error),
) func() {
	old := collectorsFn
	collectorsFn = func(...gohai.Option) ([]gohai.CollectorSpec, error) { return fn() }

	return func() { collectorsFn = old }
}

// NewSchemaError is the error of validate for a document that breaks the
// schema, with err as its details.
func NewSchemaError(
	err error,
) error {
	return schemaError{err: err}
}

// ColorFor is colorFor, whose rules for NO_COLOR and TERM are its own
// contract.
var ColorFor = colorFor

// Terminal is terminal, which tells a terminal file from any other writer.
var Terminal = terminal

// SetHostFS replaces the file system that validate reads, and returns the
// function that restores it.
func SetHostFS(
	fs avfs.VFS,
) func() {
	old := hostFS
	hostFS = fs

	return func() { hostFS = old }
}

// SetSchemaFn replaces how the schema and validate commands build the
// schema, and returns a func that puts it back.
func SetSchemaFn(
	fn func(...gohai.Option) ([]byte, error),
) func() {
	old := schemaFn
	schemaFn = fn

	return func() { schemaFn = old }
}
