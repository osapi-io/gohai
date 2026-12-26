# Memory

> **Status:** Implemented ✅

## Description

On Linux, the collector reports the system memory totals, the usage buckets, the
kernel allocations, the page-cache state and the hugepages layout. On macOS, it
adds the `wired`, `speculative` and `compressed` buckets that the Darwin VM
reports. Consumers use this data for these tasks:

- to size workloads
- to debug OOM and overcommit events
- to find kernel leaks (Slab growth)
- to audit the hugepages configuration for databases or DPDK workloads

All fields with a byte value are in **native bytes**. Ohai reports strings with
a kB suffix (`"total": "16384000kB"`). gohai uses bytes because they are easier
to use in Go. This is an intentional difference in shape, not a difference in
how the collector gets the data.

Consumers use this data to:

- Select in-memory cache sizes in proportion to the host RAM.
- Send an alert when `used_percent` goes above a threshold.
- Find swap pressure: a non-zero `swap.used` on hosts that must not swap.
- Compare the growth of kernel memory (Slab, PageTables) with leaks.
- Audit the hugepages configuration for DPDK, Java and database workloads.
- On Apple Silicon, monitor the `compressed` memory pressure as the primary
  signal. macOS uses the compressor much.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field           | Type                | Description                                                                                                    |
| --------------- | ------------------- | -------------------------------------------------------------------------------------------------------------- |
| `total`         | `uint64`            | The total physical memory in bytes.                                                                            |
| `available`     | `uint64`            | The memory that is available for new allocations.                                                              |
| `used`          | `uint64`            | The used memory in bytes.                                                                                      |
| `used_percent`  | `float64`           | The percent of total that is used (0 to 100).                                                                  |
| `free`          | `uint64`            | The free memory in bytes.                                                                                      |
| `active`        | `uint64`            | The active LRU pages, in bytes.                                                                                |
| `inactive`      | `uint64`            | The inactive LRU pages, in bytes.                                                                              |
| `active_anon`   | `uint64`            | The active anonymous pages (Linux).                                                                            |
| `inactive_anon` | `uint64`            | The inactive anonymous pages (Linux).                                                                          |
| `active_file`   | `uint64`            | The active pages that a file backs (Linux).                                                                    |
| `inactive_file` | `uint64`            | The inactive pages that a file backs (Linux).                                                                  |
| `unevictable`   | `uint64`            | The pages that the kernel cannot evict, for example mlock and ramfs (Linux).                                   |
| `wired`         | `uint64`            | The pages that cannot go to swap. This is the primary signal on macOS. On Linux, 0.                            |
| `speculative`   | `uint64`            | The macOS speculative pages, a cache similar to prefetch. On Linux, 0.                                         |
| `compressed`    | `uint64`            | The macOS memory in the compressor. On Linux, 0.                                                               |
| `buffers`       | `uint64`            | The block-layer buffers (Linux).                                                                               |
| `cached`        | `uint64`            | The page cache (Linux).                                                                                        |
| `dirty`         | `uint64`            | The pages that wait for writeback.                                                                             |
| `writeback`     | `uint64`            | The pages that the kernel writes back now.                                                                     |
| `writeback_tmp` | `uint64`            | The temporary writeback memory that FUSE uses.                                                                 |
| `shared`        | `uint64`            | The shared memory (tmpfs and SysV shm).                                                                        |
| `mapped`        | `uint64`            | The pages that mmap maps.                                                                                      |
| `slab`          | `uint64`            | The total memory of the slab allocator.                                                                        |
| `s_reclaimable` | `uint64`            | The slab memory that the kernel can reclaim.                                                                   |
| `s_unreclaim`   | `uint64`            | The slab memory that the kernel cannot reclaim.                                                                |
| `k_reclaimable` | `uint64`            | Other kernel memory that the kernel can reclaim (Linux).                                                       |
| `page_tables`   | `uint64`            | The page-table allocations.                                                                                    |
| `kernel_stack`  | `uint64`            | The kernel stack allocations (Linux).                                                                          |
| `percpu`        | `uint64`            | The allocations for each CPU (Linux).                                                                          |
| `high_total`    | `uint64`            | The total high memory of a 32-bit kernel. Zero on 64-bit.                                                      |
| `high_free`     | `uint64`            | The free high memory of a 32-bit kernel. Zero on 64-bit.                                                       |
| `low_total`     | `uint64`            | The total low memory of a 32-bit kernel. Zero on 64-bit.                                                       |
| `low_free`      | `uint64`            | The free low memory of a 32-bit kernel. Zero on 64-bit.                                                        |
| `nfs_unstable`  | `uint64`            | The NFS pages that wait for a commit to the server.                                                            |
| `bounce`        | `uint64`            | The bounce-buffer memory (legacy DMA).                                                                         |
| `anon_pages`    | `uint64`            | The anonymous pages, which no file backs (Linux).                                                              |
| `shmem`         | `uint64`            | The shared memory (tmpfs and SysV shm) (Linux).                                                                |
| `direct_map`    | `*memory.DirectMap` | The physical memory that each page size of the page table maps: 4k, 2M and 1G, from /proc/meminfo. Linux only. |
| `commit_limit`  | `uint64`            | The overcommit limit.                                                                                          |
| `committed_as`  | `uint64`            | The committed address space.                                                                                   |
| `vmalloc_total` | `uint64`            | The size of the vmalloc area.                                                                                  |
| `vmalloc_used`  | `uint64`            | The vmalloc memory in use.                                                                                     |
| `vmalloc_chunk` | `uint64`            | The largest free vmalloc chunk.                                                                                |
| `hugepages`     | `*memory.Hugepages` | The huge pages of the host, from /proc/meminfo.                                                                |
| `swap`          | `*memory.Swap`      | The swap space of the host.                                                                                    |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `total`: `device.hw_info.ram_size`, in MB.

