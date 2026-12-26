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

// Package memory reports system memory totals, usage buckets, kernel
// allocations, page-cache state, and hugepages / DirectMap layout on
// linux; on macOS it adds the wired / speculative / compressed buckets
// that the Darwin VM reports. Consumers use the full picture to size
// workloads, debug OOM/overcommit events, detect kernel leaks (Slab
// growth), and audit hugepages configuration for databases or DPDK.
package memory

import (
	"context"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/wire"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds memory usage data. Values are native bytes; Ohai emits
// kB-suffixed strings, we chose bytes for Go ergonomics. Linux-only
// fields stay zero on macOS and vice versa, because the struct is the union.
type Info struct {
	// Core totals (both platforms).
	Total       uint64  `json:"total"                  doc:"The total physical memory in bytes."`
	Available   uint64  `json:"available,omitempty"    doc:"The memory that is available for new allocations."`
	Used        uint64  `json:"used,omitempty"         doc:"The used memory in bytes."`
	UsedPercent float64 `json:"used_percent,omitempty" doc:"The percent of total that is used (0 to 100)."`
	Free        uint64  `json:"free,omitempty"         doc:"The free memory in bytes."`

	// LRU buckets. macOS populates Active / Inactive / Wired from
	// vm_stat; Linux populates them, and the finer anon/file splits,
	// from /proc/meminfo.
	Active       uint64 `json:"active,omitempty"        doc:"The active LRU pages, in bytes."`
	Inactive     uint64 `json:"inactive,omitempty"      doc:"The inactive LRU pages, in bytes."`
	ActiveAnon   uint64 `json:"active_anon,omitempty"   doc:"The active anonymous pages (Linux)."`
	InactiveAnon uint64 `json:"inactive_anon,omitempty" doc:"The inactive anonymous pages (Linux)."`
	ActiveFile   uint64 `json:"active_file,omitempty"   doc:"The active pages that a file backs (Linux)."`
	InactiveFile uint64 `json:"inactive_file,omitempty" doc:"The inactive pages that a file backs (Linux)."`
	Unevictable  uint64 `json:"unevictable,omitempty"   doc:"The pages that the kernel cannot evict, for example mlock and ramfs (Linux)."`

	// macOS-specific buckets, parsed from vm_stat.
	Wired       uint64 `json:"wired,omitempty"       doc:"The pages that cannot go to swap. This is the primary signal on macOS. On Linux, 0."`
	Speculative uint64 `json:"speculative,omitempty" doc:"The macOS speculative pages, a cache similar to prefetch. On Linux, 0."`
	Compressed  uint64 `json:"compressed,omitempty"  doc:"The macOS memory in the compressor. On Linux, 0."`

	// Page-cache / writeback state.
	Buffers      uint64 `json:"buffers,omitempty"       doc:"The block-layer buffers (Linux)."`
	Cached       uint64 `json:"cached,omitempty"        doc:"The page cache (Linux)."`
	Dirty        uint64 `json:"dirty,omitempty"         doc:"The pages that wait for writeback."`
	WriteBack    uint64 `json:"writeback,omitempty"     doc:"The pages that the kernel writes back now."`
	WriteBackTmp uint64 `json:"writeback_tmp,omitempty" doc:"The temporary writeback memory that FUSE uses."`
	Shared       uint64 `json:"shared,omitempty"        doc:"The shared memory (tmpfs and SysV shm)."`
	Mapped       uint64 `json:"mapped,omitempty"        doc:"The pages that mmap maps."`

	// Kernel allocations.
	Slab         uint64 `json:"slab,omitempty"          doc:"The total memory of the slab allocator."`
	SReclaimable uint64 `json:"s_reclaimable,omitempty" doc:"The slab memory that the kernel can reclaim."`
	SUnreclaim   uint64 `json:"s_unreclaim,omitempty"   doc:"The slab memory that the kernel cannot reclaim."`
	KReclaimable uint64 `json:"k_reclaimable,omitempty" doc:"Other kernel memory that the kernel can reclaim (Linux)."`
	PageTables   uint64 `json:"page_tables,omitempty"   doc:"The page-table allocations."`
	KernelStack  uint64 `json:"kernel_stack,omitempty"  doc:"The kernel stack allocations (Linux)."`
	PerCPU       uint64 `json:"percpu,omitempty"        doc:"The allocations for each CPU (Linux)."`

	// 32-bit legacy high/low memory split (HighTotal > 0 only on
	// 32-bit kernels with >4GB RAM; parsed for Ohai parity. On 64-bit
	// kernels these stay zero).
	HighTotal uint64 `json:"high_total,omitempty" doc:"The total high memory of a 32-bit kernel. Zero on 64-bit."`
	HighFree  uint64 `json:"high_free,omitempty"  doc:"The free high memory of a 32-bit kernel. Zero on 64-bit."`
	LowTotal  uint64 `json:"low_total,omitempty"  doc:"The total low memory of a 32-bit kernel. Zero on 64-bit."`
	LowFree   uint64 `json:"low_free,omitempty"   doc:"The free low memory of a 32-bit kernel. Zero on 64-bit."`

	// NFS and legacy DMA bounce buffers.
	NFSUnstable uint64 `json:"nfs_unstable,omitempty" doc:"The NFS pages that wait for a commit to the server."`
	Bounce      uint64 `json:"bounce,omitempty"       doc:"The bounce-buffer memory (legacy DMA)."`

	// Anonymous + shared (Linux-specific splits from /proc/meminfo).
	AnonPages uint64 `json:"anon_pages,omitempty" doc:"The anonymous pages, which no file backs (Linux)."`
	Shmem     uint64 `json:"shmem,omitempty"      doc:"The shared memory (tmpfs and SysV shm) (Linux)."`

	// DirectMap: size of physical memory covered by each page-table
	// granularity (4k / 2M / 1G). Populated from /proc/meminfo.
	DirectMap *DirectMap `json:"direct_map,omitempty" doc:"The physical memory that each page size of the page table maps: 4k, 2M and 1G, from /proc/meminfo. Linux only."`

	// Commit accounting.
	CommitLimit uint64 `json:"commit_limit,omitempty" doc:"The overcommit limit."`
	CommittedAS uint64 `json:"committed_as,omitempty" doc:"The committed address space."`

	// Vmalloc arena.
	VmallocTotal uint64 `json:"vmalloc_total,omitempty" doc:"The size of the vmalloc area."`
	VmallocUsed  uint64 `json:"vmalloc_used,omitempty"  doc:"The vmalloc memory in use."`
	VmallocChunk uint64 `json:"vmalloc_chunk,omitempty" doc:"The largest free vmalloc chunk."`

	// Hugepages.
	HugePages *Hugepages `json:"hugepages,omitempty" doc:"The huge pages of the host, from /proc/meminfo."`

	// Swap.
	Swap *Swap `json:"swap,omitempty" doc:"The swap space of the host."`
}

// Hugepages holds the hugepage-configuration picture as reported by
// `/proc/meminfo`. Populated only when any hugepage field is present
// (kernels without hugepages support skip this cleanly).
type Hugepages struct {
	Total         uint64 `json:"total"`                    // HugePages_Total
	Free          uint64 `json:"free,omitempty"`           // HugePages_Free
	Reserved      uint64 `json:"reserved,omitempty"`       // HugePages_Rsvd
	Surplus       uint64 `json:"surplus,omitempty"`        // HugePages_Surp
	Size          uint64 `json:"size,omitempty"`           // Hugepagesize
	AnonHugePages uint64 `json:"anon_hugepages,omitempty"` // AnonHugePages
	Hugetlb       uint64 `json:"hugetlb,omitempty"`        // Hugetlb (total hugepage memory)
}

// DirectMap reports the physical memory covered by each page-table
// granularity. Populated on Linux from /proc/meminfo.
type DirectMap struct {
	Map4k uint64 `json:"map_4k,omitempty"`
	Map2M uint64 `json:"map_2m,omitempty"`
	Map1G uint64 `json:"map_1g,omitempty"`
}

// Swap holds swap memory usage.
type Swap struct {
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Free        uint64  `json:"free"`
	UsedPercent float64 `json:"used_percent,omitempty"`
	Cached      uint64  `json:"cached,omitempty"` // SwapCached (Linux)
}

// Key is the memory collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
	"memory",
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

// contentReads are the reads of the variant for platform on a host with
// content, past what it reads on the empty host.
func contentReads(
	platform string,
) collector.Reads {
	if platform != family.Darwin {
		return collector.Reads{}
	}

	return darwinContentReads()
}
