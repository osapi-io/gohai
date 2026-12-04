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

package extensiontest_test

import (
	"path/filepath"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
)

type SourcePublicTestSuite struct {
	suite.Suite
}

func TestSourcePublicTestSuite(t *testing.T) {
	suite.Run(t, new(SourcePublicTestSuite))
}

// goMod is the go.mod of each module of a row.
const goMod = "module example.com/m\n\ngo 1.27\n"

func (s *SourcePublicTestSuite) TestSourceProblems() {
	// found is each problem as its place, rule and message.
	found := func(ps []extensiontest.Problem) []string {
		out := make([]string, 0, len(ps))
		for _, p := range ps {
			s.NotEmpty(p.Fix)
			out = append(out, p.Position+" "+p.Rule+": "+p.Message)
		}

		return out
	}
	tests := []struct {
		name         string
		files        map[string]string
		dir          string
		validateFunc func([]extensiontest.Problem, error)
	}{
		{
			name: "code that reads the host through src has no problem",
			files: map[string]string{"raid.go": `package raid

import (
	"os"
	"strings"
)

type clock struct{ Now func() int }

// shadow has a parameter called time, which is not the package time.
func shadow(time clock) int { return time.Now() }

func f() string {
	_ = os.Getenv("HOME")
	_ = Mustard()
	_ = shadow(clock{})
	var e error
	_ = e.Error
	var g interface{ Get() }
	_ = g.Get

	return strings.ToUpper("a")
}

func Mustard() int { return Must() }

func Must() int { return 0 }
`},
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Empty(ps)
			},
		},
		{
			name: "a panic and each helper that panics are problems",
			files: map[string]string{"raid.go": `package raid

import (
	"regexp"
	tt "text/template"
)

func f() {
	panic("no")
}

var (
	r = regexp.MustCompile("a")
	t = tt.Must(tt.New("a").Parse(""))
	n = MustParse("a")
)

func MustParse(string) int { return 0 }
`},
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Equal([]string{
					"raid.go:9:2 panic: it calls panic.",
					"raid.go:13:6 panic: it calls regexp.MustCompile, a helper that panics.",
					"raid.go:14:6 panic: it calls template.Must, a helper that panics.",
					"raid.go:15:6 panic: it calls MustParse, a helper that panics.",
				}, found(ps))
			},
		},
		{
			name: "each read of the host around src is a problem, by what the name is",
			files: map[string]string{"raid.go": `package raid

import (
	"io/ioutil"
	"net"
	"net/http"
	goos "os"
	"os/exec"
	"path/filepath"
	"time"
)

func f() {
	_, _ = goos.ReadFile("/etc/hosts")
	_, _ = ioutil.ReadFile("/etc/hosts")
	_, _ = http.Get("http://example.invalid")
	_ = http.DefaultClient
	_ = time.Now()
	_ = exec.Command("true")
	read := goos.ReadFile
	_, _ = read("/etc/hosts")
	c := http.Client{}
	_, _ = c.Get("http://example.invalid")
	_, _ = net.LookupHost("example.invalid")
	_, _ = (&net.Resolver{}).LookupHost(nil, "example.invalid")
	_, _ = filepath.Glob("/etc/*")
	_ = filepath.WalkDir("/etc", nil)
}
`},
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Equal([]string{
					"raid.go:8:2 host: it imports os/exec, which reads the host around src.",
					"raid.go:14:9 host: it uses os.ReadFile, which reads the host around src.",
					"raid.go:15:9 host: it uses ioutil.ReadFile, which reads the host around src.",
					"raid.go:16:9 host: it uses http.Get, which reads the host around src.",
					"raid.go:17:6 host: it uses http.DefaultClient, which reads the host around src.",
					"raid.go:18:6 host: it uses time.Now, which reads the host around src.",
					"raid.go:20:10 host: it uses os.ReadFile, which reads the host around src.",
					"raid.go:23:9 host: it uses http.Client.Get, which reads the host around src.",
					"raid.go:24:9 host: it uses net.LookupHost, which reads the host around src.",
					"raid.go:25:9 host: it uses net.Resolver.LookupHost, which reads the host around src.",
					"raid.go:26:9 host: it uses filepath.Glob, which reads the host around src.",
					"raid.go:27:6 host: it uses filepath.WalkDir, which reads the host around src.",
				}, found(ps))
			},
		},
		{
			name: "a dot import is a problem",
			files: map[string]string{"raid.go": `package raid

import . "os"

func f() {
	_, _ = ReadFile("/etc/passwd")
}
`},
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Equal([]string{
					"raid.go:6:9 host: it uses os.ReadFile, which reads the host around src.",
				}, found(ps))
			},
		},
		{
			name: "the packages that the package builds with are read, and the rest is not",
			files: map[string]string{
				"raid.go":         "package raid\n\nimport (\n\t_ \"example.com/m/disk\"\n\t_ \"example.com/m/mocks\"\n)\n",
				"raid_test.go":    "package raid\n\nfunc g() { panic(1) }\n",
				"other_linux.go":  "//go:build never\n\npackage raid\n\nfunc h() { panic(1) }\n",
				"disk/disk.go":    "package disk\n\nfunc f() { panic(1) }\n",
				"unused/x.go":     "package unused\n\nfunc f() { panic(1) }\n",
				"tools/main.go":   "//go:build ignore\n\npackage main\n\nimport \"os\"\n\nfunc main() { _, _ = os.ReadFile(\"x\"); panic(1) }\n",
				"cmd/run/main.go": "package main\n\nfunc main() { panic(1) }\n",
				"mocks/mock.go":   "// Code generated by MockGen. DO NOT EDIT.\n\npackage mocks\n\nfunc f() { panic(1) }\n",
			},
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"disk/disk.go:3:12 panic: it calls panic."}, found(ps))
			},
		},
		{
			name: "a test in a package of its own reads the package that it imports",
			files: map[string]string{
				"raid.go":             "package raid\n\nfunc F() { panic(1) }\n",
				"rules/rules.go":      "package rules\n",
				"rules/rules_test.go": "package rules_test\n\nimport \"example.com/m\"\n\nvar _ = raid.F\n",
			},
			dir: "rules",
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Equal([]string{"../raid.go:3:12 panic: it calls panic."}, found(ps))
			},
		},
		{
			name:  "a package main has no code of an extension",
			files: map[string]string{"main.go": "package main\n\nfunc main() { panic(1) }\n"},
			validateFunc: func(ps []extensiontest.Problem, err error) {
				s.Require().NoError(err)
				s.Empty(ps)
			},
		},
		{
			name:  "a directory that is not there is an error",
			files: map[string]string{"raid.go": "package raid\n"},
			dir:   "missing",
			validateFunc: func(_ []extensiontest.Problem, err error) {
				s.ErrorContains(err, "read the code of")
			},
		},
		{
			name:  "code that does not compile is an error",
			files: map[string]string{"raid.go": "package raid\n\nfunc f() { undefined() }\n"},
			validateFunc: func(_ []extensiontest.Problem, err error) {
				s.ErrorContains(err, "undefined: undefined")
			},
		},
		{
			name:  "a directory with no Go package is an error",
			files: map[string]string{"README.md": "# m\n"},
			validateFunc: func(_ []extensiontest.Problem, err error) {
				s.ErrorContains(err, "read the code of")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var fs avfs.VFS = osfs.NewWithNoIdm()
			root := s.T().TempDir()
			tt.files["go.mod"] = goMod
			for p, body := range tt.files {
				p = filepath.Join(root, p)
				s.Require().NoError(fs.MkdirAll(filepath.Dir(p), 0o755))
				s.Require().NoError(fs.WriteFile(p, []byte(body), 0o644))
			}
			tt.validateFunc(extensiontest.SourceProblems(filepath.Join(root, tt.dir)))
		})
	}
}
