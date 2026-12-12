# Hostnamectl

> **Status:** Implemented ✅

## Description

The collector reports the system identity fields from `hostnamectl` on Linux.
These are the static hostname, the chassis type, the deployment environment, the
kernel identity, the hardware vendor and model, the firmware version, and the
virtualization type. The collector is the same as Ohai's `linux/hostnamectl`
plugin. On Darwin, the collector gives no fact, with the status `unsupported`,
because `hostnamectl` is a systemd tool for Linux.

`DefaultEnabled` is `false`. The data is for Linux only, and it needs systemd.

## Collected fields

| Field                          | Type   | Description                                                                | Schema mapping                                                                                  |
| ------------------------------ | ------ | -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `static_hostname`              | string | The static hostname that `hostnamectl` sets.                               | `device.hostname` (OCSF). The redundant-prefix rule removes the leaf, which gives `hostname`.   |
| `transient_hostname`           | string | The hostname that DHCP or mDNS set, when it differs from the static one.   | No direct OCSF/OTel mapping.                                                                    |
| `icon_name`                    | string | The Freedesktop icon name for the chassis class.                           | gohai convention.                                                                               |
| `chassis`                      | string | The chassis type, for example `vm`, `container`, `desktop` or `server`.    | `device_hw_info.chassis` (OCSF).                                                                |
| `deployment`                   | string | The deployment environment, for example `production` or `staging`.         | gohai convention.                                                                               |
| `location`                     | string | The physical or logical location.                                          | gohai convention.                                                                               |
| `kernel_name`                  | string | The kernel name, for example `Linux`.                                      | gohai convention. OCSF `os.kernel_release` has the release. The name is a different value.      |
| `kernel_release`               | string | The kernel release, for example `5.15.0-91-generic`.                       | `os.kernel_release` (OCSF). The leaf is removed, which gives `release` in the kernel collector. |
| `operating_system_pretty_name` | string | The human-readable OS name, for example `Ubuntu 22.04.3 LTS`.              | `os.name` (OCSF).                                                                               |
| `operating_system_cpe_name`    | string | The CPE OS identifier, for example `cpe:/o:ubuntu:ubuntu:22.04`.           | gohai convention.                                                                               |
| `virtualization`               | string | The virtualization type that systemd finds, for example `kvm` or `docker`. | `device_hw_info.type` (OCSF). This is the nearest match.                                        |
| `hardware_vendor`              | string | The hardware vendor.                                                       | `device_hw_info.vendor_name` (OCSF).                                                            |
| `hardware_model`               | string | The hardware model.                                                        | `device_hw_info.model` (OCSF).                                                                  |
| `firmware_version`             | string | The firmware or BIOS version.                                              | `device_hw_info.bios_ver` (OCSF). This is the nearest match.                                    |

## Platform support

| Platform | Supported                               |
| -------- | --------------------------------------- |
| Linux    | ✅ (`hostnamectl` through the executor) |
| macOS    | `nil` (systemd is for Linux only)       |

## Example output

### Linux with systemd

```json
{
  "hostnamectl": {
    "static_hostname": "myhost",
    "icon_name": "computer-vm",
    "chassis": "vm",
    "deployment": "production",
    "location": "rack-42",
    "kernel_name": "Linux",
    "kernel_release": "5.15.0-91-generic",
    "operating_system_pretty_name": "Ubuntu 22.04.3 LTS",
    "operating_system_cpe_name": "cpe:/o:ubuntu:ubuntu:22.04",
    "virtualization": "kvm",
    "hardware_vendor": "QEMU",
    "hardware_model": "Standard PC (Q35 + ICH9, 2009)",
    "firmware_version": "2.5+dfsg-4"
  }
}
```

### System without `hostnamectl`

```json
{
  "hostnamectl": {}
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("hostnamectl"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if h := facts.Hostnamectl; h != nil {
    fmt.Println(h.Chassis, h.HardwareVendor)
}
```

## Enable/disable

```bash
gohai collect --collector.hostnamectl    # enable (opt-in)
gohai collect --no-collector.hostnamectl # disable
```

## Dependencies

None.

## Data sources

On Linux, the collector runs `hostnamectl` with no subcommand through the shared
`source.Runner`. It parses the `Key: value` output one line at a time:

1. The collector splits each line at the first `": "` separator. It skips lines
   that do not have this separator.
2. The collector removes the leading and trailing whitespace from the key. It
   changes the key to lowercase and replaces spaces with underscores. This is
   the same as Ohai's `key.downcase.tr(" ", "_")` transform in
   `linux/hostnamectl.rb`.
3. A regex removes non-ASCII characters from the `Chassis` value. This is the
   icon that systemd v250 and later adds, such as `vm 🖴`. Then the collector
   changes each double space that remains to one space. Ohai's `/[^\p{ASCII}]/u`
   regex runs on every value. gohai runs it on the chassis only, because a
   location, a deployment or a vendor name can be UTF-8 text.
4. The collector splits the `Kernel` value at the first space. The first part is
   the kernel name (`Linux`). The second part is the release
   (`5.15.0-91-generic`).
5. If `hostnamectl` is not on the host, the collector gives no fact and no
   error, so the status is `absent`. A host where `hostnamectl` is installed and
   systemd does not run, such as a container with the systemd package and
   another init, is the same: `hostnamectl` says `Failed to connect to bus` or
   `System has not been booted with systemd`, and the collector gives no fact
   and no error. Any other non-zero exit code is an error.
6. The collector splits the output at each newline, so a line of any length,
   such as a long location, does not stop the parse.

The collector does not support macOS, because `hostnamectl` is a systemd tool
for Linux.

## Backing library

- [`source.Runner`](../../pkg/gohai/source). The shared command runner. The
  collector uses it to run `hostnamectl` on Linux. Tests mock it with
  `go.uber.org/mock`.
