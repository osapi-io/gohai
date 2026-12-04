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

package sourcetest_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"

	"github.com/avfs/avfs"
	"github.com/stretchr/testify/suite"

	"github.com/osapi-io/gohai/pkg/gohai/source"
	"github.com/osapi-io/gohai/pkg/gohai/sourcetest"
)

type SourcetestPublicTestSuite struct {
	suite.Suite
}

// fatalTB is a testing.TB that records a Fatal call instead of stopping.
type fatalTB struct {
	testing.TB
	fatal []any
}

func (f *fatalTB) Helper() {}

func (f *fatalTB) Fatal(args ...any) { f.fatal = args }

func (s *SourcetestPublicTestSuite) TestMust() {
	tests := []struct {
		name         string
		err          error
		validateFunc func(*fatalTB)
	}{
		{
			name: "a nil error does not stop the test",
			err:  nil,
			validateFunc: func(tb *fatalTB) {
				s.Nil(tb.fatal)
			},
		},
		{
			name: "an error stops the test with that error",
			err:  errors.New("example failure"),
			validateFunc: func(tb *fatalTB) {
				s.Equal([]any{errors.New("example failure")}, tb.fatal)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tb := &fatalTB{TB: s.T()}
			sourcetest.Must(tb, tt.err)
			tt.validateFunc(tb)
		})
	}
}

func (s *SourcetestPublicTestSuite) TestFS() {
	tests := []struct {
		name         string
		files        map[string]string
		validateFunc func(avfs.VFS)
	}{
		{
			name:  "holds each file it is given, at its path",
			files: map[string]string{"/proc/loadavg": "0.1 0.2 0.3"},
			validateFunc: func(fs avfs.VFS) {
				b, err := fs.ReadFile("/proc/loadavg")
				s.Require().NoError(err)
				s.Equal("0.1 0.2 0.3", string(b))
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(sourcetest.FS(s.T(), tt.files))
		})
	}
}

func (s *SourcetestPublicTestSuite) TestLinks() {
	tests := []struct {
		name         string
		files        map[string]string
		links        map[string]string
		validateFunc func(avfs.VFS)
	}{
		{
			name: "a link inside a linked directory comes after the link of the directory",
			files: map[string]string{
				"/sys/devices/virtual/net/eth0/address": "00:11:22:33:44:55\n",
			},
			links: map[string]string{
				"/sys/class/net/eth0/device": "/sys/devices/pci0000:00",
				"/sys/class/net/eth0":        "/sys/devices/virtual/net/eth0",
			},
			validateFunc: func(fs avfs.VFS) {
				target, err := fs.Readlink("/sys/class/net/eth0")
				s.Require().NoError(err)
				s.Equal("/sys/devices/virtual/net/eth0", target)
				target, err = fs.Readlink("/sys/devices/virtual/net/eth0/device")
				s.Require().NoError(err)
				s.Equal("/sys/devices/pci0000:00", target)
				address, err := fs.ReadFile("/sys/class/net/eth0/address")
				s.Require().NoError(err)
				s.Equal("00:11:22:33:44:55\n", string(address))
			},
		},
		{
			name: "makes each link it is given, to its target",
			links: map[string]string{
				"/sys/bus/pci/devices/0000:00:02.0/driver": "../../../bus/pci/drivers/i915",
			},
			validateFunc: func(fs avfs.VFS) {
				target, err := fs.Readlink("/sys/bus/pci/devices/0000:00:02.0/driver")
				s.Require().NoError(err)
				s.Equal("../../../bus/pci/drivers/i915", target)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(sourcetest.Links(s.T(), sourcetest.FS(s.T(), tt.files), tt.links))
		})
	}
}

func (s *SourcetestPublicTestSuite) TestFailRead() {
	tests := []struct {
		name         string
		paths        []string
		read         string
		validateFunc func([]byte, error)
	}{
		{
			name:  "a read of a path fails, with an error that is not not-exist",
			paths: []string{"/proc/mdstat"},
			read:  "/proc/mdstat",
			validateFunc: func(b []byte, err error) {
				s.Require().Error(err)
				s.NotErrorIs(err, fs.ErrNotExist)
				s.Empty(b)
			},
		},
		{
			name:  "a file that is not named still reads",
			paths: []string{"/proc/mdstat"},
			read:  "/etc/os-release",
			validateFunc: func(b []byte, err error) {
				s.Require().NoError(err)
				s.Equal("ID=fedora\n", string(b))
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			vfs := sourcetest.FailRead(
				s.T(),
				sourcetest.FS(s.T(), map[string]string{"/etc/os-release": "ID=fedora\n"}),
				tt.paths...,
			)
			tt.validateFunc(vfs.ReadFile(tt.read))
		})
	}
}

