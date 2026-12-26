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
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/cmd"
	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type XbuildPublicTestSuite struct {
	suite.Suite
}

func TestXbuildPublicTestSuite(t *testing.T) {
	suite.Run(t, new(XbuildPublicTestSuite))
}

// xbuildHost gives xbuild a file system with the module of acme.raid in
// /src/raid, and a go command that answers the lines of a build in /build
// at gohai v1.21.0. It returns the restore of both.
func (s *XbuildPublicTestSuite) xbuildHost() func() {
	fs := memfs.New()
	s.Require().NoError(fs.MkdirAll("/src/raid", 0o755))
	s.Require().NoError(fs.WriteFile(
		"/src/raid/go.mod", []byte("module github.com/acme/gohai-raid\n"), 0o644,
	))
	lines := map[string]string{
		"go version": "",
		"go -C /build mod init gohai.invalid/xbuild": "",
		"go -C /build mod edit -require=github.com/acme/gohai-raid@v0.0.0 " +
			"-replace=github.com/acme/gohai-raid=/src/raid": "",
		"go -C /build get github.com/osapi-io/gohai@v1.21.0": "",
		"go -C /build mod tidy":                              "",
		"go -C /build build -o /out/gohai .":                 "",
	}
	restoreFS := cmd.SetHostFS(fs)
	restoreRunner := cmd.SetXbuildRunner(sourcetest.Commands{Out: lines}.Runner(s.T()))
	restoreVersion := cmd.SetBuildInfo("1.21.0", "", "", "", "")

	return func() {
		restoreVersion()
		restoreRunner()
		restoreFS()
	}
}

func (s *XbuildPublicTestSuite) TestXbuild() {
	tests := []executeCase{
		{
			name: "it builds the binary, and prints the steps after it",
			args: []string{
				"xbuild", "--with", "github.com/acme/gohai-raid=/src/raid",
				"-o", "/out/gohai", "--dir", "/build",
			},
			setup: s.xbuildHost,
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.Contains(out, "built /out/gohai")
				s.Contains(out, "Next:\n  /out/gohai extension list\n")
			},
		},
		{
			name:  "a --with of no form is refused, as a usage error",
			args:  []string{"xbuild", "--with", "github.com/acme/gohai-raid@"},
			setup: s.xbuildHost,
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, "want <package>, <package>@<version> or <package>=<dir>")
			},
		},
		{
			name:  "no --with is refused, as a usage error",
			args:  []string{"xbuild"},
			setup: s.xbuildHost,
			validateFunc: func(code int, _, errOut string) {
				s.Equal(2, code)
				s.Contains(errOut, `required flag(s) "with" not set`)
			},
		},
		{
			name: "a build that fails is an error",
			args: []string{
				"xbuild",
				"--with",
				"github.com/acme/none=/src/none",
				"--dir",
				"/build",
			},
			setup: s.xbuildHost,
			validateFunc: func(code int, _, errOut string) {
				s.Equal(1, code)
				s.Contains(errOut, "xbuild: ")
			},
		},
		{
			name: "with --json, it prints the binary and each --with",
			args: []string{
				"xbuild", "--with", "github.com/acme/gohai-raid=/src/raid",
				"-o", "/out/gohai", "--dir", "/build", "--json",
			},
			setup: s.xbuildHost,
			validateFunc: func(code int, out, _ string) {
				s.Zero(code)
				s.JSONEq(`{
					"output": "/out/gohai",
					"with": ["github.com/acme/gohai-raid=/src/raid"],
					"next": [
						{"step": "/out/gohai extension list"},
						{"step": "/out/gohai extension validate"}
					]
				}`, out)
			},
		},
	}

	runExecute(&s.Suite, tests)
}