Each row of the next table is a field inside a field of the table above.

| Field                      | Type    | Description                                       | Schema mapping            |
| -------------------------- | ------- | ------------------------------------------------- | ------------------------- |
| `hugepages.total`          | uint64  | `HugePages_Total`, the configured pages.          | No direct schema mapping. |
| `hugepages.free`           | uint64  | `HugePages_Free`.                                 | No direct schema mapping. |
| `hugepages.reserved`       | uint64  | `HugePages_Rsvd`.                                 | No direct schema mapping. |
| `hugepages.surplus`        | uint64  | `HugePages_Surp`.                                 | No direct schema mapping. |
| `hugepages.size`           | uint64  | `Hugepagesize` in bytes.                          | No direct schema mapping. |
| `hugepages.anon_hugepages` | uint64  | `AnonHugePages`.                                  | No direct schema mapping. |
| `hugepages.hugetlb`        | uint64  | `Hugetlb`, the total memory in hugepages (Linux). | No direct schema mapping. |
| `direct_map.map_4k`        | uint64  | The physical memory that 4k pages map (Linux).    | No direct schema mapping. |
| `direct_map.map_2m`        | uint64  | The physical memory that 2M pages map (Linux).    | No direct schema mapping. |
| `direct_map.map_1g`        | uint64  | The physical memory that 1G pages map (Linux).    | No direct schema mapping. |
| `swap.total`               | uint64  | The total swap. Omitted when there is no swap.    | No direct schema mapping. |
| `swap.used`                | uint64  | The used swap.                                    | No direct schema mapping. |
| `swap.free`                | uint64  | The free swap.                                    | No direct schema mapping. |
| `swap.used_percent`        | float64 | The percent of swap that is used.                 | No direct schema mapping. |
| `swap.cached`              | uint64  | `SwapCached` from `/proc/meminfo` (Linux).        | No direct schema mapping. |

## Platform support

