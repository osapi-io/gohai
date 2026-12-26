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

// Package cpu collects CPU topology, model, feature flags, cache layout,
// NUMA layout, and hardware vulnerability mitigation status.
package cpu

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/avfs/avfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// vulnerabilitiesDir is the sysfs directory whose files enumerate
// per-mitigation status (meltdown, spectre_v1, spectre_v2, mds, l1tf,
// srbds, retbleed, tsx_async_abort, itlb_multihit, ...). Each file's
// basename is the mitigation name and its contents are one line of
// status text.
const vulnerabilitiesDir = "/sys/devices/system/cpu/vulnerabilities"

// Info holds CPU information. Includes aggregate facts (logical count,
// physical cores, socket count), model/feature data from the first CPU
// (assumed homogeneous), per-level cache sizes, NUMA topology, and the
// vulnerability mitigation status map on Linux. Extended fields
// (BIOS identity, frequency range, virtualization, execution modes,
// additional cache levels) come from `lscpu` on Linux to match Ohai's
// full cpu plugin coverage.
type Info struct {
	Count           int               `json:"count"                      doc:"The number of logical CPUs (the threads that the scheduler sees)."`                                   // logical CPU count (OCSF: device.cpu_count)
	Sockets         int               `json:"sockets"                    doc:"The physical packages. macOS: hw.packages. Linux: physical id (x86) or lscpu (other architectures)."` // physical packages
	Cores           int               `json:"cores"                      doc:"The physical cores of all sockets. macOS: hw.physicalcpu. Linux: /proc/cpuinfo or lscpu."`            // physical core count
	ModelName       string            `json:"model_name,omitempty"       doc:"The CPU name that a person can read, from /proc/cpuinfo or sysctl."`                                  // human-readable CPU name
	VendorID        string            `json:"vendor_id,omitempty"        doc:"The CPU vendor ('GenuineIntel', 'AuthenticAMD')."`
	Family          string            `json:"family,omitempty"           doc:"The CPU family number."`
	ModelID         string            `json:"model_id,omitempty"         doc:"The model number in the family."`
	Stepping        int32             `json:"stepping,omitempty"         doc:"The revision of the model."`
	Speed           float64           `json:"speed,omitempty"            doc:"The clock in MHz: the maximum when the OS gives one, else the current clock. Linux: cpufreq cpuinfo_max_freq, then cpu MHz of /proc/cpuinfo. macOS: hw.cpufrequency_max, then hw.cpufrequency. Missing on Apple Silicon."` // MHz: the maximum clock when the OS gives one, else the current clock
	CacheSize       int32             `json:"cache_size,omitempty"       doc:"The cache size in KB of the first logical CPU, from /proc/cpuinfo. One value, Linux only."`                                                                                                                                // KB, of the first logical CPU in /proc/cpuinfo
	Flags           []string          `json:"flags,omitempty"            doc:"The CPU feature flags."`
	Caches          *Caches           `json:"caches,omitempty"           doc:"The size of each CPU cache level, such as l1d and l3, from lscpu. Linux only."`                                  // per-level sizes from lscpu (Linux)
	NUMANodes       map[int][]int     `json:"numa_nodes,omitempty"       doc:"The NUMA node id → the list of CPU indices, from lscpu (Linux)."`                                                // node id → CPU indices (Linux)
	NUMANodesCount  int               `json:"numa_nodes_count,omitempty" doc:"The number of NUMA nodes, from the NUMA node(s): line of lscpu."`                                                // NUMA node count from "NUMA node(s):" line
	Vulnerabilities map[string]string `json:"vulnerabilities,omitempty"  doc:"The status of each mitigation, by its name, from the files of /sys/devices/system/cpu/vulnerabilities (Linux)."` // mitigation → status (Linux)

	// CPU availability (Linux, from lscpu).
	Online  int `json:"online,omitempty"  doc:"The number of online CPUs, from the On-line CPU(s) list: line of lscpu."`
	Offline int `json:"offline,omitempty" doc:"The number of offline CPUs, from the Off-line CPU(s) list: line of lscpu."`

	// BIOS / machine identity (Linux, from lscpu).
	BIOSVendorID  string `json:"bios_vendor_id,omitempty"  doc:"The BIOS vendor, for example 'Dell Inc.', from the BIOS Vendor ID: line of lscpu."`
	BIOSModelName string `json:"bios_model_name,omitempty" doc:"The machine model, from the BIOS Model name: line of lscpu."`
	MachineType   string `json:"machine_type,omitempty"    doc:"The s390x mainframe machine type."` // s390x mainframes

	// Frequency range (Linux, from lscpu). Strings mirror lscpu output
	// (e.g. `3200.0000`); same convention Ohai follows.
	MhzMax     string `json:"mhz_max,omitempty"     doc:"The maximum clock frequency, from lscpu."`
	MhzMin     string `json:"mhz_min,omitempty"     doc:"The minimum clock frequency, from lscpu."`
	MhzDynamic string `json:"mhz_dynamic,omitempty" doc:"The dynamic (current) clock frequency, from lscpu."`
	Bogomips   string `json:"bogomips,omitempty"    doc:"The BogoMIPS value, from lscpu."`

	// Execution mode metadata (Linux, from lscpu).
	Opmodes      []string `json:"opmodes,omitempty"       doc:"The supported operation modes, for example 32-bit and 64-bit."`
	ByteOrder    string   `json:"byte_order,omitempty"    doc:"The endianness that lscpu reports, in lowercase."`
	AddressSizes []string `json:"address_sizes,omitempty" doc:"The physical and virtual address sizes, from lscpu."`

	// Virtualization capabilities (Linux, from lscpu). `HypervisorVendor`
	// is the key signal our virtualization collector would consume when
	// /sys/devices/virtual/misc/kvm is absent (Ohai does the same).
	Virtualization     string `json:"virtualization,omitempty"      doc:"The hardware virtualization capability ('VT-x', 'AMD-V')."`
	VirtualizationType string `json:"virtualization_type,omitempty" doc:"The virtualization type, if the host is a guest ('full', 'para')."`
	HypervisorVendor   string `json:"hypervisor_vendor,omitempty"   doc:"The hypervisor vendor ('KVM', 'VMware'). The virtualization collector can use this signal as a fallback."`
	DispatchingMode    string `json:"dispatching_mode,omitempty"    doc:"The s390x dispatching mode ('horizontal' or 'vertical')."` // s390x

	// CPUs is the per-logical-CPU breakdown. Matters on hybrid-core
	// architectures (Intel Alder Lake P+E, Apple Silicon P+E) where
	// cores genuinely differ. Mirrors Ohai's `cpu["0"]`, `cpu["1"]`,
	// ... entries: one CPU for each processor line in /proc/cpuinfo.
	CPUs []CPU `json:"cpus,omitempty" doc:"The data of each logical CPU. The cores of a hybrid CPU, such as Intel Alder Lake or Apple silicon, can be different."`
}

