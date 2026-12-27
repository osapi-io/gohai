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

package gohai

import (
	"reflect"
	"runtime/debug"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/internal/buildinfo"
)

// kindCollector is the kind of each extension of gohai: a collector. osapi
// lists its own kinds, such as a behavior, with the same shape.
const kindCollector = "collector"

// Build is the _gohai of Facts: the gohai that collected them, and each
// extension that it had. A reader of stored facts reads which schemas the
// facts need from it: the schema of that version of gohai, and the
// <vendor>.<name>.schema.json of each extension, at its module version.
type Build struct {
	// Version is the version of gohai that collected the facts, as Version
	// gives it.
	Version string `json:"version" jsonschema_description:"The version of gohai that collected the facts, as gohai version prints it. devel is a development build."`
	// Extensions are the extensions of the Gohai that collected the facts,
	// in the order of gohai extension list. It is empty, not nil, for a
	// Gohai with no extension.
	Extensions []ExtensionModule `json:"extensions" jsonschema_description:"Each extension of the gohai that collected the facts, as gohai extension list --json lists it. An extension fact needs the <name>.schema.json of its module version."`
}

// ExtensionModule is an extension, its kind, and the module and the module
// version of its package: an item of gohai extension list, of the
// extensions of gohai version, and of the extensions of Build.
type ExtensionModule struct {
	Name          string `json:"name"           jsonschema_description:"The name of the extension, <vendor>.<name>, which is also its key in the facts."`
	Kind          string `json:"kind"           jsonschema_description:"The kind of the extension: collector."`
	Module        string `json:"module"         jsonschema_description:"The Go module of the package of the extension. It is empty when the build information has no module for the package."`
	ModuleVersion string `json:"module_version" jsonschema_description:"The version of the module. (devel) is a module that a replace directive points to a directory."`
}

// Version is the version of gohai in this program, which gohai version
// prints and the _gohai of Facts has. A release of the gohai binary has the
// version that goreleaser links in. Each other build has the version of the
// module github.com/osapi-io/gohai in the build information of the program:
// the main module of a gohai that go install built, or a dependency of a
// program that imports gohai, such as osapi or a binary of gohai xbuild. It
// is devel when the build information has no version of the module, such
// as for go run in a checkout, or a gohai that a replace directive points
// to a directory.
func Version() string {
	if buildinfo.Version != "" {
		return buildinfo.Version
	}
	info, _ := buildinfo.Read()
	_, version := moduleOf(info, reflect.TypeFor[Facts]().PkgPath())
	if version == "" || version == "(devel)" {
		return "devel"
	}

	return version
}

// ExtensionModules are the items of exts, with the module of the package of
// each, from the build information of the program.
func ExtensionModules(
	exts []collector.Extension,
) []ExtensionModule {
	info, _ := buildinfo.Read()
	out := make([]ExtensionModule, 0, len(exts))
	for _, e := range exts {
		module, version := moduleOf(info, e.FactType().PkgPath())
		out = append(out, ExtensionModule{
			Name:          e.Name(),
			Kind:          kindCollector,
			Module:        module,
			ModuleVersion: version,
		})
	}

	return out
}

// moduleOf is the module of the build info that has pkg, the one with the
// longest path, and its version. A module that a replace directive points
// to a directory has the version (devel), as go version -m prints it. It
// is "" and "" when no module has pkg, or there is no build info.
func moduleOf(
	info *debug.BuildInfo,
	pkg string,
) (string, string) {
	if info == nil {
		return "", ""
	}
	var best *debug.Module
	for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
		if m.Path == "" || (pkg != m.Path && !strings.HasPrefix(pkg, m.Path+"/")) {
			continue
		}
		if best == nil || len(m.Path) > len(best.Path) {
			best = m
		}
	}
	if best == nil {
		return "", ""
	}
	version := best.Version
	if best.Replace != nil {
		version = best.Replace.Version
	}
	if version == "" {
		version = "(devel)"
	}

	return best.Path, version
}
