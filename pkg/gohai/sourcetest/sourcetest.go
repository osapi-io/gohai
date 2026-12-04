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

// Package sourcetest builds the sources a collector test reads: a
// filesystem that holds given files, a runner that answers given
// command lines, and a transport that answers given metadata URLs.
package sourcetest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"
	"github.com/avfs/avfs/vfs/osfs"
	"go.uber.org/mock/gomock"

	"github.com/osapi-io/gohai/pkg/gohai/internal/mocks"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// FS is an in-memory filesystem that holds files, by path.
func FS(
	t testing.TB,
	files map[string]string,
) avfs.VFS {
	t.Helper()
	fs := memfs.New()
	for path, content := range files {
		must(t, fs.MkdirAll(filepath.Dir(path), 0o755))
		must(t, fs.WriteFile(path, []byte(content), 0o644))
	}

	return fs
}

// Host is the sources of a real host, as scripts/fixtures/capture.sh
// wrote its output under dir:
//
//   - dir/fs holds each file at its path on the host, so dir/fs/proc/meminfo
//     is /proc/meminfo. A character that a Go module zip refuses in a path,
//     such as the ":" of a PCI address, is escaped as url.PathEscape escapes
//     it, so dir/fs/sys/bus/pci/devices/0000%3A00%3A01.0 is
//     /sys/bus/pci/devices/0000:00:01.0.
//   - dir/exec holds the output of each command line, in a file named for
//     the line, escaped as url.PathEscape escapes it. A line that failed
//     has a file named for it plus ".exit", with its exit status, and one
//     plus ".stderr" when it wrote to stderr. Its error is the one that
//     source.Commands gives, and has an ExitCode method, as *exec.ExitError
//     has.
//   - dir/link holds each symbolic link at its path on the host, escaped
//     as under dir/fs, as a file that holds the link's target. Host makes
//     the links in the filesystem.
//
// A command line with no file is a command the host does not have. Family
// is left zero, so a collector reads the family from the captured
// os-release or SystemVersion.plist, as on the host. Now, Resolver and HTTP
// are left zero too: Wire gives a collector the real clock and resolver,
// and the cloud collectors' shared transport. The capture keeps stderr
// only for a line that failed, and only the links that sources.txt names.
func Host(
	t testing.TB,
	dir string,
) source.Sources {
	t.Helper()
	disk := osfs.NewWithNoIdm()
	files := memfs.New()
	root := filepath.Join(dir, "fs")
	must(t, avfs.WalkDir(disk, root, func(
		name string,
		d fs.DirEntry,
		err error,
	) error {
		must(t, err)
		host := hostPath(t, root, name)
		switch {
		case d.IsDir():
			must(t, files.MkdirAll(host, 0o755))
		case d.Name() != ".keep":
			// .keep holds an empty directory, which git does not keep.
			b, err := disk.ReadFile(name)
			must(t, err)
			must(t, files.WriteFile(host, b, 0o644))
		}

		return nil
	}))
	links := map[string]string{}
	linkRoot := filepath.Join(dir, "link")
	_, err := disk.Stat(linkRoot)
	if !errors.Is(err, fs.ErrNotExist) {
		// A host with no link directory has no captured link.
		must(t, err)
		must(t, avfs.WalkDir(disk, linkRoot, func(
			name string,
			d fs.DirEntry,
			err error,
		) error {
			must(t, err)
			if !d.IsDir() {
				b, err := disk.ReadFile(name)
				must(t, err)
				host := hostPath(t, linkRoot, name)
				links[host] = strings.TrimSpace(string(b))
			}

			return nil
		}))
	}
	Links(t, files, links)
	cmds := Commands{Out: map[string]string{}, Err: map[string]error{}}
	entries, err := disk.ReadDir(filepath.Join(dir, "exec"))
	if !errors.Is(err, fs.ErrNotExist) {
		// A host with no exec directory ran no command.
		must(t, err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".stderr") {
			// The stderr of a failed line goes into its error, below.
			continue
		}
		name, failed := strings.CutSuffix(e.Name(), ".exit")
		line, err := url.PathUnescape(name)
		must(t, err)
		b, err := disk.ReadFile(filepath.Join(dir, "exec", e.Name()))
		must(t, err)
		if failed {
			code, err := strconv.Atoi(strings.TrimSpace(string(b)))
			must(t, err)
			stderr, err := disk.ReadFile(filepath.Join(dir, "exec", name+".stderr"))
			if !errors.Is(err, fs.ErrNotExist) {
				must(t, err)
			}
			cmds.Err[line] = exitError{
				name:   strings.Fields(line)[0],
				code:   code,
				stderr: strings.TrimSpace(string(stderr)),
			}

			continue
		}
		cmds.Out[line] = string(b)
	}

	return source.Sources{FS: files, Exec: cmds.Runner(t)}
}

// hostPath is the path on the host of name, a file under root, with each
// escaped character read back.
func hostPath(
	t testing.TB,
	root string,
	name string,
) string {
	t.Helper()
	host, err := url.PathUnescape(filepath.ToSlash(strings.TrimPrefix(name, root)))
	must(t, err)

	return path.Clean("/" + host)
}

// exitError is the error of a command line that exited with a status that
// is not zero, on the host that Host read. A collector reads the status
// through an ExitCode method, as *exec.ExitError has.
type exitError struct {
	name   string
	code   int
	stderr string
}