// CPU is one logical CPU's identity + topology placement. Fields
// align with Ohai's `cpuinfo[current_cpu][...]` assignments in
// parse_cpuinfo. On homogeneous systems every entry is identical
// save PhysicalID / CoreID.
type CPU struct {
	VendorID   string   `json:"vendor_id,omitempty"`
	Family     string   `json:"family,omitempty"`
	ModelID    string   `json:"model_id,omitempty"`
	ModelName  string   `json:"model_name,omitempty"`
	Stepping   int32    `json:"stepping,omitempty"`
	PhysicalID string   `json:"physical_id,omitempty"` // socket index
	CoreID     string   `json:"core_id,omitempty"`     // physical core within socket
	Cores      int32    `json:"cores,omitempty"`       // linux: 1 for each logical CPU, as gopsutil gives it, so a sum is the thread count. macOS: the physical cores
	Speed      float64  `json:"speed,omitempty"`       // MHz: the maximum clock when the OS gives one, else the current clock
	CacheSize  int32    `json:"cache_size,omitempty"`
	Flags      []string `json:"flags,omitempty"`
}

// Caches carries the per-level cache sizes reported by `lscpu`. Strings
// mirror lscpu's output verbatim (e.g. `32 KiB`, `1 MiB`). Ohai does
// the same; keeps units visible without a unit-conversion policy.
type Caches struct {
	L1d string `json:"l1d,omitempty"`
	L1i string `json:"l1i,omitempty"`
	L2  string `json:"l2,omitempty"`
	L2d string `json:"l2d,omitempty"`
	L2i string `json:"l2i,omitempty"`
	L3  string `json:"l3,omitempty"`
	L4  string `json:"l4,omitempty"`
}

