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

package cmd

import (
	"io/fs"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// WriteProblems is writeProblems, for a list of problems: the built-in
// collectors break no rule, so the CLI never reaches one.
var WriteProblems = writeProblems

// SetBuildInfo makes the build have the version v and the ldflags
// variables, and returns a func that puts them back.
func SetBuildInfo(
	v string,
	c string,
	tree string,
	d string,
	by string,
) func() {
	oldVersion := versionFn
	old := []string{commit, treestate, date, builtBy}
	versionFn = func() string { return v }
	commit, treestate, date, builtBy = c, tree, d, by

	return func() {
		versionFn = oldVersion
		commit, treestate, date, builtBy = old[0], old[1], old[2], old[3]
	}
}

// SetCollectorsFn replaces how the collector commands get the list of
// collectors, and returns a func that puts it back.
func SetCollectorsFn(
	fn func() ([]catalog.Spec, error),
) func() {
	old := collectorsFn
	collectorsFn = fn

	return func() { collectorsFn = old }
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

// SetXbuildRunner replaces the runner of the go command of gohai xbuild,
// and returns a func that puts it back.
func SetXbuildRunner(
	r source.Runner,
) func() {
	old := xbuildRunner
	xbuildRunner = r

	return func() { xbuildRunner = old }
}

// SetExtensionModulesFn replaces how the extension commands and version get
// the module of each extension, and returns a func that puts it back.
func SetExtensionModulesFn(
	fn func([]collector.Extension) []gohai.ExtensionModule,
) func() {
	old := extensionModulesFn
	extensionModulesFn = fn

	return func() { extensionModulesFn = old }
}

// GohaiVersion exposes gohaiVersion, whose sources of the version are its
// own contract.
var GohaiVersion = gohaiVersion

// SetExtensionsFn replaces how the extension commands, and validate, get
// the extensions of the binary, and returns a func that puts it back.
func SetExtensionsFn(
	fn func() []collector.Extension,
) func() {
	old := extensionsFn
	extensionsFn = fn

	return func() { extensionsFn = old }
}

// SetGoVersion replaces the version of Go that create writes in go.mod, and
// returns a func that puts it back.
func SetGoVersion(
	fn func() string,
) func() {
	old := goVersion
	goVersion = fn

	return func() { goVersion = old }
}

// SetGohaiVersionFn replaces how xbuild and create find the version of gohai,
// and returns a func that puts it back.
func SetGohaiVersionFn(
	fn func() string,
) func() {
	old := gohaiVersionFn
	gohaiVersionFn = fn

	return func() { gohaiVersionFn = old }
}

// SetExtensionSpecsFn replaces how the extension commands describe the
// extensions, and returns a func that puts it back.
func SetExtensionSpecsFn(
	fn func([]collector.Extension) ([]catalog.Spec, error),
) func() {
	old := extensionSpecsFn
	extensionSpecsFn = fn

	return func() { extensionSpecsFn = old }
}

// SetSkillsFS replaces the skills of the binary, and returns a func that
// puts them back.
func SetSkillsFS(
	fn func() fs.FS,
) func() {
	old := skillsFS
	skillsFS = fn

	return func() { skillsFS = old }
}

// WriteFlagTable is writeFlagTable, for a flag that no command of gohai has,
// such as a hidden one.
var WriteFlagTable = writeFlagTable