func (s *XbuildPublicTestSuite) TestGohaiVersion() {
	gohaiDep := func(version string, replace *debug.Module) *debug.Module {
		return &debug.Module{Path: "github.com/osapi-io/gohai", Version: version, Replace: replace}
	}
	tests := []struct {
		name    string
		ldflags string
		info    *debug.BuildInfo
		want    string
	}{
		{
			name:    "a release has the version of goreleaser",
			ldflags: "1.21.0",
			want:    "v1.21.0",
		},
		{
			name: "go install of gohai has the version of the main module",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "v1.21.0"},
			},
			want: "v1.21.0",
		},
		{
			name: "go tool gohai in a module that replaces gohai with a directory is a development build",
			info: &debug.BuildInfo{
				Main: debug.Module{
					Path:    "github.com/osapi-io/gohai",
					Version: "v0.0.0",
					Replace: &debug.Module{Path: "../gohai", Version: "(devel)"},
				},
			},
			want: "",
		},
		{
			name: "a build from a checkout is a development build",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "github.com/osapi-io/gohai", Version: "(devel)"},
			},
			want: "",
		},
		{
			name: "a binary of gohai xbuild has the version of its gohai module",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "gohai-xbuild", Version: "(devel)"},
				Deps: []*debug.Module{
					{Path: "github.com/acme/gohai-raid", Version: "v1.2.0"},
					gohaiDep("v1.21.0", nil),
				},
			},
			want: "v1.21.0",
		},
		{
			name: "a gohai module from a directory is a development build",
			info: &debug.BuildInfo{
				Main: debug.Module{Path: "gohai-xbuild"},
				Deps: []*debug.Module{gohaiDep("v0.0.0", &debug.Module{Path: "/src/gohai"})},
			},
			want: "",
		},
		{
			name: "a program with no gohai module has no version",
			info: &debug.BuildInfo{Main: debug.Module{Path: "example.com/other"}},
			want: "",
		},
		{
			name: "no build information is a development build",
			want: "",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			defer cmd.SetBuildInfo(tt.ldflags, "", "", "", "")()
			defer cmd.SetReadBuildInfo(func() (*debug.BuildInfo, bool) {
				return tt.info, tt.info != nil
			})()
			s.Equal(tt.want, cmd.GohaiVersion())
		})
	}
}

// TestXbuildTheExample builds the example extension into a gohai binary
// with the go command, and lists and checks the extension with the binary. It needs the go command, which
// runs this test, and the network for the modules that the cache does not
// have, so -short skips it.
func (s *XbuildPublicTestSuite) TestXbuildTheExample() {
	if testing.Short() {
		s.T().Skip("builds a binary with the go command")
	}
	if _, err := exec.LookPath("go"); err != nil {
		s.T().Skip("no go command on PATH")
	}
	// GODEBUG of the test, such as fips140=only, is not for the go command.
	s.T().Setenv("GODEBUG", "")
	root, err := filepath.Abs("..")
	s.Require().NoError(err)
	bin := filepath.Join(s.T().TempDir(), "gohai")

	var out, errOut bytes.Buffer
	code := cmd.Execute(context.Background(), []string{
		"xbuild",
		"--with", "github.com/osapi-io/gohai=" + root,
		"--with", "example.com/extension/motd=" + filepath.Join(root, "examples", "extension"),
		"-o", bin,
	}, bytes.NewReader(nil), &out, &errOut)
	s.T().Log(errOut.String())
	s.Require().Zero(code)
	s.FileExists(bin)

	list, err := exec.CommandContext(
		context.Background(), bin, "extension", "list", "--json",
	).Output()
	s.Require().NoError(err)
	s.JSONEq(`{"items": [{
		"name": "example.motd",
		"kind": "collector",
		"module": "example.com/extension",
		"module_version": "(devel)"
	}]}`, string(list))

	get, err := exec.CommandContext(
		context.Background(), bin, "extension", "get", "--name", "example.motd", "--json",
	).Output()
	s.Require().NoError(err)
	var spec catalog.Spec
	s.Require().NoError(json.Unmarshal(get, &spec))
	s.Equal([]string{"platform"}, spec.Dependencies)
	// The doc of a field is a tag, so the binary has it.
	s.Equal([]catalog.Field{
		{Name: "first_line", Type: "string", Doc: "The first line of /etc/motd."},
		{Name: "platform", Type: "string", Doc: "The name of the platform, such as ubuntu."},
	}, spec.Fields)

	check, err := exec.CommandContext(context.Background(), bin, "extension", "validate").Output()
	s.Require().NoError(err)
	s.Contains(string(check), "Each extension passes each rule.")
	s.Require().NoError(os.Remove(bin))
}
