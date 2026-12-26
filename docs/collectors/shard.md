# Shard

> **Status:** Implemented ✅

## Description

The collector calculates a deterministic shard seed from the stable identity of
the host. The hash is the same as Ohai's `shard` plugin in FIPS mode:

1. Join the inputs: `machinename + machine ID` on Linux, and
   `machinename + serial + uuid` on macOS.
2. Make the SHA-256 hash of the result.
3. Read the first 7 hex characters as a base-16 integer.

Each user can read these inputs, so a run as root and a run as a different user
give the same seed.

The same host always gets the same bucket. Different hosts spread evenly across
the buckets.

Consumers use this data to:

- Spread scheduled work across a fleet without a schedule file for each host.
  For example, use `seed % 60` for the minute of the hour, or `seed % 7` for the
  day of the week.
- Divide work across parallel pipelines without central control.
- Select a canary host in a deterministic way (`seed == 0 mod N`).

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field    | Type       | Description                                                                                                                                                                      |
| -------- | ---------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `seed`   | `int`      | The first 7 hex characters of the SHA-256 of the inputs, read as a base-16 integer. A reboot does not change it. A reinstall of Linux makes a new machine ID, and so a new seed. |
| `inputs` | `[]string` | The sources that went into seed. On Linux it is machinename and machine_id. On macOS it is machinename, then serial and uuid when the host has them.                             |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `seed`: No direct schema mapping. Shard is a gohai and Ohai convention.

## Platform support

| Platform | Supported                                                                           |
| -------- | ----------------------------------------------------------------------------------- |
| Linux    | ✅ (inputs: machinename from hostname, the machine ID from machine_id)              |
| macOS    | ✅ (inputs: machinename from hostname, serial from system_profiler, IOPlatformUUID) |

## Example output

```json
{
  "shard": {
    "seed": 191826131,
    "inputs": ["machinename", "machine_id"]
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("shard"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

bucket := facts.Shard.Seed % 60
fmt.Printf("this host runs at minute %d of every hour\n", bucket)
```

## Enable/disable

```bash
gohai collect --collector.shard      # enable (default)
gohai collect --no-collector.shard   # disable
```

## Dependencies

`hostname`, `machine_id`. On Linux, the collector calculates the shard seed from
`hostname.Info.MachineName` and `machineid.Info.ID`. On macOS, the serial comes
from `system_profiler SPHardwareDataType`, and the UUID is the IOPlatformUUID
from `ioreg`.

## Data sources

On Linux:

1. The collector reads `machinename` from the earlier result of `hostname`
   (`hostname.Info.MachineName`).
2. The collector reads the machine ID from the earlier result of `machine_id`
   (`machineid.Info.ID`). It takes the ID only when it came from
   `/etc/machine-id` or `/var/lib/dbus/machine-id` (`machineid.Info.Source`).
   Each user can read those files. `machine_id` falls back to the DMI product
   UUID, which only root can read, so an ID from it would give a run as a
   different user a different seed. The collector does not use it.
3. The collector joins the two strings with no separator and makes the SHA-256
   hash. It reads the first 7 hex characters of the digest as a base-16 integer.
   This is the same as Ohai's `hexdigest(data)[0...7].to_i(16)`.
4. A host with no machine ID in those files, such as a container without
   `/etc/machine-id`, gets no seed. `Collect` returns `shard.ErrNoMachineID`,
   and the status is `failed`. A seed from the machine name alone would put the
   host in a different shard once it has a machine ID. Ohai also gives no seed
   when it cannot read its inputs. With no machine name, `Collect` returns
   `shard.ErrNoMachineName`.

On macOS:

1. The collector reads `machinename` from the earlier result of `hostname`, the
   same as on Linux.
2. `serial` comes from `system_profiler SPHardwareDataType -json` through the
   shared `source.Runner`. This is the same source as Ohai's
   `hardware["serial_number"]`. If `system_profiler` is not on the host, or it
   lists no hardware, serial stays empty.
3. `uuid` is the `IOPlatformUUID` line of
   `ioreg -rd1 -c IOPlatformExpertDevice`. This is the same as Ohai's
   `hardware["platform_UUID"]`. If `ioreg` is not on the host, or it prints no
   `IOPlatformUUID`, uuid stays empty.
4. A `system_profiler` or `ioreg` that is there and fails, such as a timeout, or
   JSON that does not parse, is an error, and the collector gives no seed. A
   seed from fewer inputs puts the host in a different shard, which is worse
   than no seed. Ohai keeps the seed in this case.
5. The collector does the same SHA-256 → 7 hex characters → integer calculation
   as on Linux.

The hash is the same as Ohai's `shard.rb` in FIPS mode. On macOS the inputs are
Ohai's default inputs (`machinename`, `serial`, `uuid`). On Linux they are
`machinename` and `machine_id`, which Ohai can take as inputs. Ohai's default
Linux inputs are the DMI serial and UUID, which only root can read
(osapi-io/gohai#824). Ohai gives no seed when it cannot read them. Ohai uses MD5
when FIPS is off, so the seed of a host differs from Ohai's seed there. gohai
always uses SHA-256, because MD5 is not a FIPS 140-3 approved algorithm, and
osapi's agent embeds gohai in FIPS 140-3 mode. gohai cannot configure
`[:sources]` for each plugin, as Ohai can. gohai can add it if a consumer needs
it.

## Backing library

- The Go standard library (`crypto/sha256`, `fmt`, `strconv`) to calculate the
  hash.
- [`source.Runner`](../../pkg/gohai/source) to run `system_profiler` and `ioreg`
  on macOS.
