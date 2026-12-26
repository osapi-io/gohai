# Scaleway

> **Status:** Implemented ✅

## Description

The collector reads the Scaleway instance metadata from the link-local server at
`http://169.254.42.42/conf?format=json`. Scaleway uses `169.254.42.42`, not the
more common `169.254.169.254`. If `facts.Scaleway != nil`, the host is a
Scaleway instance. On other hosts, the collector gives no data and no error.

For the detection, the collector looks for `Scaleway` in the DMI `sys_vendor`,
which instances that boot through UEFI or GRUB have, then for the substring
`"scaleway"` in `/proc/cmdline`, which the old bootscript boot has.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field               | Type                   | Description                                                                                                                      |
| ------------------- | ---------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `id`                | `string`               | The instance UUID.                                                                                                               |
| `name`              | `string`               | The instance display name.                                                                                                       |
| `hostname`          | `string`               | The instance hostname.                                                                                                           |
| `account_uid`       | `string`               | The Scaleway organization UUID.                                                                                                  |
| `project_uid`       | `string`               | The Scaleway project UUID.                                                                                                       |
| `type`              | `string`               | The instance type, for example DEV1-S.                                                                                           |
| `tags`              | `[]string`             | The instance tags.                                                                                                               |
| `state_detail`      | `string`               | The instance lifecycle state.                                                                                                    |
| `public_ip`         | `string`               | The public IPv4 address.                                                                                                         |
| `public_ip_id`      | `string`               | The resource ID of the public IP.                                                                                                |
| `public_ip_dynamic` | `bool`                 | True if the public IP is dynamic.                                                                                                |
| `private_ip`        | `string`               | The private IPv4 address.                                                                                                        |
| `ipv6_address`      | `string`               | The public IPv6 address.                                                                                                         |
| `ipv6_netmask`      | `string`               | The IPv6 prefix.                                                                                                                 |
| `ipv6_gateway`      | `string`               | The IPv6 gateway.                                                                                                                |
| `zone`              | `string`               | The availability zone, for example fr-par-1.                                                                                     |
| `platform_id`       | `string`               | The identifier of the Scaleway hardware platform.                                                                                |
| `ssh_public_keys`   | `[]string`             | The SSH public keys of the account.                                                                                              |
| `volumes`           | `[]scaleway.Volume`    | The attached volumes.                                                                                                            |
| `timezone`          | `string`               | The instance timezone from the IMDS, for example Europe/Paris.                                                                   |
| `bootscript`        | `*scaleway.Bootscript` | The bootscript of the instance: its kernel, its initrd and its boot arguments. It is deprecated, and new instances boot locally. |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `id`: OTel `cloud.resource_id`
- `name`: OTel `host.name`
- `hostname`: OCSF `device.hostname`
- `account_uid`: OTel `cloud.account.id`
- `type`: OTel `host.type`
- `zone`: OTel `cloud.availability_zone`

### Volume

| Field         | Type     | Description                                       |
| ------------- | -------- | ------------------------------------------------- |
| `id`          | `string` | The volume UUID.                                  |
| `name`        | `string` | The volume name.                                  |
| `volume_type` | `string` | The volume class, for example `b_ssd` or `l_ssd`. |
| `size`        | `int64`  | The volume size in bytes.                         |
| `export_uri`  | `string` | The NBD export URI. It is internal to Scaleway.   |

### Bootscript

| Field          | Type     | Description                                    |
| -------------- | -------- | ---------------------------------------------- |
| `id`           | `string` | The bootscript ID.                             |
| `title`        | `string` | The bootscript display name.                   |
| `architecture` | `string` | The target architecture, for example `x86_64`. |
| `kernel`       | `string` | The kernel download URL.                       |
| `initrd`       | `string` | The initrd download URL.                       |
| `bootcmdargs`  | `string` | The boot command-line arguments.               |
| `organization` | `string` | The organization that owns the bootscript.     |
| `public`       | `bool`   | True if the bootscript is public.              |

## Platform support

| Platform | Supported                                                               |
| -------- | ----------------------------------------------------------------------- |
| Linux    | ✅                                                                      |
| macOS    | no fact: Scaleway has no macOS hosts, so the collector sends no request |
| Other    | ✅ (data only on a Scaleway VM)                                         |

## Example output

```json
{
  "scaleway": {
    "id": "sc-abc",
    "name": "prod-1",
    "hostname": "prod-1",
    "type": "DEV1-S",
    "public_ip": "51.0.0.1",
    "private_ip": "10.64.0.1",
    "zone": "fr-par-1"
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

g, err := gohai.New(gohai.WithCollectors("scaleway"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.Scaleway != nil {
    fmt.Println("running in", facts.Scaleway.Zone)
}
```

## Enable/disable

```bash
gohai collect --collector.scaleway      # enable (opt-in)
gohai collect --no-collector.scaleway   # disable (default)
gohai collect --category=cloud          # pulls this + all cloud collectors
```

## Dependencies

`dmi`, for the `sys_vendor` of the instance. `/proc/cmdline` is the second
signal.

## Data sources

1. **Gate.** The collector continues when `dmi.Product.VendorName` contains
   `scaleway`, or when `/proc/cmdline`, read through `FS`, contains
   `"scaleway"`. Both checks are not case-sensitive. The cmdline check is the
   same as Ohai's `has_scaleway_cmdline?`. On macOS, where `dmi` has no fact,
   the collector does not read the cmdline, because Scaleway has no macOS hosts.
   Otherwise the collector stops and returns `(nil, nil)`.

2. **Endpoint.** The collector reads one JSON document from
   `http://169.254.42.42/conf?format=json`.

3. **User-Agent.** The User-Agent is `gohai`, the cloudmetadata default.

4. **Timeout.** The timeout is 6 seconds. This is the same as Ohai's
   `read_timeout` in `mixin/scaleway_metadata.rb`.

5. **Failures.** If the endpoint does not answer, or answers with a status that
   is not 2xx, the source is absent. The collector returns `(nil, nil)`, so
   `Facts.Scaleway` is empty and there is no error. Any other failure is an
   error: a body that stops partway, malformed JSON, or a cancelled collection.
   The digitalocean collector uses the same rule.

6. **Transformation.** The collector changes the response in these ways:

   - It moves the fields of the nested `public_ip`, `ipv6` and `location`
     objects to the top level of Info.
   - It changes `ssh_public_keys` from an array of `{key}` objects to a plain
     string array. It skips blank keys.
   - It changes the `volumes` map, which has an index as the key, to a slice.
   - It keeps `bootscript` as a typed substruct, if it is there. `bootscript` is
     deprecated on modern instances and can be null.
   - It copies `timezone` as a simple string.

   All fields that the collector reports are typed. There is no `Raw` field for
   untyped data.

The method is the same as Ohai's `Ohai::Mixin::ScalewayMetadata`. It uses the
same endpoint, the same single JSON GET and the same 6-second timeout.

## Backing library

- [`pkg/gohai/internal/cloudmetadata`](../../pkg/gohai/internal/cloudmetadata/).
  The shared HTTP client of all cloud-provider collectors. Its transport is the
  `HTTP` of the sources, so a fake host can answer the metadata reads.
- [`github.com/avfs/avfs`](https://github.com/avfs/avfs) to read
  `/proc/cmdline`.
