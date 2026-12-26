# Disk

> **Status:** Implemented ✅

## Description

The collector reports the disk I/O counters of each device: the read and write
counts, the bytes, and the latency. The data is the same as what `iostat` shows
at the block-device layer. Use it to find saturated disks and unbalanced I/O
across NVMe devices, and to see the storage workload over time.

Note: this collector reports **I/O counters only**. The physical device metadata
(model, vendor, serial, rotational, block sizes) comes from the
[`block_device`](block_device.md) collector, which reads sysfs. Ohai splits
these the same way.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field     | Type            | Description                            |
| --------- | --------------- | -------------------------------------- |
| `devices` | `[]disk.Device` | The I/O counters of each block device. |

<!-- END fields -->

| Field per device | Type   | Description                                               | Schema mapping            |
| ---------------- | ------ | --------------------------------------------------------- | ------------------------- |
| `name`           | string | The device name, for example `sda`, `nvme0n1` or `disk0`. | No direct schema mapping. |
| `read_count`     | uint64 | The number of completed reads.                            | No direct schema mapping. |
| `write_count`    | uint64 | The number of completed writes.                           | No direct schema mapping. |
| `read_bytes`     | uint64 | The bytes read.                                           | No direct schema mapping. |
| `write_bytes`    | uint64 | The bytes written.                                        | No direct schema mapping. |
| `read_time`      | uint64 | The time of the reads (ms).                               | No direct schema mapping. |
| `write_time`     | uint64 | The time of the writes (ms).                              | No direct schema mapping. |
| `io_time`        | uint64 | The time when I/O was in progress (ms).                   | No direct schema mapping. |

The top level is `devices: []Device`.

## Platform support

| Platform | Supported                    |
| -------- | ---------------------------- |
| Linux    | ✅ (reads `/proc/diskstats`) |
| macOS    | ✅ (IOKit through `ioreg`)   |

## Example output

```json
{
  "disk": {
    "devices": [
      {
        "name": "sda",
        "read_count": 152341,
        "write_count": 98234,
        "read_bytes": 9823746048,
        "write_bytes": 4123498752,
        "read_time": 482013,
        "write_time": 182947,
        "io_time": 623481
      }
    ]
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("disk"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

for _, d := range facts.Disk.Devices {
    fmt.Printf("%s: %d reads / %d writes\n", d.Name, d.ReadCount, d.WriteCount)
}
```

## Enable/disable

```bash
gohai collect --collector.disk      # enable (default)
gohai collect --no-collector.disk   # disable
```

## Dependencies

None.

## Data sources

On Linux:

1. The collector reads `/proc/diskstats`. For each device, it gives the read and
   write counts, the bytes (sectors × 512) and the time in milliseconds as a
   `Device` row. A device with no reads and no writes, such as an unused loop
   device, is left out. A line with a counter that is not a number is not a
   device, and is left out.
2. A host with no `/proc/diskstats`, such as gVisor or some containers, has no
   devices and no error. A `/proc/diskstats` that cannot be read is an error.

On macOS:

1. The collector runs `ioreg -r -c IOBlockStorageDriver -d 2 -l -w0`. Each
   driver gives its `Statistics` and the `BSD Name` of its media. The times
   change from nanoseconds to milliseconds. A driver with no media is left out.
   A figure too large for 64 bits is left out, so it reads as 0. The device
   names are the same as the names that `iostat` reports, for example `disk0`.

This collector does not report the physical device metadata (model, vendor,
serial, rotational, block sizes). The [`block_device`](block_device.md)
collector reports it. Ohai splits the two topics the same way. Ohai has no
`diskstats` data, and `linux/block_device.rb` reads only the sysfs device
metadata.

## Backing library

None. The collector reads `/proc` through its filesystem, and runs `ioreg`
through its command runner.