// Key is the cpu collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"cpu",
	collector.CategoryHardware,
	collect,
	collector.ContentReads(contentReads),
	collector.Unprivileged(),
)

// collect reads the fact with the variant for the family of src, which reads
// the host through src: its filesystem, its commands and its clock.
func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	if collector.IsDarwin(src) {
		return wire.Wire(newDarwin(), src).Collect(ctx, prior)
	}

	return wire.Wire(newLinux(), src).Collect(ctx, prior)
}

// summarize is the Info of the per-CPU entries cpus and the logical CPU
// count: a socket for each physical id, the physical cores, and the model
// of the first entry. The cores are the distinct (physical id, core id)
// pairs when the entries have core ids, as Linux's do, because each
// logical CPU of a core is an entry. Otherwise they are the sum over the
// entries. A variant overlays what it knows better, such as lscpu's or
// sysctl's counts.
func summarize(
	count int,
	cpus []CPU,
) *Info {
	info := &Info{Count: count, CPUs: cpus}
	sockets := map[string]struct{}{}
	pairs := map[[2]string]struct{}{}
	var cores int32
	for _, c := range cpus {
		sockets[c.PhysicalID] = struct{}{}
		if c.CoreID != "" {
			pairs[[2]string{c.PhysicalID, c.CoreID}] = struct{}{}
		}
		cores += c.Cores
	}
	info.Sockets = len(sockets)
	info.Cores = int(cores)
	if len(pairs) > 0 {
		info.Cores = len(pairs)
	}
	if len(cpus) > 0 {
		c := cpus[0]
		info.ModelName, info.VendorID = c.ModelName, c.VendorID
		info.Family, info.ModelID, info.Stepping = c.Family, c.ModelID, c.Stepping
		info.Speed, info.CacheSize, info.Flags = c.Speed, c.CacheSize, c.Flags
	}

	return info
}

