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

// Package readlog records what a collector reads from a host: each file and
// directory it opens or looks at, and each command it runs. Sources gives a
// collector a host with nothing on it, and no network, so a collector reads what it would
// try first on a real host, and the log says what that was.
package readlog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/memfs"

	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Log is what one collector read.
type Log struct {
	mu       sync.Mutex
	files    map[string]bool
	commands map[string]bool
}

// Files are the paths that the collector read or looked at, sorted.
func (l *Log) Files() []string {
	return l.sorted(l.files)
}

// Commands are the commands that the collector ran, each as its program
// and its arguments, sorted.
func (l *Log) Commands() []string {
	return l.sorted(l.commands)
}

func (l *Log) sorted(
	m map[string]bool,
) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)

	return out
}

// command logs the command name with its args.
func (l *Log) command(
	name string,
	args []string,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.commands[strings.TrimSpace(name+" "+strings.Join(args, " "))] = true
}

func (l *Log) file(
	name string,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.files[name] = true
}

// newFS is the file system of the host of Sources. A test replaces it.
var newFS = func() avfs.VFS { return memfs.New() }

// Sources is an empty host of family, and the log of what is read from it.
// The host has only the runtime directory of systemd-resolved, so that the
// dns collector goes on to run resolvectl, as on a host where the service
// runs. osapi builds its command allowlist from these reads, so Sources
// returns an error when it cannot make that directory, not a host that
// gives a shorter list.
func Sources(
	family string,
) (source.Sources, *Log, error) {
	l := &Log{files: map[string]bool{}, commands: map[string]bool{}}
	fs := newFS()
	if err := fs.MkdirAll(resolvedRuntimeDir, 0o755); err != nil {
		return source.Sources{}, nil, fmt.Errorf("make %s: %w", resolvedRuntimeDir, err)
	}

	return source.Sources{
		FS:       &vfs{VFS: fs, log: l},
		Exec:     runner{log: l},
		Now:      func() time.Time { return time.Unix(0, 0).UTC() },
		Family:   family,
		Resolver: resolver{},
		HTTP:     offline{},
	}, l, nil
}

// Logged is src, a host with content such as a host fixture of a test, with
// each file that is read and each command that runs in the log. Its other
// sources are those of src.
func Logged(
	src source.Sources,
) (source.Sources, *Log) {
	l := &Log{files: map[string]bool{}, commands: map[string]bool{}}
	src.FS = &vfs{VFS: src.FS, log: l}
	src.Exec = logRunner{runner: src.Exec, log: l}

	return src, l
}

// logRunner logs each command and runs it with runner.
type logRunner struct {
	runner source.Runner
	log    *Log
}

func (r logRunner) Execute(
	ctx context.Context,
	name string,
	args ...string,
) ([]byte, error) {
	r.log.command(name, args)

	return r.runner.Execute(ctx, name, args...)
}

// errOffline is the answer of each request to the network: the host of
// Sources has none.
var errOffline = errors.New("readlog: the host has no network")

// offline is a transport that refuses each request, so a cloud collector
// reads its files and gives up on its metadata service at once.
type offline struct{}

// RoundTrip refuses req.
func (offline) RoundTrip(
	*http.Request,
) (*http.Response, error) {
	return nil, errOffline
}

// resolvedRuntimeDir is the directory that systemd-resolved makes while it
// runs.
const resolvedRuntimeDir = "/run/systemd/resolve"

// vfs is an empty file system that logs each path that is read. A vfs that
// Sub returns has a prefix, the directory of the Sub, so that its reads are
// logged with their full path.
type vfs struct {
	avfs.VFS
	log    *Log
	prefix string
}

// logPath logs name, with the prefix of a Sub before it.
func (v *vfs) logPath(
	name string,
) {
	if v.prefix != "" {
		name = path.Join(v.prefix, name)
	}
	v.log.file(name)
}

// Sub logs dir, and returns the sub file system, which logs its reads with
// dir before each path.
func (v *vfs) Sub(
	dir string,
) (avfs.VFS, error) {
	v.logPath(dir)
	sub, err := v.VFS.Sub(dir)
	if err != nil {
		return nil, err
	}
	prefix := dir
	if v.prefix != "" {
		prefix = path.Join(v.prefix, dir)
	}

	return &vfs{VFS: sub, log: v.log, prefix: prefix}, nil
}

func (v *vfs) Open(
	name string,
) (avfs.File, error) {
	v.logPath(name)

	return v.VFS.Open(name)
}

func (v *vfs) OpenFile(
	name string,
	flag int,
	perm fs.FileMode,
) (avfs.File, error) {
	v.logPath(name)

	return v.VFS.OpenFile(name, flag, perm)
}

func (v *vfs) ReadFile(
	name string,
) ([]byte, error) {
	v.logPath(name)

	return v.VFS.ReadFile(name)
}

func (v *vfs) ReadDir(
	name string,
) ([]fs.DirEntry, error) {
	v.logPath(name)

	return v.VFS.ReadDir(name)
}

func (v *vfs) Stat(
	name string,
) (fs.FileInfo, error) {
	v.logPath(name)

	return v.VFS.Stat(name)
}

func (v *vfs) Lstat(
	name string,
) (fs.FileInfo, error) {
	v.logPath(name)

	return v.VFS.Lstat(name)
}

func (v *vfs) Readlink(
	name string,
) (string, error) {
	v.logPath(name)

	return v.VFS.Readlink(name)
}

func (v *vfs) EvalSymlinks(
	path string,
) (string, error) {
	v.logPath(path)

	return v.VFS.EvalSymlinks(path)
}

func (v *vfs) Glob(
	pattern string,
) ([]string, error) {
	v.logPath(pattern)

	return v.VFS.Glob(pattern)
}

func (v *vfs) WalkDir(
	root string,
	fn fs.WalkDirFunc,
) error {
	v.logPath(root)

	return v.VFS.WalkDir(root, fn)
}

// runner logs each command, and answers with no output.
type runner struct {
	log *Log
}

func (r runner) Execute(
	_ context.Context,
	name string,
	args ...string,
) ([]byte, error) {
	r.log.command(name, args)

	return nil, nil
}

// resolver resolves nothing.
type resolver struct{}

func (resolver) LookupHost(
	context.Context,
	string,
) ([]string, error) {
	return nil, nil
}

func (resolver) LookupAddr(
	context.Context,
	string,
) ([]string, error) {
	return nil, nil
}
