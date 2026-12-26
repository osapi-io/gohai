# AppArmor

> **Status:** Implemented ✅

## Description

AppArmor is the security module of the Linux kernel that Debian, Ubuntu and
openSUSE turn on by default. It confines a program with a profile: a list of the
files, the programs and the sockets that the program may use. This collector
tells whether the kernel has AppArmor on, and which profiles it has loaded, with
the mode of each.

A program that ships its own profile reads this fact to know whether the kernel
loaded its profile. On an Ubuntu host the list has tens of profiles, such as
`/usr/bin/man (enforce)`. On a Fedora host, AppArmor is `disabled`.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field      | Type                 | Description                                                                    |
| ---------- | -------------------- | ------------------------------------------------------------------------------ |
| `status`   | `string`             | Tells if the kernel has AppArmor on: 'enabled' or 'disabled'.                  |
| `profiles` | `[]apparmor.Profile` | The profiles that the kernel has loaded, in its order. Empty in a run as user. |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `status`: No direct OCSF mapping. OTel has no AppArmor object. gohai
  convention: `status`.
- `profiles`: No direct OCSF or OTel mapping. gohai convention: `profiles`.

Each row of the next table is a field inside a field of the table above.

| Field             | Type     | Description                                                                     | Schema mapping                                            |
| ----------------- | -------- | ------------------------------------------------------------------------------- | --------------------------------------------------------- |
| `profiles[].name` | `string` | The name of the profile, such as `docker-default` or `/usr/bin/man`.            | No direct OCSF or OTel mapping. gohai convention: `name`. |
| `profiles[].mode` | `string` | The mode of the profile: `enforce`, `complain`, `kill`, `unconfined`, `prompt`. | No direct OCSF or OTel mapping. gohai convention: `mode`. |

## Platform support

| Platform | Supported                                                                  |
| -------- | -------------------------------------------------------------------------- |
| Linux    | ✅                                                                         |
| macOS    | No fact, with the status `unsupported`. AppArmor is not available on macOS |

## Example output

Linux, as root:

```json
{
  "apparmor": {
    "status": "enabled",
    "profiles": [
      { "name": "docker-default", "mode": "enforce" },
      { "name": "osapi-agent", "mode": "complain" }
    ]
  }
}
```

Linux, as a user that is not root:

```json
{
  "apparmor": {
    "status": "enabled"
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

g, err := gohai.New(gohai.WithCollectors("apparmor"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.AppArmor != nil {
    fmt.Printf("AppArmor: %s, %d profiles\n", facts.AppArmor.Status, len(facts.AppArmor.Profiles))
}
```

## Enable/disable

```bash
gohai collect --collector.apparmor       # enable (opt-in)
gohai collect --no-collector.apparmor    # disable
```

This collector is opt-in (`DefaultEnabled: false`), as `selinux` is.

## Dependencies

None.

## Data sources

1. Read `/sys/module/apparmor/parameters/enabled`. When the file is not there,
   the kernel has no AppArmor, and the status is `disabled`. When it is not `Y`,
   AppArmor is off, and the status is `disabled`.
2. Read `/sys/kernel/security/apparmor/profiles`. securityfs lists one profile
   on each line, as `name (mode)`. The kernel lets only root read this file. A
   run that is not root gets a permission error, and the fact has no profiles
   and no error. A host with no securityfs mounted, such as a container, has no
   such file, and the fact has no profiles and no error too.

## Backing library

- [`github.com/avfs/avfs`](https://github.com/avfs/avfs) to read the files of
  sysfs and securityfs. Production uses `osfs`. Tests use `memfs`.