// readVulnerabilities walks /sys/devices/system/cpu/vulnerabilities/
// via the injected avfs and returns a mitigation-name to status map.
// A missing directory yields nil. Most modern Linux kernels have it,
// but containers / stripped /sys do not, and an absent directory is
// not an error. A directory or file that exists and cannot be read is
// an error.
func readVulnerabilities(
	fs avfs.VFS,
) (map[string]string, error) {
	entries, err := fs.ReadDir(vulnerabilitiesDir)
	if collector.Absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", vulnerabilitiesDir, err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		path := vulnerabilitiesDir + "/" + e.Name()
		b, err := fs.ReadFile(path)
		if collector.Absent(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		out[e.Name()] = strings.TrimSpace(string(b))
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// lscpuSummary holds the fields we care about from `lscpu` output.
// Populated by parseLscpu; consumed by the per-OS Collect layering.
type lscpuSummary struct {
	architecture    string
	sockets         int
	coresPerSocket  int
	threadsPerCore  int
	socketsPerBook  int
	booksPerDrawer  int
	drawers         int
	caches          Caches
	numaNodes       map[int][]int
	numaNodesCount  int
	cpusOnline      int
	cpusOffline     int
	haveLscpuLayout bool // true once any of the topology fields was parsed

	// Additional flat fields, merged onto Info verbatim.
	biosVendorID       string
	biosModelName      string
	machineType        string
	modelName          string
	mhzMax             string
	mhzMin             string
	mhzDynamic         string
	bogomips           string
	cpuOpmodes         []string
	byteOrder          string
	addressSizes       []string
	virtualization     string
	virtualizationType string
	hypervisorVendor   string
	dispatchingMode    string
}

// parseLscpu parses `lscpu` line-oriented output. Mirrors the key set
// Ohai's parse_lscpu uses, trimmed to what our Info surfaces:
//
//   - Architecture (triggers s390x / ppc64le count-override path)
//   - Socket(s), Core(s) per socket, Thread(s) per core
//   - Socket(s) per book, Book(s) per drawer, Drawer(s) (s390x)
//   - L1d / L1i / L2 / L3 cache
//   - NUMA node<N> CPU(s): the CPU index list of each node
//
// Line format is `Field:\s+Value`. Unrecognized fields are ignored.
func parseLscpu(
	out []byte,
) lscpuSummary {
	s := lscpuSummary{numaNodes: map[int][]int{}}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		// key: value (value starts at first non-space after the colon)
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if val == "" {
			continue
		}
		switch {
		case key == "Architecture":
			s.architecture = val
			s.haveLscpuLayout = true
		case key == "Socket(s)":
			s.sockets = atoi(val)
			s.haveLscpuLayout = true
		case key == "Core(s) per socket", key == "Core(s) per cluster":
			s.coresPerSocket = atoi(val)
			s.haveLscpuLayout = true
		case key == "Thread(s) per core":
			s.threadsPerCore = atoi(val)
			s.haveLscpuLayout = true
		case key == "Socket(s) per book":
			s.socketsPerBook = atoi(val)
			s.haveLscpuLayout = true
		case key == "Book(s) per drawer":
			s.booksPerDrawer = atoi(val)
			s.haveLscpuLayout = true
		case key == "Drawer(s)":
			s.drawers = atoi(val)
			s.haveLscpuLayout = true
		case key == "L1d cache":
			s.caches.L1d = val
		case key == "L1i cache":
			s.caches.L1i = val
		case key == "L2 cache":
			s.caches.L2 = val
		case key == "L2d cache":
			s.caches.L2d = val
		case key == "L2i cache":
			s.caches.L2i = val
		case key == "L3 cache":
			s.caches.L3 = val
		case key == "L4 cache":
			s.caches.L4 = val
		case key == "NUMA node(s)":
			s.numaNodesCount = atoi(val)
		case key == "On-line CPU(s) list":
			s.cpusOnline = len(parseCPURange(val))
		case key == "Off-line CPU(s) list":
			s.cpusOffline = len(parseCPURange(val))
		case key == "BIOS Vendor ID":
			s.biosVendorID = val
		case key == "BIOS Model name":
			s.biosModelName = val
		case key == "Model name":
			s.modelName = val
		case key == "Machine type":
			s.machineType = val
		case key == "CPU max MHz":
			s.mhzMax = val
		case key == "CPU min MHz":
			s.mhzMin = val
		case key == "CPU dynamic MHz":
			s.mhzDynamic = val
		case key == "BogoMIPS":
			s.bogomips = val
		case key == "CPU op-mode(s)":
			s.cpuOpmodes = splitCSV(val)
		case key == "Byte Order":
			s.byteOrder = strings.ToLower(val)
		case key == "Address sizes":
			s.addressSizes = splitCSV(val)
		case key == "Virtualization":
			s.virtualization = val
		case key == "Virtualization type":
			s.virtualizationType = val
		case key == "Hypervisor vendor":
			s.hypervisorVendor = val
		case key == "Dispatching mode":
			s.dispatchingMode = val
		case strings.HasPrefix(key, "NUMA node") && strings.HasSuffix(key, "CPU(s)"):
			// "NUMA node0 CPU(s)" → node 0
			mid := strings.TrimPrefix(key, "NUMA node")
			mid = strings.TrimSuffix(mid, " CPU(s)")
			mid = strings.TrimSpace(mid)
			// A node whose CPU list does not parse is left out, not given a
			// null list.
			if node, err := strconv.Atoi(mid); err == nil {
				if cpus := parseCPURange(val); cpus != nil {
					s.numaNodes[node] = cpus
				}
			}
		}
	}
	if len(s.numaNodes) == 0 {
		s.numaNodes = nil
	}
	return s
}

// atoi is the integer of an lscpu value, or 0 when the value is not one,
// as lscpu prints "-" for a count it does not know. 0 is the "unset" that
// callers rely on.
func atoi(
	v string,
) int {
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}

	return n
}

