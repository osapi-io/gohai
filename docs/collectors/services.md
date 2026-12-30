# Services

> **Status:** Implemented ✅

## Description

The collector reports the states of the services of the host: the systemd
service, socket and timer units on Linux, and the launchd daemons on macOS. On
Linux, it runs
`systemctl list-units --type=service,socket,timer --all --no-pager --plain` for
the state and the description of each unit, and `systemctl list-unit-files` for
the state of each unit file. `list-units --all` lists only the units that
systemd has loaded, and a unit that is stopped and disabled is usually not
loaded. Thus each unit of `list-unit-files` that `list-units` did not give is in
the list too, with the state `dead`. One `systemctl show` reads the description
of these units, and the result of each unit that failed, such as `oom-kill`,
because `show` loads a unit to read it. A template, such as `getty@`, is not a
unit that runs, and an alias is a second name of a unit, so the list has
neither. A socket unit, such as `ssh.socket`, starts its service when a
connection comes. Thus a service and its socket are two items with the same
name, and `kind` tells them apart. The state of a socket that waits for a
connection is `listening`. On macOS, it runs `launchctl print system`. Its
`services` block gives the PID, the last exit and the label of each daemon that
launchd has loaded in the system domain, where `/Library/LaunchDaemons` loads.
Its `disabled services` block gives launchd's override of each label. A user can
read the system domain, so the result is the same as for root. `launchctl list`
is not used: as a user, it gives the domain of that user. A daemon with a PID
that is not 0 is `running`. One with no PID is `failed` when its last exit is a
number that is not 0, and `dead` otherwise. A daemon is `enabled` unless the
`disabled services` block says disabled. The name is the label, such as
`io.osapi.agent`. launchd has no description and no unit file, so both are
empty. A daemon that launchd has not loaded is not in the `services` block. Each
one that the `disabled services` block names is in the list too, with the state
`dead`, as on Linux. Its `loaded` is `false`, so a caller can tell it from a
loaded daemon that does not run.

Ohai has no direct equivalent of this collector. Ohai has no plugin that lists
services. This collector is a gohai addition.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field      | Type                 | Description                 |
| ---------- | -------------------- | --------------------------- |
| `services` | `[]services.Service` | The list of service objects |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `services`: No mapping

Each row of the next table is a field inside a field of the table above.

| Field                        | Type     | Description                                                                                                                                                                                                              | Schema mapping              |
| ---------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------- |
| `services[].name`            | `string` | The unit name without its `.service` or `.socket` suffix                                                                                                                                                                 | No direct OCSF/OTel mapping |
| `services[].kind`            | `string` | The type of the unit: `service`, `socket` or `timer`. A launchd daemon is a `service`                                                                                                                                    | No direct OCSF/OTel mapping |
| `services[].state`           | `string` | The systemd SUB state, for example `running` or `dead`                                                                                                                                                                   | No direct OCSF/OTel mapping |
| `services[].enabled`         | `bool`   | `true` when the unit file is `enabled` or `enabled-runtime`: the unit starts at boot                                                                                                                                     | No direct OCSF/OTel mapping |
| `services[].loaded`          | `bool`   | `true` when the init system has the service loaded: systemd's `LOAD` column is `loaded`, or launchd's `services` block has the label. A unit that has only a unit file, or a label that has only an override, is `false` | No direct OCSF/OTel mapping |
| `services[].unit_file_state` | `string` | The state of the unit file: `enabled`, `enabled-runtime`, `disabled`, `static`, `masked` and the others. Empty when `list-unit-files` failed                                                                             | No direct OCSF/OTel mapping |
| `services[].description`     | `string` | The unit's `Description=`, for example `OpenSSH server daemon`. A unit with no `Description=` gives its name. Empty on macOS, and for a unit that systemd has not loaded when `systemctl show` failed                    | No direct OCSF/OTel mapping |
| `services[].result`          | `string` | How the last run of a failed unit ended, as `systemctl show` prints `Result=`: `oom-kill` when the kernel stopped it for memory, or `exit-code`. Empty for a unit that did not fail, and on macOS                        | No direct OCSF/OTel mapping |
| `services[].type`            | `string` | `launchd` on macOS. Empty on Linux                                                                                                                                                                                       | No direct OCSF/OTel mapping |

