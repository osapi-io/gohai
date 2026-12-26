# Libvirt

> **Status:** Implemented ✅

## Description

The collector reports the libvirt domain data from a KVM or QEMU hypervisor
host. It uses the `virsh` CLI, which is part of `libvirt-client` or
`libvirt-bin`. Ohai uses the `ruby-libvirt` gem. gohai does not use a Go
binding, because no maintained Go libvirt binding has equivalent coverage. If
`virsh` is missing or its daemon is not running, `Collect` returns `nil` and no
error. A `virsh` that can't connect for another reason, such as no permission on
the daemon's socket, is an error.

The collector supports only Linux. KVM needs Linux, and the libvirt daemon
(`libvirtd`) is a Linux service. On macOS, the collector gives no fact, with the
status `unsupported`.

## Collected fields

### Top-level `Info`

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field        | Type               | Description                                                                    |
| ------------ | ------------------ | ------------------------------------------------------------------------------ |
| `uri`        | `string`           | The libvirt connection URI, for example qemu:///system.                        |
| `version`    | `string`           | The libvirt daemon version, for example 10.0.0.                                |
| `hypervisor` | `string`           | The hypervisor that the daemon runs, with its version, for example QEMU 8.2.1. |
| `domains`    | `[]libvirt.Domain` | The list of all domains, running and stopped.                                  |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `hypervisor`: OCSF `device.hypervisor`

### `Domain`

| Field        | Type   | Description                                                                                      | Schema mapping                      |
| ------------ | ------ | ------------------------------------------------------------------------------------------------ | ----------------------------------- |
| `name`       | string | The domain name.                                                                                 | `process.name` (the nearest match). |
| `uuid`       | string | The domain UUID.                                                                                 | No direct schema mapping.           |
| `state`      | string | The domain state, for example `running`, `shut off` or `paused`.                                 | No direct schema mapping.           |
| `vcpus`      | int    | The number of virtual CPUs.                                                                      | No direct schema mapping.           |
| `max_memory` | string | The maximum memory allocation, for example `2097152 KiB`.                                        | No direct schema mapping.           |
| `autostart`  | bool   | True if the domain starts automatically with the libvirt daemon.                                 | No direct schema mapping.           |
| `persistent` | bool   | True if libvirt keeps the definition of the domain after it stops. False for a transient domain. | No direct schema mapping.           |

## Platform support

| Platform | Supported                                                                                   |
| -------- | ------------------------------------------------------------------------------------------- |
| Linux    | ✅ (`virsh version`, `virsh uri`, `virsh list --all`, `virsh dominfo` through the executor) |
| macOS    | No fact, with the status `unsupported` (Darwin does not support KVM)                        |

## Example output

### KVM host with two domains

```json
{
  "libvirt": {
    "uri": "qemu:///system",
    "version": "10.0.0",
    "hypervisor": "QEMU 8.2.1",
    "domains": [
      {
        "name": "myvm",
        "uuid": "aaaabbbb-cccc-dddd-eeee-ffffffffffff",
        "state": "running",
        "vcpus": 4,
        "max_memory": "2097152 KiB",
        "autostart": true,
        "persistent": true
      },
      {
        "name": "stopped-vm",
        "uuid": "11112222-3333-4444-5555-666677778888",
        "state": "shut off",
        "vcpus": 2,
        "max_memory": "1048576 KiB",
        "autostart": false,
        "persistent": false
      }
    ]
  }
}
```

### Non-KVM host or virsh absent

The collector gives no fact. The output has no `libvirt` key, and `_status`
shows `absent`:

```json
{
  "_status": {
    "libvirt": "absent"
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("libvirt"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if lv := facts.Libvirt; lv != nil {
    for _, d := range lv.Domains {
        fmt.Println(d.Name, d.State, d.VCPUs)
    }
}
```

## Enable/disable

```bash
gohai collect --collector.libvirt    # enable (opt-in)
gohai collect --no-collector.libvirt # disable
```

`DefaultEnabled` is `false`, because only KVM hypervisor hosts have libvirt.
Callers must enable the collector explicitly.

## Dependencies

None.

## Data sources

On Linux, the collector runs four `virsh` commands in sequence. Each one has
`-c qemu:///system`, so the collector reads the system daemon for root and for
other users. Without `-c`, `virsh` connects a user who is not root to
`qemu:///session`, which usually has no domains. A user who cannot connect to
the system daemon gets an error, not the same empty result as a host where the
daemon is down.

1. **`virsh version`**. The probe, and the source of the version. If `virsh` is
   missing, or the daemon's socket is missing or refuses the connection,
   `Collect` returns `nil` immediately. Any other failure is an error. The
   collector reads that from the English text of the error, which `virsh` gives
   with `LC_ALL=C`, as gohai runs commands. A runner that keeps the host's
   locale can give a translated message. So the collector also checks for the
   daemons' sockets, `libvirt-sock` and `virtqemud-sock` under `/run/libvirt`
   and `/var/run/libvirt`. When none of them is there, the daemon is not
   running, and `Collect` returns `nil`. The collector first gets the daemon
   version from the "Running against daemon:" line. If that line is not there,
   it uses the library version from the "Using library: libvirt \<ver>" line.
   This is the same as the `libvirt_version` that Ohai reports. The "Running
   hypervisor:" line gives the hypervisor and its version.

2. **`virsh uri`**. The connection URI, for example `qemu:///system`. The
   collector returns an error if this command fails.

3. **`virsh list --all`**. The list of all domains, in all states. If this
   command fails, the collector returns an error. To parse the output table, the
   collector skips the header line and the separator. Then it gets the name from
   column 2 and the state from columns 3 and higher. It joins the state columns
   with spaces, so that "shut off" stays one value.

4. **`virsh dominfo <name>`**. The collector adds the UUID, the vCPU count, the
   maximum memory, the persistent status and the autostart status to each
   domain. A domain can go away between the list and its `dominfo`. Thus, if
   `dominfo` fails, the domain stays in the list with only its name and state,
   and the failure is in the error. The result is then partial. A context that
   is done stops the collection with an error. The collector skips lines that
   have no colon separator.

Ohai's libvirt plugin uses the `ruby-libvirt` gem for direct API access. gohai
uses the `virsh` CLI. `virsh` is always there when libvirt is installed, and it
does not need native bindings. The collector reports a subset of the full Ohai
output. It does not list networks, storage pools or the hardware topology of the
node.

The collector does not support macOS. On Darwin, `Collect` gives no fact, with
the status `unsupported`.

## Backing library

- [`source.Runner`](../../pkg/gohai/source). The shared command runner. The
  collector uses it to run all `virsh` commands. Tests mock it with
  `go.uber.org/mock`.
