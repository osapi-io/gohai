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
	"slices"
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
// of systemd, the pressure, the use of each slice and, on v2, io.cost. A host with no
// cgroups gives no fact. A failed read after the cgroup version keeps the
// facts, with the error. A cancelled run gives no fact.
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
		if collector.Cancelled(ctx, err) {
			return nil, err
		}
		errs = append(errs, err)
	}
	if info.Pressure, err = l.pressure(); err != nil {
		errs = append(errs, err)
	}
	if info.Slices, err = l.slices(info.Version); err != nil {
		errs = append(errs, err)
	}
	if info.Version == "v2" {
		if info.IOCost, err = l.ioCost(); err != nil {
			errs = append(errs, err)
		}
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

// slices gives the use of each *.slice directory directly under the
// cgroup root. On v2 its files are in its own directory. On v1 and hybrid
// the named hierarchy of systemd lists the slices, and the memory, cpuacct
// and blkio hierarchies have the files of each one.
func (l *linux) slices(
	version string,
) (map[string]Slice, error) {
	base, read := root, sliceV2
	if version != "v2" {
		base, read = root+"/systemd", sliceV1
	}
	out := map[string]Slice{}
	entries, err := l.FS.ReadDir(base)
	if collector.Absent(err) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("read %s: %w", base, err)
	}
	r := &reader{fs: l.FS}
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".slice") {
			out[e.Name()] = read(r, e.Name())
		}
	}

	return out, errors.Join(r.errs...)
}

// ioCost is each device on which io.cost is on. Each line of io.cost.qos
// is a device and its settings, such as "253:0 enable=1 ctrl=auto ...". A
// kernel with no io.cost has no such file, and gives nil.
func (l *linux) ioCost() ([]string, error) {
	path := root + "/io.cost.qos"
	b, err := l.FS.ReadFile(path)
	if collector.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var on []string
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		if len(f) > 1 && slices.Contains(f[1:], "enable=1") {
			on = append(on, f[0])
		}
	}

	return on, nil
}

// sliceV2 reads a slice of the v2 hierarchy.
func sliceV2(
	r *reader,
	name string,
) Slice {
	dir := root + "/" + name

	return Slice{
		MemoryCurrent: r.number(dir + "/memory.current"),
		MemoryPeak:    r.number(dir + "/memory.peak"),
		PidsCurrent:   r.number(dir + "/pids.current"),
		CPUUsageUsec:  r.field(dir+"/cpu.stat", "usage_usec"),
		IO:            r.ioStat(dir + "/io.stat"),
	}
}

// sliceV1 reads a slice of the v1 hierarchies. cpuacct.usage is in
// nanoseconds, and the blkio files that end in _recursive count the groups
// under the slice, as the files of v2 do.
func sliceV1(
	r *reader,
	name string,
) Slice {
	sl := Slice{
		MemoryCurrent: r.number(root + "/memory/" + name + "/memory.usage_in_bytes"),
		MemoryPeak:    r.number(root + "/memory/" + name + "/memory.max_usage_in_bytes"),
		PidsCurrent:   r.number(root + "/pids/" + name + "/pids.current"),
		IO:            r.blkio(root + "/blkio/" + name),
	}
	if ns := r.number(root + "/cpuacct/" + name + "/cpuacct.usage"); ns != nil {
		usec := *ns / 1000
		sl.CPUUsageUsec = &usec
	}

	return sl
}

// reader reads the files of the slices. An absent file gives nil, and
// each other failure adds its error to errs.
type reader struct {
	fs   avfs.VFS
	errs []error
}

// read gives the content of path, and false when it is absent or fails.
func (r *reader) read(
	path string,
) (string, bool) {
	b, err := r.fs.ReadFile(path)
	if collector.Absent(err) {
		return "", false
	}
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("read %s: %w", path, err))

		return "", false
	}

	return string(b), true
}

