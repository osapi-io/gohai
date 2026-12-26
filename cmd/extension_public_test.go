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

package cmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"runtime/debug"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/spec"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

type ExtensionPublicTestSuite struct {
	suite.Suite
}

func TestExtensionPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ExtensionPublicTestSuite))
}

// raidFact is the fact of the test extension.
type raidFact struct {
	Disks int `json:"disks" doc:"The number of disks."`
}

// levelFact is a fact of another shape, for a schema file that is stale.
type levelFact struct {
	Level string `json:"level" doc:"The RAID level."`
}

// raidExt is an extension that keeps each rule.
var raidExt = collector.New(
	"acme.raid",
	collector.CategoryHardware,
	func(context.Context, source.Sources, collector.PriorResults) (*raidFact, error) {
		return &raidFact{Disks: 2}, nil
	},
	collector.Unprivileged(),
)

// badExt is an extension that breaks the name rule.
var badExt = collector.New(
	"Raid",
	collector.CategoryHardware,
	func(context.Context, source.Sources, collector.PriorResults) (*raidFact, error) {
		return nil, nil
	},
	collector.Unprivileged(),
)

// gohaiAt is build information of a program whose dependency gohai, the
// module of the package of raidExt, is at version, with replace.
func gohaiAt(
	version string,
	replace *debug.Module,
) (*debug.BuildInfo, bool) {
	return &debug.BuildInfo{
		Main: debug.Module{Path: "example.com/program"},
		Deps: []*debug.Module{
			{Path: "github.com/osapi-io/gohai", Version: version, Replace: replace},
		},
	}, true
}

// buildInfo makes the binary have info, and returns the restore.
func buildInfo(
	info *debug.BuildInfo,
	ok bool,
) func() func() {
	return func() func() {
		return cmd.SetReadBuildInfo(func() (*debug.BuildInfo, bool) { return info, ok })
	}
}

// with makes the binary have exts, and returns the restore.
func with(
	exts ...collector.Extension,
) func() func() {
	return func() func() {
		return cmd.SetExtensionsFn(func() []collector.Extension { return exts })
	}
}

// schemaFS is a file system with the schema of raidExt in /schemas, a
// schema of another fact as /stale/acme.raid.schema.json, a file that is not
// a schema as /broken/acme.raid.schema.json, and the schema of an extension
// that the binary does not have in /other. It returns the restore.
func (s *ExtensionPublicTestSuite) schemaFS() func() {
	fs := memfs.New()
	_, err := validate.WriteExtensionSchema(mkdir(s, fs, "/schemas"), "/schemas", raidExt)
	s.Require().NoError(err)
	stale := collector.New(
		"acme.raid",
		collector.CategoryHardware,
		func(context.Context, source.Sources, collector.PriorResults) (*levelFact, error) {
			return nil, nil
		},
		collector.Unprivileged(),
	)
	_, err = validate.WriteExtensionSchema(mkdir(s, fs, "/stale"), "/stale", stale)
	s.Require().NoError(err)
	s.Require().
		NoError(mkdir(s, fs, "/broken").WriteFile("/broken/acme.raid.schema.json", []byte("{"), 0o644))
	other := collector.New(
		"acme.tape",
		collector.CategoryHardware,
		func(context.Context, source.Sources, collector.PriorResults) (*raidFact, error) {
			return nil, nil
		},
		collector.Unprivileged(),
	)
	_, err = validate.WriteExtensionSchema(mkdir(s, fs, "/other"), "/other", other)
	s.Require().NoError(err)

	return cmd.SetHostFS(fs)
}

// mkdir makes dir in fs, and returns fs.
func mkdir(
	s *ExtensionPublicTestSuite,
	fs avfs.VFS,
	dir string,
) avfs.VFS {
	s.Require().NoError(fs.MkdirAll(dir, 0o755))

	return fs
}

// both runs each setup, and returns a restore of both.
func both(
	a func() func(),
	b func() func(),
) func() func() {
	return func() func() {
		ra, rb := a(), b()

		return func() {
			rb()
			ra()
		}
	}
}