// splitCSV splits a comma-separated lscpu value ("32-bit, 64-bit",
// "48 bits physical, 48 bits virtual") into trimmed tokens. Empty
// entries are dropped; fully-empty input returns nil.
func splitCSV(
	v string,
) []string {
	out := []string{}
	for _, part := range strings.Split(v, ",") {
		t := strings.TrimSpace(part)
		if t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseCPURange converts an lscpu-style CPU list like `0-3,8,10-11`
// into a sorted []int of CPU indices. Returns nil on malformed input
// rather than partial results: a NUMA node with an unparseable CPU list
// is reported as absent rather than half-populated.
func parseCPURange(
	v string,
) []int {
	out := []int{}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || lo > hi {
				return nil
			}
			for i := lo; i <= hi; i++ {
				out = append(out, i)
			}
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Ints(out)
	return out
}

// applyLscpuToInfo merges a parsed lscpu summary into the Info built
// from /proc/cpuinfo. Caches and NUMANodes are always surfaced when
// lscpu provides them. The model name fills one that /proc/cpuinfo does
// not have, as on arm64. The physical cores are Socket(s) times Core(s)
// per socket when lscpu gives both. On s390x and ppc64le, where
// /proc/cpuinfo mis-counts, lscpu also gives the socket and logical CPU
// counts.
func applyLscpuToInfo(
	info *Info,
	s lscpuSummary,
) {
	if s.caches != (Caches{}) {
		c := s.caches
		info.Caches = &c
	}
	if len(s.numaNodes) > 0 {
		info.NUMANodes = s.numaNodes
	}
	if s.numaNodesCount > 0 {
		info.NUMANodesCount = s.numaNodesCount
	}
	if s.cpusOnline > 0 {
		info.Online = s.cpusOnline
	}
	if s.cpusOffline > 0 {
		info.Offline = s.cpusOffline
	}
	info.BIOSVendorID = s.biosVendorID
	info.BIOSModelName = s.biosModelName
	info.MachineType = s.machineType
	info.MhzMax = s.mhzMax
	info.MhzMin = s.mhzMin
	info.MhzDynamic = s.mhzDynamic
	info.Bogomips = s.bogomips
	info.Opmodes = s.cpuOpmodes
	info.ByteOrder = s.byteOrder
	info.AddressSizes = s.addressSizes
	info.Virtualization = s.virtualization
	info.VirtualizationType = s.virtualizationType
	info.HypervisorVendor = s.hypervisorVendor
	info.DispatchingMode = s.dispatchingMode
	if info.ModelName == "" {
		info.ModelName = s.modelName
	}
	if !s.haveLscpuLayout {
		return
	}
	switch s.architecture {
	case "s390x":
		// total = sockets_per_book * cores_per_socket * threads_per_core * books_per_drawer * drawers
		total := nonZero(s.socketsPerBook) *
			nonZero(s.coresPerSocket) *
			nonZero(s.threadsPerCore) *
			nonZero(s.booksPerDrawer) *
			nonZero(s.drawers)
		cores := nonZero(s.socketsPerBook) *
			nonZero(s.coresPerSocket) *
			nonZero(s.booksPerDrawer) *
			nonZero(s.drawers)
		if total > 0 {
			info.Count = total
		}
		if cores > 0 {
			info.Cores = cores
		}
		if s.socketsPerBook > 0 {
			info.Sockets = s.socketsPerBook
		}
	case "ppc64le":
		// total = sockets * cores_per_socket * threads_per_core
		total := nonZero(s.sockets) *
			nonZero(s.coresPerSocket) *
			nonZero(s.threadsPerCore)
		cores := nonZero(s.sockets) * nonZero(s.coresPerSocket)
		if total > 0 {
			info.Count = total
		}
		if cores > 0 {
			info.Cores = cores
		}
		if s.sockets > 0 {
			info.Sockets = s.sockets
		}
	default:
		if s.sockets > 0 && s.coresPerSocket > 0 {
			info.Cores = s.sockets * s.coresPerSocket
		}
	}
}

// nonZero returns n if n > 0, else 1. Used for the arch-override
// multiplications where a missing factor should not zero out the
// whole result. Ohai uses the same 1-identity trick.
func nonZero(
	n int,
) int {
	if n > 0 {
		return n
	}
	return 1
}

// contentReads are the reads of the variant for platform on a host with
// content, past what it reads on the empty host.
func contentReads(
	platform string,
) collector.Reads {
	if platform == family.Darwin {
		return darwinContentReads()
	}

	return linuxContentReads()
}