// Error is the error that source.Commands gives for the line: the
// command's name, its exit status, and its stderr when it wrote any. A
// collector that tells a failure by its stderr, such as ethtool's
// "Operation not supported", reads it here.
func (e exitError) Error() string {
	msg := fmt.Sprintf("exec %s: exit status %d", e.name, e.code)
	if e.stderr != "" {
		msg += ": " + e.stderr
	}

	return msg
}

// ExitCode is the exit status of the line.
func (e exitError) ExitCode() int {
	return e.code
}

// Commands is the output of each command line of a fake host, "name arg
// arg", and the error of each line that fails. A test table holds it as
// data; Runner makes the runner.
type Commands struct {
	Out map[string]string
	Err map[string]error
}

// Runner is a source.Runner that answers each line of c: the output, or
// the error with the output. Any other line fails, as a command the host
// does not have.
func (c Commands) Runner(
	t testing.TB,
) source.Runner {
	t.Helper()
	m := mocks.NewMockRunner(gomock.NewController(t))
	m.EXPECT().
		Execute(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, name string, args ...string) ([]byte, error) {
			line := strings.Join(append([]string{name}, args...), " ")
			if err, ok := c.Err[line]; ok {
				return []byte(c.Out[line]), err
			}
			if out, ok := c.Out[line]; ok {
				return []byte(out), nil
			}

			return nil, fmt.Errorf("exec %s: not found: %w", line, exec.ErrNotFound)
		}).
		AnyTimes()

	return m
}

// Links adds symbolic links to fs, each path to its target, as sysfs
// links a device to its driver, a link's directory before the link. It
// returns fs.
func Links(
	t testing.TB,
	fs avfs.VFS,
	links map[string]string,
) avfs.VFS {
	t.Helper()
	paths := make([]string, 0, len(links))
	for path := range links {
		paths = append(paths, path)
	}
	// A link inside a linked directory comes after the directory's link.
	slices.Sort(paths)
	for _, path := range paths {
		target := links[path]
		must(t, fs.MkdirAll(filepath.Dir(path), 0o755))
		must(t, fs.Symlink(target, path))
	}

	return fs
}

// FailRead makes a read of each of paths in fs fail with an error that is
// not fs.ErrNotExist, as a host gives for a file that it cannot read: it
// makes a directory at each path, and a read of a directory fails. It
// returns fs.
func FailRead(
	t testing.TB,
	fs avfs.VFS,
	paths ...string,
) avfs.VFS {
	t.Helper()
	for _, path := range paths {
		must(t, fs.MkdirAll(path, 0o755))
	}

	return fs
}

// ReadError wraps fs so that a ReadFile or a Readlink of each of paths
// returns err, and any other read goes to fs. It is for a file or a link
// that the collector lists and then reads, where FailRead's directory would
// change what the collector lists.
func ReadError(
	fs avfs.VFS,
	err error,
	paths ...string,
) avfs.VFS {
	fail := make(map[string]bool, len(paths))
	for _, path := range paths {
		fail[path] = true
	}

	return readErrorFS{VFS: fs, err: err, fail: fail}
}

// readErrorFS is the filesystem that ReadError returns.
type readErrorFS struct {
	avfs.VFS
	err  error
	fail map[string]bool
}

// ReadFile returns the error for a path that ReadError named, and reads any
// other path from the wrapped filesystem.
func (r readErrorFS) ReadFile(
	name string,
) ([]byte, error) {
	if r.fail[name] {
		return nil, r.err
	}

	return r.VFS.ReadFile(name)
}

// Readlink returns the error for a path that ReadError named, and reads any
// other link from the wrapped filesystem.
func (r readErrorFS) Readlink(
	name string,
) (string, error) {
	if r.fail[name] {
		return "", r.err
	}

	return r.VFS.Readlink(name)
}

// HTTP is a transport that answers each URL of bodies, such as
// "http://169.254.169.254/latest/meta-data/instance-id", with 200 and
// its body. Any other URL answers 404, as a metadata service does for a
// path it does not have. A cloud collector reads it as
// source.Sources.HTTP, and reads no network.
func HTTP(
	bodies map[string]string,
) http.RoundTripper {
	return metadata(bodies)
}

// Server is a transport that sends each request to the server at base, such
// as an httptest.Server's URL, in place of the host the request names. A
// cloud collector reads it as source.Sources.HTTP, so a test serves the
// metadata service with its own handler.
func Server(
	base string,
) http.RoundTripper {
	return server{base: base}
}

// server is the transport of Server.
type server struct{ base string }

// RoundTrip sends a copy of req to the server at s.base.
func (s server) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	to, err := url.Parse(s.base)
	if err != nil {
		return nil, fmt.Errorf("parse server URL: %w", err)
	}
	out := req.Clone(req.Context())
	out.URL.Scheme = to.Scheme
	out.URL.Host = to.Host
	out.Host = to.Host

	return http.DefaultTransport.RoundTrip(out)
}

// metadata is the transport of HTTP. http.RoundTripper is the standard
// library's interface, so it has no generated mock.
type metadata map[string]string

// RoundTrip answers req from the bodies.
func (m metadata) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	body, ok := m[req.URL.String()]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// must stops the test with err when err is not nil. It keeps testify out of
// the API of this package, so a consumer does not depend on it.
func must(
	t testing.TB,
	err error,
) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