| Platform | Supported                        |
| -------- | -------------------------------- |
| Linux    | ✅ (`/proc/meminfo`, 40+ fields) |
| macOS    | ✅ (`sysctl` and `vm_stat`)      |

## Example output

### Linux

```json
{
  "memory": {
    "total": 16777216000,
    "available": 9437184000,
    "used": 6710886400,
    "used_percent": 40.0,
    "free": 629145600,
    "active": 4000000000,
    "inactive": 2000000000,
    "buffers": 134217728,
    "cached": 8053063680,
    "dirty": 1048576,
    "slab": 268435456,
    "s_reclaimable": 201326592,
    "s_unreclaim": 67108864,
    "page_tables": 16777216,
    "commit_limit": 10485760000,
    "committed_as": 6500000000,
    "hugepages": {
      "total": 512,
      "free": 512,
      "size": 2097152
    },
    "swap": {
      "total": 2147483648,
      "used": 0,
      "free": 2147483648,
      "used_percent": 0.0,
      "cached": 0
    }
  }
}
```

### macOS (Apple Silicon)

```json
{
  "memory": {
    "total": 17179869184,
    "available": 6442450944,
    "used": 10737418240,
    "used_percent": 62.5,
    "free": 2147483648,
    "active": 5000000000,
    "inactive": 2000000000,
    "wired": 3000000000,
    "speculative": 134217728,
    "compressed": 402653184
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("memory"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

m := facts.Memory
fmt.Printf("%.1f%% of %d GiB used\n", m.UsedPercent, m.Total/(1<<30))
if m.Swap != nil && m.Swap.Used > 0 {
    log.Println("swap in use")
}
if m.Compressed > 0 {
    fmt.Printf("macOS compressor holds %d MiB\n", m.Compressed/(1<<20))
}
```

## Enable/disable

```bash
gohai collect --collector.memory      # enable (default)
gohai collect --no-collector.memory   # disable
```

## Dependencies

None.

## Data sources

Ohai's `linux/memory.rb` reads `/proc/meminfo` line by line and reports each
field. gohai reads the same file in the same way. The two report the same
fields: total, free, available, buffers, cached, active, inactive, swap,
hugepages, directmap, and all detail fields of `/proc/meminfo`.

On Linux:

1. The collector reads each line of `/proc/meminfo` through its filesystem. The
   kernel reports the values in kB. The collector multiplies them by 1024 to
   report bytes.
2. Some fields are calculated, with the arithmetic that gohai had before it read
   the file itself:
   - `cached` is `Cached` plus `SReclaimable`.
   - `available` is `MemAvailable`. On a kernel older than 3.14, which has no
     `MemAvailable`, it is `cached` plus `free`.
   - `used` is `total` minus `available`.
3. `SwapTotal`, `SwapFree` and `SwapCached` give the `swap.*` fields.
4. The collector sets `hugepages.*` only when one or more hugepage fields are
   there. On kernels without hugepages support, the collector skips it with no
   error.

On macOS:

1. `sysctl -n hw.memsize` gives `total`. If it fails, the collector gives an
   error.
2. `vm_stat` gives the page counts. The collector parses the
   `page size of N bytes` header on the first line. The page size is 4096 on
   Intel and 16384 on Apple Silicon. Each line after it has the form
   `Pages <label>: <int>.`. The collector multiplies the pages by the page size
   to get a byte count:
   - `free`, `active`, `inactive` and `wired`.
   - `available` is free plus inactive, and `used` is `total` minus `available`.
   - `speculative`, from `Pages speculative`. This cache class is specific to
     macOS. Linux has no equivalent.
   - `compressed`, from `Pages stored in compressor`. Apple Silicon uses the
     compressor much.
3. `sysctl -n vm.swapusage` gives the `swap.*` fields.
4. If `vm_stat` or `vm.swapusage` fails, the collector gives an error. Zero
   fields would show a host with no free memory or no swap.

## Backing library

None. The collector reads `/proc` through its filesystem, and runs `sysctl` and
`vm_stat` through its command runner.
