# Cgroup

> **Status:** Implemented ✅

## Description

The collector reports the control groups (cgroups) of a Linux host. A limit on
the memory, the CPU or the I/O of a service is a setting of its cgroup. Thus a
caller reads this collector before it sets a limit:

- `version` tells which files hold the limits: `v2`, `v1`, or `hybrid`. A hybrid
  host has the v1 hierarchies of systemd, and an empty v2 hierarchy under
  `/sys/fs/cgroup/unified`.
- `controllers` tells which limits the kernel can enforce. A limit of memory
  needs `memory`, and a limit of I/O needs `io` on v2 or `blkio` on v1.
- `systemd_version` tells which settings of a unit systemd takes. A newer
  setting needs a newer systemd, and RHEL 8 has systemd 239.
- `pressure` tells whether the host is short of the CPU, the memory or the I/O
  now, from the pressure stall information (PSI) of the kernel.
- `slices` tells how much each top-level systemd slice uses, such as
  `system.slice`, `user.slice` and `osapi.slice`. A limit of a slice is then a
  value that the slice can keep.
- `io_cost` tells on which devices an I/O weight has an effect with each
  scheduler. With no `io_cost`, an I/O weight needs the BFQ scheduler.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field             | Type                      | Description                                                                                                                                                                                                                                                    |
| ----------------- | ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `version`         | `string`                  | The cgroup version of the host: v1, v2 or hybrid. A hybrid host has the v1 controllers and an empty v2 hierarchy.                                                                                                                                              |
| `controllers`     | `[]string`                | The controllers that a limit can use: on v2 those of /sys/fs/cgroup/cgroup.controllers, on v1 and hybrid those that /proc/cgroups gives a v1 hierarchy.                                                                                                        |
| `systemd_version` | `int`                     | The version of systemd, such as 255, from systemctl --version. It is absent on a host with no systemctl.                                                                                                                                                       |
| `pressure`        | `*cgroup.Pressure`        | The pressure stall information of the host, from /proc/pressure. It is absent when the kernel has no PSI.                                                                                                                                                      |
| `slices`          | `map[string]cgroup.Slice` | The use of each top-level systemd slice, such as system.slice, by its name: its memory, its tasks, its CPU time and its IO on each device.                                                                                                                     |
| `io_cost`         | `[]string`                | Each device, by its major:minor such as 253:0, on which io.cost of the root is on, from /sys/fs/cgroup/io.cost.qos. With io.cost, the IO weight of a group has an effect with each scheduler. Absent on cgroup v1 and hybrid, and on a kernel with no io.cost. |

<!-- END fields -->

Each row of the next table is a field inside a field of the table above. The
`cpu`, `memory` and `io` of `pressure` have the same fields. A value of a slice
that the host does not give is absent: for example, the memory of a slice when
the memory controller is not on.

| Field                            | Type                | Description                                                                                                                                     |
| -------------------------------- | ------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `pressure.cpu`                   | `object`            | The pressure of the CPU, from `/proc/pressure/cpu`.                                                                                             |
| `pressure.memory`                | `object`            | The pressure of the memory, from `/proc/pressure/memory`.                                                                                       |
| `pressure.io`                    | `object`            | The pressure of the I/O, from `/proc/pressure/io`.                                                                                              |
| `pressure.cpu.some`              | `object`            | The time in which at least one task stalled on the resource.                                                                                    |
| `pressure.cpu.full`              | `object`            | The time in which each task that is not idle stalled. A kernel before 5.13 has no `full` for `cpu`.                                             |
| `pressure.cpu.some.avg10`        | `float64`           | The percent of the last 10 seconds in which the tasks stalled.                                                                                  |
| `pressure.cpu.some.avg60`        | `float64`           | The percent of the last 60 seconds in which the tasks stalled.                                                                                  |
| `pressure.cpu.some.avg300`       | `float64`           | The percent of the last 300 seconds in which the tasks stalled.                                                                                 |
| `pressure.cpu.some.total`        | `uint64`            | The total time of the stalls since the boot, in microseconds.                                                                                   |
| `slices[].memory_current`        | `*uint64`           | The memory of the slice and the groups under it, in bytes, from `memory.current`, or `memory.usage_in_bytes` on v1.                             |
| `slices[].memory_peak`           | `*uint64`           | The largest memory of the slice, in bytes, from `memory.peak`, or `memory.max_usage_in_bytes` on v1. A kernel before 5.19 has no `memory.peak`. |
| `slices[].pids_current`          | `*uint64`           | The tasks of the slice and the groups under it, from `pids.current`. It is absent when the `pids` controller is not on.                         |
| `slices[].cpu_usage_usec`        | `*uint64`           | The CPU time of the slice, in microseconds, from `usage_usec` of `cpu.stat`, or `cpuacct.usage` on v1.                                          |
| `slices[].io`                    | `map[string]IOStat` | The I/O of the slice on each device, by the `major:minor` of the device, such as `253:0`.                                                       |
| `slices[].io[].rbytes`, `wbytes` | `uint64`            | The bytes that the slice read and wrote.                                                                                                        |
| `slices[].io[].rios`, `wios`     | `uint64`            | The read and the write operations.                                                                                                              |
| `slices[].io[].dbytes`, `dios`   | `*uint64`           | The bytes and the operations that the slice discarded. A kernel before 4.19 has no discard.                                                     |

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field. Each field is a gohai convention, because OCSF and OpenTelemetry
have no cgroup object.

## Platform support

| Platform | Supported        |
| -------- | ---------------- |
| Linux    | ✅               |
| macOS    | nil (no cgroups) |