func (s *ExtensionPublicTestSuite) TestList() {
	tests := []executeCase{
		{
			name:  "a binary with no extension says how to build one",
			args:  []string{"extension", "list"},
			setup: with(),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "This binary has no extension. gohai xbuild --with <package>")
				s.Contains(out, "gohai extension spec get")
			},
		},
		{
			name:  "a binary with no extension is an empty JSON list",
			args:  []string{"extension", "list", "--json"},
			setup: with(),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.JSONEq(`{"items": []}`, out)
			},
		},
		{
			name:  "each extension of the binary is a row, with its module and version",
			args:  []string{"extension", "list"},
			setup: both(with(raidExt), buildInfo(gohaiAt("v1.27.0", nil))),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "NAME       KIND       MODULE                     MODULE VERSION")
				s.Contains(out, "acme.raid  collector  github.com/osapi-io/gohai  v1.27.0")
			},
		},
		{
			name:  "list --json has the name, kind, module and module version of each",
			args:  []string{"extension", "list", "--json"},
			setup: both(with(raidExt), buildInfo(gohaiAt("v1.27.0", nil))),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.JSONEq(`{"items": [{
					"name": "acme.raid",
					"kind": "collector",
					"module": "github.com/osapi-io/gohai",
					"module_version": "v1.27.0"
				}]}`, out)
			},
		},
		{
			name: "a module of a directory has the version (devel)",
			args: []string{"extension", "list", "--json"},
			setup: both(with(raidExt), buildInfo(gohaiAt("v0.0.0", &debug.Module{
				Path: "/src/gohai",
			}))),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, `"module_version": "(devel)"`)
			},
		},
		{
			name: "a module that a replace gives a version has that version",
			args: []string{"extension", "list", "--json"},
			setup: both(with(raidExt), buildInfo(gohaiAt("v1.27.0", &debug.Module{
				Path: "github.com/fork/gohai", Version: "v1.27.1",
			}))),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, `"module_version": "v1.27.1"`)
			},
		},
		{
			name: "the module of the package is the main module when it has the package",
			args: []string{"extension", "list", "--json"},
			setup: both(with(raidExt), buildInfo(&debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "(devel)"},
				Deps: []*debug.Module{{Path: "github.com/osapi-io", Version: "v9.9.9"}},
			}, true)),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, `"module": "github.com/osapi-io/gohai"`)
				s.Contains(out, `"module_version": "(devel)"`)
			},
		},
		{
			name: "the module of the package is the longest that has it, also after a shorter one",
			args: []string{"extension", "list", "--json"},
			setup: both(with(raidExt), buildInfo(&debug.BuildInfo{
				Main: debug.Module{Path: "example.com/program"},
				Deps: []*debug.Module{
					{Path: "github.com/osapi-io", Version: "v9.9.9"},
					{Path: "github.com/osapi-io/gohai", Version: "v1.27.0"},
				},
			}, true)),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, `"module": "github.com/osapi-io/gohai"`)
				s.Contains(out, `"module_version": "v1.27.0"`)
			},
		},
		{
			name:  "with no build information, the module is none",
			args:  []string{"extension", "list"},
			setup: both(with(raidExt), buildInfo(nil, false)),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "acme.raid  collector  none    none")
			},
		},
		{
			name: "a package that no module has has no module",
			args: []string{"extension", "list", "--json"},
			setup: both(with(raidExt), buildInfo(&debug.BuildInfo{
				Main: debug.Module{Path: "example.com/other"},
			}, true)),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, `"module": ""`)
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *ExtensionPublicTestSuite) TestGet() {
	tests := []executeCase{
		{
			name:  "get shows the extension, its fields and its reads",
			args:  []string{"extension", "get", "--name", "acme.raid"},
			setup: with(raidExt),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Collector:    acme.raid")
				s.Contains(out, "collector.Of[cmd_test.raidFact].NewWith(src)")
				s.Contains(out, "disks  int  The number of disks.")
			},
		},
		{
			name:  "get --json is the spec",
			args:  []string{"extension", "get", "--name", "acme.raid", "--json"},
			setup: with(raidExt),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				var spec catalog.Spec
				s.Require().NoError(json.Unmarshal([]byte(out), &spec))
				s.Equal("acme.raid", spec.Name)
				s.Equal(
					[]catalog.Field{{Name: "disks", Type: "int", Doc: "The number of disks."}},
					spec.Fields,
				)
			},
		},
		{
			name:  "get with no --name is a usage error",
			args:  []string{"extension", "get"},
			setup: with(raidExt),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `required flag(s) "name" not set`)
			},
		},
		{
			name:  "get of an extension the binary does not have says where the names are",
			args:  []string{"extension", "get", "--name", "acme.tape"},
			setup: with(raidExt),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(
					errOut,
					`no extension named "acme.tape": gohai extension list shows them`,
				)
			},
		},
		{
			name: "get fails when the extensions cannot be described",
			args: []string{"extension", "get", "--name", "acme.raid"},
			setup: func() func() {
				return cmd.SetExtensionSpecsFn(func([]collector.Extension) ([]catalog.Spec, error) {
					return nil, errors.New("the empty host cannot be made")
				})
			},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "get the extension: the empty host cannot be made")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *ExtensionPublicTestSuite) TestSpecGet() {
	tests := []executeCase{
		{
			name: "spec get prints each part of an extension",
			args: []string{"extension", "spec", "get"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Register it and read its fact\n")
				s.Contains(out, "  gohai.Register(ext)\n")
				s.Contains(out, "gohai xbuild --with")
			},
		},
		{
			name: "spec get --json",
			args: []string{"extension", "spec", "get", "--json"},
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				var doc struct {
					Kinds []spec.Section `json:"kinds"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Equal(spec.ExtensionSpec().Sections(), doc.Kinds)
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *ExtensionPublicTestSuite) TestValidate() {
	tests := []executeCase{
		{
			name:  "a binary with no extension and no --schema says how to build one",
			args:  []string{"extension", "validate"},
			setup: with(),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "This binary has no extension.")
			},
		},
		{
			name:  "a binary with no extension is valid in JSON",
			args:  []string{"extension", "validate", "--json"},
			setup: with(),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.JSONEq(`{"extensions": 0, "valid": true}`, out)
			},
		},
		{
			name:  "an extension that keeps each rule passes",
			args:  []string{"extension", "validate"},
			setup: with(raidExt),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Each extension passes each rule.")
			},
		},
		{
			name:  "an extension that breaks a rule prints the fix, and exits 1",
			args:  []string{"extension", "validate"},
			setup: with(badExt),
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				s.Contains(
					out,
					`Raid [name]: the name "Raid" is not <vendor>.<name> in lower case. Fix:`,
				)
			},
		},
		{
			name:  "the problems in JSON",
			args:  []string{"extension", "validate", "--json"},
			setup: with(badExt),
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				var doc struct {
					Extensions int                     `json:"extensions"`
					Valid      bool                    `json:"valid"`
					Problems   []extensiontest.Problem `json:"problems"`
					Fixes      map[string]string       `json:"fixes"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Equal(1, doc.Extensions)
				s.False(doc.Valid)
				s.Require().Len(doc.Problems, 1)
				s.Equal(extensiontest.RuleName, doc.Problems[0].Rule)
				s.Equal(doc.Problems[0].Fix, doc.Fixes[extensiontest.RuleName])
			},
		},
		{
			name:  "the schema file of an extension of the binary passes",
			args:  []string{"extension", "validate", "--schema", "/schemas", "--schema", "/other"},
			setup: both(with(raidExt), s.schemaFS),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Each extension passes each rule.")
			},
		},
		{
			name:  "--schema takes a list of paths, as two --schema do",
			args:  []string{"extension", "validate", "--schema", "/schemas,/other"},
			setup: both(with(raidExt), s.schemaFS),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "Each extension passes each rule.")
			},
		},
		{
			name:  "a schema file that is not the schema of the extension of the binary is a problem",
			args:  []string{"extension", "validate", "--schema", "/stale"},
			setup: both(with(raidExt), s.schemaFS),
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				s.Contains(
					out,
					"acme.raid [schema]: the schema file is not the schema of the extension acme.raid",
				)
			},
		},
		{
			name:  "a schema file that is not a JSON Schema is a problem, also with no extension",
			args:  []string{"extension", "validate", "--schema", "/broken"},
			setup: both(with(), s.schemaFS),
			validateFunc: func(code int, out, _ string) {
				s.Equal(1, code)
				s.Contains(out, "acme.raid [schema]: extension schema acme.raid: unmarshal schema")
			},
		},
		{
			name:  "a --schema that cannot be read is an error",
			args:  []string{"extension", "validate", "--schema", "/missing"},
			setup: both(with(raidExt), s.schemaFS),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "extension schemas")
			},
		},
		{
			name:  "validate fails when its output fails",
			args:  []string{"extension", "validate", "--json"},
			setup: with(raidExt),
			out:   failWriter{},
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "broken pipe")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *ExtensionPublicTestSuite) TestCreate() {
	var fs avfs.VFS
	host := func(files map[string]string) func() func() {
		return func() func() {
			fs = memfs.New()
			for p, body := range files {
				s.Require().NoError(fs.MkdirAll(fs.Dir(p), 0o755))
				s.Require().NoError(fs.WriteFile(p, []byte(body), 0o644))
			}

			return cmd.SetHostFS(fs)
		}
	}
	version := func(v string) func() func() {
		return func() func() {
			return cmd.SetGohaiVersionFn(func() string { return v })
		}
	}
	// goIn is a go command that answers the steps of create in dir, and fails
	// the one of fail.
	goIn := func(dir string, fail string) func() func() {
		return func() func() {
			out := map[string]string{}
			errs := map[string]error{}
			for _, step := range []string{
				"mod tidy",
				"tool gohai skill install --tool claude --tool codex",
			} {
				line := "go -C " + dir + " " + step
				if step == fail {
					errs[line] = errors.New("no network")

					continue
				}
				out[line] = ""
			}

			return cmd.SetXbuildRunner(sourcetest.Commands{Out: out, Err: errs}.Runner(s.T()))
		}
	}
	read := func(path string) string {
		b, err := fs.ReadFile(path)
		s.Require().NoError(err)

		return string(b)
	}
	tests := []executeCase{
		{
			name:  "create writes the module, runs tidy and skill install, and says what to run next",
			args:  []string{"extension", "create", "--name", "acme.raid", "--dir", "/ext"},
			setup: both(both(host(nil), version("v1.21.0")), goIn("/ext", "")),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "created /ext/go.mod (author)")
				s.Contains(out, "created /ext/raid.go (author)")
				s.Contains(out, "created /ext/AGENTS.md (seeded)")
				s.Contains(out, "ran go mod tidy")
				s.Contains(out, "ran go tool gohai skill install --tool claude --tool codex")
				s.Contains(
					out,
					"go tool gohai xbuild --with example.com/acme/gohai-raid=. -o bin/gohai",
				)
				s.Contains(read("/ext/go.mod"), "module example.com/acme/gohai-raid\n")
				s.Contains(read("/ext/go.mod"), "require github.com/osapi-io/gohai v1.21.0\n")
				s.Contains(read("/ext/go.mod"), "tool github.com/osapi-io/gohai\n")
			},
		},
		{
			name: "create into a repository keeps its seeded files, and refuses no file of its own",
			args: []string{"extension", "create", "--name", "acme.raid", "--dir", "/repo"},
			setup: both(both(host(map[string]string{
				"/repo/AGENTS.md": "# Our rules\n",
				"/repo/README.md": "# Our module\n",
			}), version("v1.21.0")), goIn("/repo", "")),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "kept /repo/AGENTS.md (seeded)")
				s.Contains(out, "kept /repo/README.md (seeded)")
				s.Contains(out, "created /repo/.golangci.yml (seeded)")
				s.Equal("# Our rules\n", read("/repo/AGENTS.md"))
			},
		},
		{
			name: "create names the directory and the module from the name, and takes a checkout of gohai",
			args: []string{
				"extension",
				"create",
				"--name",
				"acme.raid",
				"--gohai-path",
				"/src/gohai",
			},
			setup: both(both(both(host(nil), version("")), func() func() {
				return cmd.SetGoVersion(func() string { return "devel go1.28-abc" })
			}), goIn("acme-raid", "")),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(
					out,
					"go tool gohai xbuild --with github.com/osapi-io/gohai=/src/gohai "+
						"--with example.com/acme/gohai-raid=. -o bin/gohai",
				)
				s.Equal(
					"module example.com/acme/gohai-raid\n\n"+
						"require github.com/osapi-io/gohai v0.0.0\n\n"+
						"replace github.com/osapi-io/gohai => /src/gohai\n\n"+
						"tool github.com/osapi-io/gohai\n",
					read("acme-raid/go.mod"),
				)
			},
		},
		{
			name: "create takes a module and a version of gohai",
			args: []string{
				"extension", "create", "--name", "acme.raid", "--dir", "/ext",
				"--module", "github.com/acme/gohai-raid", "--gohai-version", "v1.30.0",
			},
			setup: both(both(host(nil), version("")), goIn("/ext", "")),
			validateFunc: func(code int, _, _ string) {
				s.Zero(code)
				s.Contains(read("/ext/go.mod"), "module github.com/acme/gohai-raid\n")
				s.Contains(read("/ext/go.mod"), "require github.com/osapi-io/gohai v1.30.0\n")
			},
		},
		{
			name:  "a go command that fails says that the files are written, and what to run again",
			args:  []string{"extension", "create", "--name", "acme.raid", "--dir", "/ext"},
			setup: both(both(host(nil), version("v1.21.0")), goIn("/ext", "mod tidy")),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(
					errOut,
					"create wrote the files, but go mod tidy failed: in /ext, run go mod tidy, "+
						"then go tool gohai skill install --tool claude --tool codex",
				)
				s.Contains(errOut, "no network")
				s.Contains(read("/ext/raid.go"), "package raid")
			},
		},
		{
			name: "create into a module that has a go.mod is refused",
			args: []string{"extension", "create", "--name", "acme.raid", "--dir", "/ext"},
			setup: both(
				host(map[string]string{"/ext/go.mod": "module mine\n"}),
				version("v1.21.0"),
			),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "/ext/go.mod is there")
			},
		},
		{
			name:  "create from a development build with no version says what to give, as a usage error",
			args:  []string{"extension", "create", "--name", "acme.raid", "--dir", "/ext"},
			setup: both(host(nil), version("")),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, "create: this gohai is a development build")
			},
		},
		{
			name:  "create of a name that is not <vendor>.<name> is refused, as a usage error",
			args:  []string{"extension", "create", "--name", "raid", "--dir", "/ext"},
			setup: both(host(nil), version("v1.21.0")),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `the name "raid" is not <vendor>.<name>`)
			},
		},
		{
			name:  "create needs --name, as a usage error",
			args:  []string{"extension", "create"},
			setup: host(nil),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `required flag(s) "name" not set`)
			},
		},
		{
			name:  "create takes no name as a word",
			args:  []string{"extension", "create", "acme.raid"},
			setup: host(nil),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `unknown command "acme.raid"`)
			},
		},
		{
			name: "create --json prints the name, the directory, each file and the steps after it",
			args: []string{
				"extension",
				"create",
				"--name",
				"acme.raid",
				"--dir",
				"/ext",
				"--json",
			},
			setup: both(both(host(nil), version("v1.21.0")), goIn("/ext", "")),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				var doc struct {
					Name  string `json:"name"`
					Dir   string `json:"dir"`
					Files []struct {
						Path   string `json:"path"`
						Owner  string `json:"owner"`
						Status string `json:"status"`
					} `json:"files"`
					Next []struct {
						Step string `json:"step"`
					} `json:"next"`
				}
				s.Require().NoError(json.Unmarshal([]byte(out), &doc))
				s.Equal("acme.raid", doc.Name)
				s.Equal("/ext", doc.Dir)
				s.Contains(doc.Files, struct {
					Path   string `json:"path"`
					Owner  string `json:"owner"`
					Status string `json:"status"`
				}{Path: "/ext/go.mod", Owner: "author", Status: "created"})
				s.Require().Len(doc.Next, 2)
				s.Equal("cd /ext && go test ./...", doc.Next[0].Step)
				s.NotContains(out, "ran go")
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *ExtensionPublicTestSuite) TestValidateFacts() {
	base := `"collect_time": "2026-01-01T00:00:00Z", "collect_duration_ns": 1, `
	facts := func(v string) func() func() {
		return func() func() {
			fs := memfs.New()
			s.Require().NoError(fs.WriteFile("/facts.json", []byte("{"+base+v+"}"), 0o644))

			return cmd.SetHostFS(fs)
		}
	}
	tests := []executeCase{
		{
			name:  "the fact of an extension of the binary passes its schema",
			args:  []string{"validate", "--file", "/facts.json"},
			setup: both(with(raidExt), facts(`"acme.raid": {"disks": 2}`)),
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "schema valid")
			},
		},
		{
			name:  "the fact of an extension of the binary that breaks its schema fails",
			args:  []string{"validate", "--file", "/facts.json"},
			setup: both(with(raidExt), facts(`"acme.raid": {"disks": "two"}`)),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "acme.raid")
			},
		},
		{
			name:  "with an extension in the binary, an extension fact with no schema fails",
			args:  []string{"validate", "--file", "/facts.json"},
			setup: both(with(raidExt), facts(`"acme.tape": {"tapes": 1}`)),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "acme.tape: no extension schema")
			},
		},
		{
			name:  "an extension of the binary with no schema is an error",
			args:  []string{"validate", "--file", "/facts.json"},
			setup: both(with(badExt), facts(`"acme.raid": {}`)),
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "the schema of the extensions of this binary")
			},
		},
	}

	runExecute(&s.Suite, tests)
}
