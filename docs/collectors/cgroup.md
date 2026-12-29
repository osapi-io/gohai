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

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field             | Type       | Description                                                                                                                                             |
| ----------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `version`         | `string`   | The cgroup version of the host: v1, v2 or hybrid. A hybrid host has the v1 controllers and an empty v2 hierarchy.                                       |
| `controllers`     | `[]string` | The controllers that a limit can use: on v2 those of /sys/fs/cgroup/cgroup.controllers, on v1 and hybrid those that /proc/cgroups gives a v1 hierarchy. |
| `systemd_version` | `int`      | The version of systemd, such as 255, from systemctl --version. It is absent on a host with no systemctl.                                                |

<!-- END fields -->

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
    "systemd_version": 257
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

A file that is there and cannot be read is an error. When the cgroup facts are
read and `systemctl --version` fails, the collector keeps the cgroup facts, and
its status is `partial`.

On macOS, the collector gives no fact, with the status `unsupported`.

## Backing library

- [`github.com/avfs/avfs`](https://github.com/avfs/avfs) for the reads of
  `/sys/fs/cgroup` and `/proc`. Production uses `osfs`. Tests use `memfs`.
- `source.Runner` for `systemctl --version`.