// parse gives the number s of the file path.
func (r *reader) parse(
	path string,
	s string,
) *uint64 {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("parse %s: %w", path, err))

		return nil
	}

	return &v
}

// number is the number of a file of one number, such as memory.current.
func (r *reader) number(
	path string,
) *uint64 {
	s, ok := r.read(path)
	if !ok {
		return nil
	}

	return r.parse(path, s)
}

// field is the number of the line of path that starts with key, such as
// "usage_usec 92118203" of cpu.stat.
func (r *reader) field(
	path string,
	key string,
) *uint64 {
	s, ok := r.read(path)
	if !ok {
		return nil
	}
	for line := range strings.Lines(s) {
		if k, v, _ := strings.Cut(strings.TrimSpace(line), " "); k == key {
			return r.parse(path, v)
		}
	}

	return nil
}

// ioStat parses an io.stat of v2. Each line is a device and its counts,
// "253:0 rbytes=622656512 wbytes=41793536 rios=5445 wios=3706 dbytes=0
// dios=0". A count that this collector does not give, such as the
// cost.usage of iocost, is left out.
func (r *reader) ioStat(
	path string,
) map[string]IOStat {
	s, ok := r.read(path)
	if !ok {
		return nil
	}
	counts := map[string]map[string]uint64{}
	for line := range strings.Lines(s) {
		dev, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		for _, kv := range strings.Fields(rest) {
			k, v, _ := strings.Cut(kv, "=")
			if slices.Contains(ioKeys, k) {
				r.count(counts, path, dev, k, v)
			}
		}
	}

	return newIOStats(counts)
}

// blkio reads the blkio.throttle.io_service_bytes_recursive and
// blkio.throttle.io_serviced_recursive of v1 in dir. Each line is a
// device, an operation and a count, "8:0 Read 1024". A line of a
// different operation, such as Sync, or the Total line, is left out.
func (r *reader) blkio(
	dir string,
) map[string]IOStat {
	counts := map[string]map[string]uint64{}
	found := false
	for file, prefix := range map[string]string{
		"blkio.throttle.io_service_bytes_recursive": "bytes",
		"blkio.throttle.io_serviced_recursive":      "ios",
	} {
		path := dir + "/" + file
		s, ok := r.read(path)
		if !ok {
			continue
		}
		found = true
		for line := range strings.Lines(s) {
			f := strings.Fields(line)
			if len(f) == 3 && blkioOps[f[1]] != "" {
				r.count(counts, path, f[0], blkioOps[f[1]]+prefix, f[2])
			}
		}
	}
	if !found {
		return nil
	}

	return newIOStats(counts)
}

// ioKeys are the counts of io.stat that IOStat gives.
var ioKeys = []string{"rbytes", "wbytes", "rios", "wios", "dbytes", "dios"}

// blkioOps are the operations of a blkio file that IOStat gives, with the
// first letter of their key in io.stat.
var blkioOps = map[string]string{"Read": "r", "Write": "w", "Discard": "d"}

// count adds the count v, of key and the device dev, to counts.
func (r *reader) count(
	counts map[string]map[string]uint64,
	path string,
	dev string,
	key string,
	v string,
) {
	n := r.parse(path, v)
	if n == nil {
		return
	}
	if counts[dev] == nil {
		counts[dev] = map[string]uint64{}
	}
	counts[dev][key] = *n
}

// newIOStats gives the IOStat of each device of counts.
func newIOStats(
	counts map[string]map[string]uint64,
) map[string]IOStat {
	stats := make(map[string]IOStat, len(counts))
	for dev, c := range counts {
		st := IOStat{RBytes: c["rbytes"], WBytes: c["wbytes"], RIOs: c["rios"], WIOs: c["wios"]}
		if d, ok := c["dbytes"]; ok {
			st.DBytes = &d
		}
		if d, ok := c["dios"]; ok {
			st.DIOs = &d
		}
		stats[dev] = st
	}

	return stats
}
