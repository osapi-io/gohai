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

package readlog_test

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/failfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type ReadlogPublicTestSuite struct {
	suite.Suite
}

func (s *ReadlogPublicTestSuite) TestSources() {
	tests := []struct {
		name         string
		setup        func() func()
		validateFunc func(source.Sources, *readlog.Log, error)
	}{
		{
			name: "gives the family, and a clock at zero",
			validateFunc: func(src source.Sources, _ *readlog.Log, err error) {
				s.Require().NoError(err)
				s.Equal(family.Darwin, src.Family)
				s.Equal(int64(0), src.Now().Unix())
			},
		},
		{
			name: "the resolver resolves nothing",
			validateFunc: func(src source.Sources, _ *readlog.Log, err error) {
				s.Require().NoError(err)
				addrs, err := src.Resolver.LookupHost(context.Background(), "x")
				s.NoError(err)
				s.Nil(addrs)
				names, err := src.Resolver.LookupAddr(context.Background(), "1.2.3.4")
				s.NoError(err)
				s.Nil(names)
			},
		},
		{
			name: "the transport refuses each request, with no network",
			validateFunc: func(src source.Sources, _ *readlog.Log, err error) {
				s.Require().NoError(err)
				req, err := http.NewRequestWithContext(
					context.Background(),
					http.MethodGet,
					"http://169.254.169.254/latest/meta-data/",
					nil,
				)
				s.Require().NoError(err)
				resp, err := src.HTTP.RoundTrip(req)
				s.Nil(resp)
				s.EqualError(err, "readlog: the host has no network")
			},
		},
		{
			name: "the runtime directory of systemd-resolved that cannot be made is an error",
			setup: func() func() {
				return readlog.SetNewFSFn(func() avfs.VFS {
					f := failfs.New(memfs.New())
					s.Require().NoError(f.SetFailFunc(func(
						_ avfs.VFSBase,
						fn avfs.FnVFS,
						_ *failfs.FailParam,
					) error {
						if fn == avfs.FnMkdirAll {
							return fs.ErrPermission
						}

						return nil
					}))

					return f
				})
			},
			validateFunc: func(_ source.Sources, log *readlog.Log, err error) {
				s.ErrorIs(err, fs.ErrPermission)
				s.ErrorContains(err, "make /run/systemd/resolve")
				s.Nil(log)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			if tt.setup != nil {
				defer tt.setup()()
			}
			tt.validateFunc(readlog.Sources(family.Darwin))
		})
	}
}

func (s *ReadlogPublicTestSuite) TestLogged() {
	tests := []struct {
		name         string
		validateFunc func(src source.Sources, log *readlog.Log)
	}{
		{
			name: "a host with content answers each read and logs it",
			validateFunc: func(src source.Sources, log *readlog.Log) {
				b, err := src.FS.ReadFile("/etc/hostname")
				s.Require().NoError(err)
				s.Equal("web-01\n", string(b))
				out, err := src.Exec.Execute(context.Background(), "uname", "-r")
				s.Require().NoError(err)
				s.Equal("6.12.0\n", string(out))
				s.Equal([]string{"/etc/hostname"}, log.Files())
				s.Equal([]string{"uname -r"}, log.Commands())
				s.Equal("debian", src.Family)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			files := memfs.New()
			s.Require().NoError(files.MkdirAll("/etc", 0o755))
			s.Require().NoError(files.WriteFile("/etc/hostname", []byte("web-01\n"), 0o644))
			src, log := readlog.Logged(source.Sources{
				FS: files,
				Exec: sourcetest.Commands{
					Out: map[string]string{"uname -r": "6.12.0\n"},
				}.Runner(
					s.T(),
				),
				Family: "debian",
			})
			tt.validateFunc(src, log)
		})
	}
}

func (s *ReadlogPublicTestSuite) TestFiles() {
	tests := []struct {
		name         string
		validateFunc func(source.Sources, *readlog.Log)
	}{
		{
			name: "the filesystem holds nothing, and logs each path once, sorted",
			validateFunc: func(src source.Sources, log *readlog.Log) {
				_, err := src.FS.Open("/a")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.OpenFile("/b", os.O_RDONLY, 0)
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.ReadFile("/c")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.ReadDir("/d")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.Stat("/e")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.Lstat("/f")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.Readlink("/g")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.EvalSymlinks("/h")
				s.ErrorIs(err, fs.ErrNotExist)
				matches, err := src.FS.Glob("/i/*")
				s.NoError(err)
				s.Empty(matches)
				s.NoError(
					src.FS.WalkDir("/j", func(string, fs.DirEntry, error) error { return nil }),
				)
				_, err = src.FS.ReadFile("/c")
				s.ErrorIs(err, fs.ErrNotExist)

				s.Equal(
					[]string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i/*", "/j"},
					log.Files(),
				)
			},
		},
		{
			name: "a Sub logs its directory, and its reads with their full path",
			validateFunc: func(src source.Sources, log *readlog.Log) {
				root, err := src.FS.Sub("/")
				s.Require().NoError(err)
				_, err = root.ReadFile("etc/os-release")
				s.ErrorIs(err, fs.ErrNotExist)
				s.Require().NoError(root.MkdirAll("etc/ssh", 0o755))
				etc, err := root.Sub("etc")
				s.Require().NoError(err)
				_, err = etc.ReadFile("ssh/sshd_config")
				s.ErrorIs(err, fs.ErrNotExist)
				_, err = src.FS.Sub("/missing")
				s.Error(err)

				s.Equal(
					[]string{"/", "/etc", "/etc/os-release", "/etc/ssh/sshd_config", "/missing"},
					log.Files(),
				)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			src, log, err := readlog.Sources(family.Darwin)
			s.Require().NoError(err)
			tt.validateFunc(src, log)
		})
	}
}

func (s *ReadlogPublicTestSuite) TestCommands() {
	tests := []struct {
		name         string
		validateFunc func(source.Sources, *readlog.Log)
	}{
		{
			name: "a command answers with no output, and is logged",
			validateFunc: func(src source.Sources, log *readlog.Log) {
				out, err := src.Exec.Execute(
					context.Background(),
					"systemctl",
					"list-units",
					"--all",
				)
				s.NoError(err)
				s.Nil(out)
				out, err = src.Exec.Execute(context.Background(), "hostname")
				s.NoError(err)
				s.Nil(out)

				s.Equal([]string{"hostname", "systemctl list-units --all"}, log.Commands())
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			src, log, err := readlog.Sources(family.Darwin)
			s.Require().NoError(err)
			tt.validateFunc(src, log)
		})
	}
}

func TestReadlogPublicTestSuite(t *testing.T) {
	suite.Run(t, new(ReadlogPublicTestSuite))
}
