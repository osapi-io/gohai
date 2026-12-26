# Sessions

> **Status:** Implemented ✅

## Description

The collector reports the user sessions that are logged in now. This is the same
data that `who`, `w` and `loginctl list-sessions` show. On systemd hosts, the
collector uses `loginctl` first. `loginctl` shows graphical (GDM/KDE),
remote-desktop and `systemd-run` sessions that do not get to `utmp`. On Linux
hosts without systemd and on macOS, the collector reads the `utmp` or `utmpx`
file.

This collector came out of the original `users` collector. `users` is now the
same as Ohai's `passwd` plugin, which lists `/etc/passwd` and `/etc/group`. The
logged-in sessions are in this collector. Ohai has no direct equivalent. This
collector is a gohai extension. Consumers need it to find active interactive
sessions for audit and security tools.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field       | Type                 | Description                            |
| ----------- | -------------------- | -------------------------------------- |
| `logged_in` | `[]sessions.Session` | One entry for each active user session |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `logged_in`: OCSF `session` (per-entry)

### Session

| Field        | Type     | Description                                                        |
| ------------ | -------- | ------------------------------------------------------------------ |
| `user`       | `string` | The login name.                                                    |
| `terminal`   | `string` | The tty, pts or console (utmp path only).                          |
| `host`       | `string` | The remote host that the session came from (utmp path only).       |
| `started`    | `uint64` | The session start time as a Unix timestamp (utmp path only).       |
| `session_id` | `string` | The systemd session ID (loginctl path only).                       |
| `uid`        | `string` | The numeric UID of the session owner (loginctl path only).         |
| `seat`       | `string` | The systemd seat identifier, usually `seat0` (loginctl path only). |

A field that only one path gives stays empty on the other path. To find which
source gave the data, a consumer checks for `session_id` (loginctl) or for
`terminal` and `started` (utmp).

## Platform support

| Platform | Supported                      |
| -------- | ------------------------------ |
| Linux    | ✅ (loginctl first, then utmp) |
| macOS    | ✅ (utmpx only, no systemd)    |

## Example output

### systemd host (loginctl path)

```json
{
  "sessions": {
    "logged_in": [
      {
        "user": "john",
        "session_id": "c1",
        "uid": "1000",
        "seat": "seat0"
      },
      { "user": "root", "session_id": "2", "uid": "0" }
    ]
  }
}
```

### Non-systemd or macOS (utmp path)

```json
{
  "sessions": {
    "logged_in": [
      {
        "user": "john",
        "terminal": "pts/0",
        "host": "10.0.0.1",
        "started": 1712908800
      }
    ]
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("sessions"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

for _, s := range facts.Sessions.LoggedIn {
    fmt.Printf("%s on %s\n", s.User, s.Terminal)
}
```

## Enable/disable

```bash
gohai collect --collector.sessions      # enable (opt-in)
gohai collect --no-collector.sessions   # disable (default)
```

## Dependencies

None.

## Data sources

On Linux:

1. If `loginctl` is on the PATH, the collector runs
   `loginctl --no-pager --no-legend --no-ask-password list-sessions` through the
   shared `source.Runner`. It splits each line that is not empty at the
   whitespace into `session_id uid user [seat]`. A seat of `-`, which loginctl
   prints for a session with no seat, is empty. systemd 256 and later also list
   each user's service manager as a session of the class `manager` or
   `manager-early`. That session is not a login, so the collector skips it. It
   adds the result to `logged_in[]`. Empty output means that there are no active
   sessions. This is a valid result, and the collector does not try utmp in that
   case.
2. If `loginctl` is missing or fails, the collector reads `/var/run/utmp`. This
   occurs on a host without systemd or in a minimal container without systemd.
   The file is glibc's `utmp(5)`: 384-byte records in the host's byte order, of
   which the collector keeps the user processes. `who` and `w` read the same
   file.
3. If neither `loginctl` nor `/var/run/utmp` is on the host, there are no
   sessions. A `loginctl` that exits with a status, such as one with no systemd
   to connect to in a container, and no utmp file also means there are no
   sessions. A `loginctl` that does not finish, such as a timeout, and no utmp
   file is an error. A utmp file that cannot be read is an error.

On macOS:

1. The collector reads `/var/run/utmpx`: 628-byte records after a header record,
   of which it keeps the user processes. This is the only source, because Darwin
   has no systemd. A host with no utmpx file has no sessions, and a file that
   cannot be read is an error.

Ohai has no equivalent plugin. gohai added this collector for consumers that
audit sessions across a fleet. Current Linux distributions document `loginctl`
as the standard way to find sessions, so the collector uses it first. The
collector keeps utmp for hosts from before systemd and for containers.

## Backing library

- [`source.Runner`](../../pkg/gohai/source) to run `loginctl` on Linux.