func (s *SourcetestPublicTestSuite) TestReadError() {
	boom := errors.New("read fail")
	tests := []struct {
		name         string
		paths        []string
		read         string
		link         bool // read with Readlink, not ReadFile
		validateFunc func(string, error)
	}{
		{
			name:  "a read of a named path returns the error",
			paths: []string{"/etc/os-release"},
			read:  "/etc/os-release",
			validateFunc: func(got string, err error) {
				s.ErrorIs(err, boom)
				s.Empty(got)
			},
		},
		{
			name:  "a path that is not named still reads",
			paths: []string{"/proc/mdstat"},
			read:  "/etc/os-release",
			validateFunc: func(got string, err error) {
				s.Require().NoError(err)
				s.Equal("ID=fedora\n", got)
			},
		},
		{
			name:  "a readlink of a named link returns the error",
			paths: []string{"/sys/class/drm/card0"},
			read:  "/sys/class/drm/card0",
			link:  true,
			validateFunc: func(got string, err error) {
				s.ErrorIs(err, boom)
				s.Empty(got)
			},
		},
		{
			name:  "a link that is not named still reads",
			paths: []string{"/proc/mdstat"},
			read:  "/sys/class/drm/card0",
			link:  true,
			validateFunc: func(got string, err error) {
				s.Require().NoError(err)
				s.Equal("../../devices/card0", got)
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			vfs := sourcetest.ReadError(
				sourcetest.Links(
					s.T(),
					sourcetest.FS(s.T(), map[string]string{"/etc/os-release": "ID=fedora\n"}),
					map[string]string{"/sys/class/drm/card0": "../../devices/card0"},
				),
				boom,
				tt.paths...,
			)
			if tt.link {
				tt.validateFunc(vfs.Readlink(tt.read))

				return
			}
			b, err := vfs.ReadFile(tt.read)
			tt.validateFunc(string(b), err)
		})
	}
}

func (s *SourcetestPublicTestSuite) TestHost() {
	tests := []struct {
		name         string
		dir          string
		validateFunc func(source.Sources)
	}{
		{
			name: "holds each captured file at its host path, and keeps an empty directory",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				b, err := src.FS.ReadFile("/proc/meminfo")
				s.Require().NoError(err)
				s.Equal("MemTotal: 1024 kB\n", string(b))
				info, err := src.FS.Stat("/run/systemd/system")
				s.Require().NoError(err)
				s.True(info.IsDir())
				_, err = src.FS.Stat("/run/systemd/system/.keep")
				s.ErrorIs(err, fs.ErrNotExist)
				s.Empty(src.Family)
			},
		},
		{
			name: "answers a captured command line with its output",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				out, err := src.Exec.Execute(context.Background(), "lscpu")
				s.Require().NoError(err)
				s.Equal("Architecture: aarch64\n", string(out))
			},
		},
		{
			name: "fails a line that failed on the host, with its exit status",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				_, err := src.Exec.Execute(context.Background(), "sysctl", "-n", "hw.packages")
				s.EqualError(err, "exec sysctl: exit status 1")
			},
		},
		{
			name: "puts a failed line's stderr in its error, as the runner does",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				_, err := src.Exec.Execute(context.Background(), "ethtool", "-a", "eth0")
				s.EqualError(
					err,
					"exec ethtool: exit status 1: netlink error: Operation not supported",
				)
			},
		},
		{
			name: "makes each captured link at its host path, with its target",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				target, err := src.FS.Readlink("/sys/class/net/eth0/device/driver")
				s.Require().NoError(err)
				s.Equal("../../../../bus/virtio/drivers/virtio_net", target)
			},
		},
		{
			name: "reads back an escaped character in a file, a link and a command line",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				b, err := src.FS.ReadFile("/sys/bus/pci/devices/0000:00:01.0/revision")
				s.Require().NoError(err)
				s.Equal("0x01\n", string(b))
				target, err := src.FS.Readlink("/sys/bus/pci/devices/0000:00:01.0/driver")
				s.Require().NoError(err)
				s.Equal("../../../bus/pci/drivers/virtio-pci", target)
				out, err := src.Exec.Execute(
					context.Background(),
					"dpkg-query",
					"-f=${db:Status-Status}",
				)
				s.Require().NoError(err)
				s.Equal("Status: install ok installed\n", string(out))
			},
		},
		{
			name: "a failed line's error gives its exit status through ExitCode, as *exec.ExitError does",
			dir:  "testdata/host",
			validateFunc: func(src source.Sources) {
				_, err := src.Exec.Execute(context.Background(), "sysctl", "-n", "hw.packages")
				var status interface{ ExitCode() int }
				s.Require().ErrorAs(err, &status)
				s.Equal(1, status.ExitCode())
			},
		},
		{
			name: "a host with no exec directory has no command",
			dir:  "testdata/files-only",
			validateFunc: func(src source.Sources) {
				b, err := src.FS.ReadFile("/etc/os-release")
				s.Require().NoError(err)
				s.Contains(string(b), "ID=debian")
				_, err = src.Exec.Execute(context.Background(), "lscpu")
				s.ErrorIs(err, exec.ErrNotFound)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.validateFunc(sourcetest.Host(s.T(), tt.dir))
		})
	}
}

