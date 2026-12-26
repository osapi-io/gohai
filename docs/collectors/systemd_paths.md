# Systemd paths

> **Status:** Implemented ✅

## Description

The collector reports the standard systemd directory paths. It runs
`systemd-path` and parses its `name: /path` output. It is the same as Ohai's
`linux/systemd_paths` plugin. Darwin gives no fact, with the status
`unsupported`, because systemd is only on Linux.

DefaultEnabled is `false`. The data is only useful on Linux hosts that systemd
manages.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field   | Type                | Description                                                                            |
| ------- | ------------------- | -------------------------------------------------------------------------------------- |
| `paths` | `map[string]string` | A map of systemd path names to absolute directory paths, as systemd-path reports them. |

<!-- END fields -->

Some common keys in `paths` are below. Other keys can also occur.

| Key                          | Typical value                                                                                                        |
| ---------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `systemd-util`               | `/usr/lib/systemd`                                                                                                   |
| `systemd-system-unit`        | `/usr/lib/systemd/system`                                                                                            |
| `systemd-system-conf`        | `/etc/systemd/system`                                                                                                |
| `systemd-search-system-unit` | A list of directories with a colon between them, from `/etc/systemd/system.control` to `/run/systemd/generator.late` |
| `user-configuration`         | `~/.config`                                                                                                          |
| `user-runtime`               | `/run/user/<uid>`                                                                                                    |

The keys that the collector reports change with the installed systemd version.

## Platform support

| Platform | Supported                                |
| -------- | ---------------------------------------- |
| Linux    | ✅ (`systemd-path` through the executor) |
| macOS    | `nil` (systemd is only on Linux)         |

## Example output

### Linux with systemd

```json
{
  "systemd_paths": {
    "paths": {
      "systemd-search-system-unit": "/etc/systemd/system.control:/run/systemd/system.control:/run/systemd/transient:/run/systemd/generator.early:/etc/systemd/system:/etc/systemd/system.attached:/run/systemd/system:/run/systemd/system.attached:/run/systemd/generator:/usr/local/lib/systemd/system:/usr/lib/systemd/system:/run/systemd/generator.late",
      "systemd-system-conf": "/etc/systemd/system",
      "systemd-system-unit": "/usr/lib/systemd/system",
      "systemd-util": "/usr/lib/systemd",
      "user-configuration": "/home/user/.config",
      "user-runtime": "/run/user/1000"
    }
  }
}
```

### System without `systemd-path`

```json
{
  "systemd_paths": {
    "paths": {}
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("systemd_paths"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if sp := facts.SystemdPaths; sp != nil {
    fmt.Println(sp.Paths["systemd-system-unit"])
}
```

## Enable/disable

```bash
gohai collect --collector.systemd_paths    # enable (opt-in)
gohai collect --no-collector.systemd_paths # disable
```

## Dependencies

None.

## Data sources

On Linux, the collector runs `systemd-path` with no arguments through the shared
`source.Runner`. Then it parses the output:

1. The collector splits each line on the first `": "` separator. It skips lines
   that do not have this separator.
2. It skips lines that have an empty key.
3. It stores the key and the path in the `Paths` map with no change.
4. If `systemd-path` is missing, the collector returns an empty `Paths` map and
   no error. If `systemd-path` is there and fails, the collector returns the
   error.

The collector does not support macOS, because `systemd-path` is a Linux systemd
utility. Ohai's plugin is only `collect_data(:linux)`.

## Backing library

- [`source.Runner`](../../pkg/gohai/source). The shared command runner. The
  collector uses it to run `systemd-path` on Linux. Tests mock it with
  `go.uber.org/mock`.