macOS has no cgroups. The Darwin variant gives no fact, with the status
`unsupported`.

## Example output

```json
{
  "cgroup": {
    "version": "v2",
    "controllers": ["cpuset", "cpu", "io", "memory", "hugetlb", "pids", "rdma", "misc"],
    "systemd_version": 257,
    "pressure": {
      "cpu": {
        "some": {"avg10": 0.11, "avg60": 0.16, "avg300": 0.2, "total": 30230915},
        "full": {"avg10": 0, "avg60": 0, "avg300": 0, "total": 0}
      },
      "memory": {
        "some": {"avg10": 0, "avg60": 0, "avg300": 0, "total": 6},
        "full": {"avg10": 0, "avg60": 0, "avg300": 0, "total": 6}
      },
      "io": {
        "some": {"avg10": 0, "avg60": 0, "avg300": 0, "total": 7691448},
        "full": {"avg10": 0, "avg60": 0, "avg300": 0, "total": 7247630}
      }
    },
    "slices": {
      "system.slice": {
        "memory_current": 509767680,
        "memory_peak": 827068416,
        "cpu_usage_usec": 122469319,
        "io": {
          "254:0": {"rbytes": 407075840, "wbytes": 59650560, "rios": 6588, "wios": 11579, "dbytes": 0, "dios": 0}
        }
      },
      "user.slice": {
        "memory_current": 88047616,
        "memory_peak": 338235392,
        "cpu_usage_usec": 6749827,
        "io": {
          "254:0": {"rbytes": 4165632, "wbytes": 70733824, "rios": 149, "wios": 93, "dbytes": 0, "dios": 0}
        }
      }
    }
  }
}
```

## SDK usage

```go
import (
    "context"
    "fmt"
    "log"

    "github.com/osapi-io/gohai/pkg/gohai"
)

g, err := gohai.New(gohai.WithCollectors("cgroup"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.Cgroup != nil {
    fmt.Println(facts.Cgroup.Version, facts.Cgroup.Controllers)
}
```

## Enable/disable

```bash
gohai collect --collector.cgroup      # enable
gohai collect --no-collector.cgroup   # disable
```

## Dependencies

None.

## Data sources

Ohai has no cgroup plugin. The collector finds the version as systemd finds it
in `src/basic/cgroup-util.c`. systemd examines the type of the filesystem at
`/sys/fs/cgroup`, then at `/sys/fs/cgroup/unified`. A collector reads through
`avfs.VFS`, which cannot examine the type of a filesystem. Thus the collector
looks for `cgroup.controllers`, which only a cgroup2 filesystem has.

On Linux:

1. The collector reads `/sys/fs/cgroup/cgroup.controllers`. When the file is
   there, the version is `v2`, and the controllers are the words of the file.

2. When the file is not there, the collector reads `/proc/cgroups`. Each line is
   `subsys_name hierarchy num_cgroups enabled`. A controller with a hierarchy
   that is not `0`, and with `enabled` `1`, is a v1 controller.

3. When `/sys/fs/cgroup/unified/cgroup.controllers` is there, the version is
   `hybrid`. Otherwise, a host with a v1 controller is `v1`. A host with no v1
   controller has no cgroups, and the collector gives no fact, with the status
   `absent`.

4. The collector runs `systemctl --version`. The first line is
   `systemd 255 (255.4-1ubuntu8)`, and the number after `systemd` is the
   version. A host with no `systemctl` has no `systemd_version`.

5. The collector reads `/proc/pressure/cpu`, `memory` and `io`. Each line is
   `some` or `full`, then `avg10`, `avg60`, `avg300` and `total`. A kernel with
   no PSI has no `/proc/pressure`, and the openSUSE of the lab is such a host.
   An older kernel that turns PSI off at boot can have the files, and fail each
   read with `EOPNOTSUPP`. Both give no `pressure`, not zeros.

6. The collector lists each `*.slice` directory directly under the cgroup root.
   On v2 it is `/sys/fs/cgroup`, and the slice has its files: `memory.current`,
   `memory.peak`, `pids.current`, `usage_usec` of `cpu.stat`, and `io.stat`. On
   v1 and hybrid, the named hierarchy of systemd, `/sys/fs/cgroup/systemd`,
   lists the slices, and the files of each slice are in the hierarchy of each
   controller: `memory.usage_in_bytes` and `memory.max_usage_in_bytes` of
   `memory`, `pids.current` of `pids`, `cpuacct.usage` of `cpuacct` in
   nanoseconds, and `blkio.throttle.io_service_bytes_recursive` and
   `blkio.throttle.io_serviced_recursive` of `blkio`. The files that end in
   `_recursive` count the groups under the slice, as the files of v2 do. A file
   that is not there gives no value.

7. On v2, the collector reads `/sys/fs/cgroup/io.cost.qos`. Each line is a
   device and its settings, such as `253:0 enable=1 ctrl=auto`. Each device with
   `enable=1` is in `io_cost`. A kernel with no io.cost has no such file.

A file that is there and cannot be read is an error. When the cgroup facts are
read and a later read fails, the collector keeps the facts that it read, and its
status is `partial`. A cancelled context gives no fact.

On macOS, the collector gives no fact, with the status `unsupported`.

## Backing library

- [`github.com/avfs/avfs`](https://github.com/avfs/avfs) for the reads of
  `/sys/fs/cgroup` and `/proc`. Production uses `osfs`. Tests use `memfs`.
- `source.Runner` for `systemctl --version`.