func (s *SourcetestPublicTestSuite) TestCommands() {
	cmds := sourcetest.Commands{
		Out: map[string]string{"sysctl -n vm.loadavg": "{ 1 2 3 }", "df -kP": "partial"},
		Err: map[string]error{"df -kP": errors.New("exit status 1")},
	}

	tests := []struct {
		name         string
		cmd          []string
		validateFunc func([]byte, error)
	}{
		{
			name: "a command with output answers it",
			cmd:  []string{"sysctl", "-n", "vm.loadavg"},
			validateFunc: func(out []byte, err error) {
				s.Require().NoError(err)
				s.Equal("{ 1 2 3 }", string(out))
			},
		},
		{
			name: "a command with output and an error answers both",
			cmd:  []string{"df", "-kP"},
			validateFunc: func(out []byte, err error) {
				s.EqualError(err, "exit status 1")
				s.Equal("partial", string(out))
			},
		},
		{
			name: "a command it does not hold is an error",
			cmd:  []string{"nope"},
			validateFunc: func(_ []byte, err error) {
				s.ErrorContains(err, "exec nope")
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			r := cmds.Runner(s.T())
			tt.validateFunc(r.Execute(context.Background(), tt.cmd[0], tt.cmd[1:]...))
		})
	}
}

func (s *SourcetestPublicTestSuite) TestHTTP() {
	tests := []struct {
		name         string
		url          string
		validateFunc func(*http.Response)
	}{
		{
			name: "answers a URL it has with 200 and the body",
			url:  "http://169.254.169.254/latest/meta-data/instance-id",
			validateFunc: func(resp *http.Response) {
				s.Equal(http.StatusOK, resp.StatusCode)
				b, err := io.ReadAll(resp.Body)
				s.Require().NoError(err)
				s.Equal("i-123", string(b))
			},
		},
		{
			name: "answers any other URL with 404",
			url:  "http://169.254.169.254/nope",
			validateFunc: func(resp *http.Response) {
				s.Equal(http.StatusNotFound, resp.StatusCode)
			},
		},
	}
	rt := sourcetest.HTTP(map[string]string{
		"http://169.254.169.254/latest/meta-data/instance-id": "i-123",
	})
	for _, tt := range tests {
		s.Run(tt.name, func() {
			req, err := http.NewRequestWithContext(
				context.Background(),
				http.MethodGet,
				tt.url,
				nil,
			)
			s.Require().NoError(err)
			resp, err := rt.RoundTrip(req)
			s.Require().NoError(err)
			defer func() { _ = resp.Body.Close() }()
			tt.validateFunc(resp)
		})
	}
}

func (s *SourcetestPublicTestSuite) TestServer() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer srv.Close()

	tests := []struct {
		name         string
		base         string
		validateFunc func(*http.Response, error)
	}{
		{
			name: "sends the request to the server, with its path",
			base: srv.URL,
			validateFunc: func(resp *http.Response, err error) {
				s.Require().NoError(err)
				defer func() { _ = resp.Body.Close() }()
				b, err := io.ReadAll(resp.Body)
				s.Require().NoError(err)
				s.Equal("/latest/meta-data/instance-id", string(b))
			},
		},
		{
			name: "a base that does not parse is an error",
			base: "://bad",
			validateFunc: func(resp *http.Response, err error) {
				s.Nil(resp)
				s.ErrorContains(err, "parse server URL")
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			req, err := http.NewRequestWithContext(
				context.Background(),
				http.MethodGet,
				"http://169.254.169.254/latest/meta-data/instance-id",
				nil,
			)
			s.Require().NoError(err)
			tt.validateFunc(sourcetest.Server(tt.base).RoundTrip(req))
		})
	}
}

func TestSourcetestPublicTestSuite(t *testing.T) {
	suite.Run(t, new(SourcetestPublicTestSuite))
}
