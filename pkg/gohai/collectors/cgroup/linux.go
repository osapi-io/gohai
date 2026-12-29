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

package cgroup

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// root is the mount point of the cgroup filesystems.
const root = "/sys/fs/cgroup"

// linux reads the cgroups of a Linux host from FS, and the version of
// systemd from Exec.
type linux struct {
	FS   avfs.VFS
	Exec source.Runner
}

// newLinux returns a Linux variant wired to the real host.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm(), Exec: source.Commands()}
}

// Collect gives the cgroup version and its controllers, then the version
// of systemd and the pressure. A host with no cgroups gives no fact. A
// failed read after the cgroup version keeps the facts, with the error.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.FactReader,
) (*Info, error) {
	info, err := l.hierarchy()
	if err != nil || info == nil {
		return nil, err
	}
	var errs []error
	if info.SystemdVersion, err = l.systemdVersion(ctx); err != nil {
		errs = append(errs, err)
	}
	if info.Pressure, err = l.pressure(); err != nil {
		errs = append(errs, err)
	}

	return info, errors.Join(errs...)
}

// hierarchy gives the version and the controllers, as systemd finds them.
// Only a cgroup2 filesystem has cgroup.controllers: at the root it is v2,
// and under unified it is the hybrid of systemd, where the v1 hierarchies
// have the controllers. A host with neither and no v1 hierarchy has no
// cgroups, and gives nil.
func (l *linux) hierarchy() (*Info, error) {
	b, err := l.FS.ReadFile(root + "/cgroup.controllers")
	if err == nil {
		return &Info{Version: "v2", Controllers: strings.Fields(string(b))}, nil
	}
	if !collector.Absent(err) {
		return nil, fmt.Errorf("read %s/cgroup.controllers: %w", root, err)
	}
	v1, err := l.v1Controllers()
	if err != nil {
		return nil, err
	}
	_, err = l.FS.ReadFile(root + "/unified/cgroup.controllers")
	switch {
	case err == nil:
		return &Info{Version: "hybrid", Controllers: v1}, nil
	case !collector.Absent(err):
		return nil, fmt.Errorf("read %s/unified/cgroup.controllers: %w", root, err)
	case len(v1) > 0:
		return &Info{Version: "v1", Controllers: v1}, nil
	}

	return nil, nil
}

// v1Controllers are the controllers of /proc/cgroups that are enabled and
// on a v1 hierarchy. Its lines are "subsys_name hierarchy num_cgroups
// enabled", and a hierarchy of 0 is no v1 hierarchy.
func (l *linux) v1Controllers() ([]string, error) {
	b, err := l.FS.ReadFile("/proc/cgroups")
	if collector.Absent(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read /proc/cgroups: %w", err)
	}
	controllers := []string{}
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		if len(f) == 4 && !strings.HasPrefix(f[0], "#") && f[1] != "0" && f[3] == "1" {
			controllers = append(controllers, f[0])
		}
	}

	return controllers, nil
}

// systemdVersion is the number of the first line of systemctl --version,
// "systemd 255 (255.4-1ubuntu8)". A host with no systemctl gives 0.
func (l *linux) systemdVersion(
	ctx context.Context,
) (int, error) {
	out, err := l.Exec.Execute(ctx, "systemctl", "--version")
	if collector.Absent(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("systemctl --version: %w", err)
	}
	f := strings.Fields(string(out))
	if len(f) < 2 || f[0] != "systemd" {
		return 0, fmt.Errorf("systemctl --version: no version in %q", string(out))
	}
	v, err := strconv.Atoi(f[1])
	if err != nil {
		return 0, fmt.Errorf("systemctl --version: %w", err)
	}

	return v, nil
}

// pressure reads /proc/pressure. A kernel with no PSI has no files, and
// a kernel that boots with psi=0 can fail each read with EOPNOTSUPP. Thus
// such a kernel gives nil, not zeros.
func (l *linux) pressure() (*Pressure, error) {
	p := &Pressure{}
	var errs []error
	for _, r := range []struct {
		name string
		dst  **PressureResource
	}{{"cpu", &p.CPU}, {"memory", &p.Memory}, {"io", &p.IO}} {
		path := "/proc/pressure/" + r.name
		b, err := l.FS.ReadFile(path)
		if collector.Absent(err) || errors.Is(err, syscall.EOPNOTSUPP) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", path, err))

			continue
		}
		if *r.dst, err = parsePressure(string(b)); err != nil {
			errs = append(errs, fmt.Errorf("parse %s: %w", path, err))
		}
	}
	if *p == (Pressure{}) {
		return nil, errors.Join(errs...)
	}

	return p, errors.Join(errs...)
}

// parsePressure parses the lines of a pressure file, such as "some
// avg10=0.34 avg60=0.28 avg300=0.29 total=23383106".
func parsePressure(
	s string,
) (*PressureResource, error) {
	r := &PressureResource{}
	for line := range strings.Lines(s) {
		kind, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		st := &Stall{}
		for _, kv := range strings.Fields(rest) {
			k, v, _ := strings.Cut(kv, "=")
			var err error
			switch k {
			case "avg10":
				st.Avg10, err = strconv.ParseFloat(v, 64)
			case "avg60":
				st.Avg60, err = strconv.ParseFloat(v, 64)
			case "avg300":
				st.Avg300, err = strconv.ParseFloat(v, 64)
			case "total":
				st.Total, err = strconv.ParseUint(v, 10, 64)
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", kv, err)
			}
		}
		switch kind {
		case "some":
			r.Some = st
		case "full":
			r.Full = st
		}
	}

	return r, nil
}
