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

package cpu

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// linux collects CPU facts on Linux. /proc/cpuinfo, read through FS, is
// the primary source, with the count from /proc/stat when it has no
// processor blocks. Two extensions go on top:
//
//   - vulnerability mitigation status via /sys/devices/system/cpu/vulnerabilities/*
//     (read through FS, an avfs.VFS, so tests can inject memfs content).
//   - NUMA topology, per-level cache sizes, and (on s390x / ppc64le)
//     authoritative core/socket/thread counts via `lscpu` (run through
//     Exec, a source.Runner, so tests can mock the command).
type linux struct {
	base

	FS   avfs.VFS
	Exec source.Runner
}

// ContentReads are what l reads on a host with CPUs, past /proc/cpuinfo:
// the counts of /proc/stat, the topology, the speed and the mitigations of
// each CPU in sysfs, and lscpu.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{
		Files:    []string{"/proc/stat", "/sys/devices/system/cpu"},
		Commands: []string{"lscpu"},
	}
}

// newLinux returns a Linux variant wired to production dependencies:
// the real OS filesystem for sysfs, and a real `os/exec` wrapper for
// `lscpu`.
func newLinux() *linux {
	return &linux{
		FS:   osfs.NewWithNoIdm(),
		Exec: source.Commands(),
	}
}

// Collect returns the CPU Info with Linux-specific extensions merged
// on top of /proc/cpuinfo.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	b, err := l.FS.ReadFile(procCPUInfo)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", procCPUInfo, err)
	}
	// A failed sysfs, /proc/stat or vulnerabilities read, or a failed
	// lscpu, keeps the facts of /proc/cpuinfo, and returns the error with
	// them, so the status is partial. A cancelled context gives no fact.
	var errs []error
	cpus, err := parseCPUInfo(l.FS, b)
	if err != nil {
		errs = append(errs, err)
	}
	count := len(cpus)
	if count == 0 {
		count, err = countStatCPUs(l.FS)
		if err != nil {
			errs = append(errs, err)
		}
	}
	info := summarize(count, cpus)
	vulns, err := readVulnerabilities(l.FS)
	if err != nil {
		errs = append(errs, err)
	}
	if vulns != nil {
		info.Vulnerabilities = vulns
	}
	out, err := l.Exec.Execute(ctx, "lscpu")
	switch {
	case collector.Absent(err):
	case err != nil && collector.Cancelled(ctx, err):
		return nil, fmt.Errorf("lscpu: %w", err)
	case err != nil:
		errs = append(errs, fmt.Errorf("lscpu: %w", err))
	default:
		applyLscpuToInfo(info, parseLscpu(out))
	}
	return info, errors.Join(errs...)
}

// procCPUInfo has a block of facts for each logical CPU.
const procCPUInfo = "/proc/cpuinfo"

// implementers is the vendor of an ARM "CPU implementer" code.
var implementers = map[uint64]string{
	0x41: "ARM", 0x42: "Broadcom", 0x43: "Cavium", 0x44: "DEC", 0x46: "Fujitsu",
	0x48: "HiSilicon", 0x49: "Infineon", 0x4d: "Motorola/Freescale", 0x4e: "NVIDIA",
	0x50: "APM", 0x51: "Qualcomm", 0x56: "Marvell", 0x61: "Apple", 0x69: "Intel",
	0xc0: "Ampere",
}

// parseCPUInfo is an entry for each logical CPU of /proc/cpuinfo, read as
// gopsutil read it: a block starts at a numbered "processor" line, each
// entry counts as one core, and the speed is the CPU's maximum from
// cpufreq when the kernel has it. A sysfs file of a CPU that is there
// but cannot be read or parsed is an error, and the CPUs are kept with
// it.
func parseCPUInfo(
	fs avfs.VFS,
	raw []byte,
) ([]CPU, error) {
	cpus := []CPU{}
	var cur *CPU
	var index []int
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "processor" || key == "cpu number" {
			n, err := strconv.Atoi(value)
			if err != nil {
				continue
			}
			cpus = append(cpus, CPU{Cores: 1})
			index = append(index, n)
			cur = &cpus[len(cpus)-1]

			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "vendor_id", "vendorId":
			cur.VendorID = value
		case "CPU implementer":
			if v, err := strconv.ParseUint(value, 0, 16); err == nil {
				cur.VendorID = implementers[v]
			}
		case "cpu family":
			cur.Family = value
		case "model", "CPU part":
			cur.ModelID = value
		case "model name", "Model Name", "cpu":
			cur.ModelName = value
		case "stepping", "CPU revision":
			if n, err := strconv.ParseInt(value, 10, 32); err == nil {
				cur.Stepping = int32(n)
			}
		case "cpu MHz":
			if f, err := strconv.ParseFloat(value, 64); err == nil {
				cur.Speed = f
			}
		case "cache size":
			if n, err := strconv.ParseInt(strings.TrimSuffix(value, " KB"), 10, 32); err == nil {
				cur.CacheSize = int32(n)
			}
		case "physical id":
			cur.PhysicalID = value
		case "core id":
			cur.CoreID = value
		case "flags", "Features":
			cur.Flags = strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == ',' })
		}
	}
	var errs []error
	for i := range cpus {
		if err := finishCPU(fs, index[i], &cpus[i]); err != nil {
			errs = append(errs, err)
		}
	}

	return cpus, errors.Join(errs...)
}

// finishCPU fills c from sysfs, for CPU n: its core id when cpuinfo has
// none, and its maximum speed from cpufreq, in kHz, or in Hz on a kernel
// that gives a figure over 9,999 MHz. A file that is not there leaves the
// field as cpuinfo gave it. A file that is there but cannot be read, or a
// speed that is not a number, is an error.
func finishCPU(
	fs avfs.VFS,
	n int,
	c *CPU,
) error {
	dir := "/sys/devices/system/cpu/cpu" + strconv.Itoa(n)
	var errs []error
	if c.CoreID == "" {
		path := dir + "/topology/core_id"
		b, err := fs.ReadFile(path)
		switch {
		case collector.Absent(err):
		case err != nil:
			errs = append(errs, fmt.Errorf("read %s: %w", path, err))
		default:
			c.CoreID = strings.TrimSpace(string(b))
		}
	}
	path := dir + "/cpufreq/cpuinfo_max_freq"
	b, err := fs.ReadFile(path)
	switch {
	case collector.Absent(err):
	case err != nil:
		errs = append(errs, fmt.Errorf("read %s: %w", path, err))
	default:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("parse %s: %w", path, err))

			break
		}
		c.Speed = f / 1000
		if c.Speed > 9999 {
			c.Speed /= 1000
		}
	}

	return errors.Join(errs...)
}

// countStatCPUs is the number of cpuN lines of /proc/stat, the logical
// count when cpuinfo has no numbered processor lines. A /proc/stat that
// is not there gives 0. One that cannot be read is an error.
func countStatCPUs(
	fs avfs.VFS,
) (int, error) {
	b, err := fs.ReadFile("/proc/stat")
	if collector.Absent(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read /proc/stat: %w", err)
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		if len(line) > 3 && strings.HasPrefix(line, "cpu") && line[3] >= '0' && line[3] <= '9' {
			n++
		}
	}

	return n, nil
}