## Platform support

| Platform | Supported    |
| -------- | ------------ |
| Linux    | ✅           |
| macOS    | ✅ (launchd) |

## Example output

```json
{
  "services": {
    "services": [
      {
        "name": "ssh",
        "kind": "service",
        "state": "running",
        "enabled": true,
        "loaded": true,
        "unit_file_state": "enabled",
        "description": "OpenSSH server daemon"
      },
      {
        "name": "ssh",
        "kind": "socket",
        "state": "listening",
        "enabled": false,
        "loaded": true,
        "unit_file_state": "disabled",
        "description": "OpenBSD Secure Shell server socket"
      },
      {
        "name": "NetworkManager",
        "kind": "service",
        "state": "dead",
        "enabled": false,
        "loaded": true,
        "unit_file_state": "disabled",
        "description": "Network Manager"
      },
      {
        "name": "console-getty",
        "kind": "service",
        "state": "dead",
        "enabled": false,
        "loaded": false,
        "unit_file_state": "disabled"
      }
    ]
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("services"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.Services != nil {
    for _, svc := range facts.Services.Services {
        fmt.Printf("%s  %s\n", svc.Name, svc.State)
    }
}
```

## Enable/disable

Default: **disabled** (opt-in). The full list of services can be large, and the
collector needs systemd.

```bash
gohai collect --collector.services        # enable
gohai collect --no-collector.services     # disable
```

## Dependencies

None.

## Data sources

Ohai has no equivalent of this collector. Ohai has no plugin that lists systemd
services. This collector is a gohai addition.

On Linux:

1. The collector runs
   `systemctl list-units --type=service,socket,timer --all --no-pager --plain`.
2. It parses the columns, which whitespace separates:
   `UNIT LOAD ACTIVE SUB DESCRIPTION`.
3. It skips lines with fewer than 4 fields, such as blank lines.
4. It skips each line whose first field does not end in `.service`, `.socket` or
   `.timer`, such as the header line and the legend. The suffix gives `kind`,
   and the name is the unit without it.
5. The collector keeps the SUB state in `state`, for example `running`, `dead`,
   `failed` or `exited`, and the rest of the line in `description`. A timer
   between its times is `waiting`.
6. It runs
   `systemctl list-unit-files --type=service,socket,timer --no-legend --no-pager`.
   A unit whose state is `enabled` or `enabled-runtime` is `enabled: true`. A
   unit that runs now, but is disabled, is `enabled: false`. An instance of a
   template, such as `getty@tty1`, usually has no unit file of its own. Thus it
   gets the state of the template file of the same kind, `getty@.service`, as
   `systemctl is-enabled` does. An instance that has its own unit file keeps the
   state of that file. When this command fails, the collector returns the loaded
   services from `list-units` with the error, so the status is `partial`. Each
   service then has no unit-file state and reads as `enabled: false`.
7. A unit that only `list-unit-files` gives has no description, because systemd
   has not loaded it. A unit in the state `failed` has a result. The collector
   runs one
   `systemctl show --property=Id,Description,Result --no-pager -- <unit>...` for
   each unit that has no description or that failed. `show` loads a unit to read
   it, and prints a block of `Id=`, `Description=` and `Result=` lines for each
   unit. A unit with no `Description=` gives its name. When this command fails,
   these units have no description and no result, and the collector returns the
   list with the error, so the status is `partial`.
8. A host that systemd did not boot, that is, one with no `/run/systemd/system`,
   such as most containers, has an empty list and no error. A missing
   `systemctl` is also an empty list. On a host that systemd booted, a
   `systemctl list-units` that fails is an error.

On macOS, a host with no `launchctl` has an empty list and no error. A
`launchctl print system` that fails is an error.

## Backing library

`source.Runner` to run the command.
