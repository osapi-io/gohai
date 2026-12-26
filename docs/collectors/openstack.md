# OpenStack

> **Status:** Implemented ✅

## Description

The collector reads the OpenStack (Nova) instance metadata from the link-local
server at `http://169.254.169.254/`. OpenStack gives two sources on purpose. One
is an EC2-compatible metadata service under `/latest/meta-data/...`. The other
is a Nova document with more data, at `/openstack/latest/meta_data.json`. gohai
reads both. If `facts.OpenStack != nil`, the host is an OpenStack instance.

The collector does the detection only if the DMI `product.name` contains
`"OpenStack"`. Ohai's plugin uses the openstack signal of the virtualization
plugin, and that signal reads DMI. gohai reads DMI directly, with the same
result.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field                  | Type                 | Description                                                                                                                                        |
| ---------------------- | -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                   | `string`             | The instance ID from the EC2-compatible tree.                                                                                                      |
| `type`                 | `string`             | The instance flavor, for example m1.small.                                                                                                         |
| `hostname`             | `string`             | The hostname.                                                                                                                                      |
| `local_hostname`       | `string`             | The internal DNS name.                                                                                                                             |
| `public_hostname`      | `string`             | The public DNS name.                                                                                                                               |
| `zone`                 | `string`             | The Nova availability zone.                                                                                                                        |
| `local_ipv4`           | `string`             | The primary private IPv4 address.                                                                                                                  |
| `public_ipv4`          | `string`             | The primary public IPv4 address.                                                                                                                   |
| `security_groups`      | `[]string`           | The attached security groups.                                                                                                                      |
| `image_id`             | `string`             | The AMI ID from the EC2-compatible tree.                                                                                                           |
| `ami_manifest_path`    | `string`             | The legacy manifest path.                                                                                                                          |
| `kernel_id`            | `string`             | The boot kernel image.                                                                                                                             |
| `ramdisk_id`           | `string`             | The boot ramdisk image.                                                                                                                            |
| `block_device_mapping` | `map[string]string`  | The virtual disk name to the device, for example ami to vda.                                                                                       |
| `instance_action`      | `string`             | The pending instance action, for example none.                                                                                                     |
| `reservation_id`       | `string`             | The reservation ID from the EC2-compatible tree.                                                                                                   |
| `name`                 | `string`             | The Nova name field.                                                                                                                               |
| `project_uid`          | `string`             | The Nova project ID.                                                                                                                               |
| `uuid`                 | `string`             | The Nova UUID.                                                                                                                                     |
| `launch_index`         | `*int`               | The Nova launch_index. This is the position of the instance in a launch request for many instances.                                                |
| `public_keys`          | `map[string]string`  | A map of the SSH keys, from name to key.                                                                                                           |
| `public_key_types`     | `map[string]string`  | A map of the type of each public key, from name to type: ssh or x509.                                                                              |
| `devices`              | `[]openstack.Device` | The list of attached devices, from meta_data.json: type, bus, serial, path, address, mac, tags.                                                    |
| `provider`             | `string`             | 'openstack' or 'dreamhost'. Old Dreamhost OpenStack images had a dhc-user account. The value is the same as the provider of Ohai's openstack fact. |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `id`: OTel `cloud.resource_id`
- `type`: OTel `host.type`
- `hostname`: OCSF `device.hostname`
- `zone`: OTel `cloud.availability_zone`
- `image_id`: OTel `host.image.id`
- `name`: OTel `host.name`
- `project_uid`: OTel `cloud.account.id`

The collector does not read three fields of meta_data.json. `network_info` holds
Neutron data that is different for each deployment. `random_seed` is sensitive
and has no inventory value. `meta` holds the key-value pairs that the user sets,
which Nova passes as data to software in the guest, not labels of the instance.

## Platform support

| Platform | Supported                                                                |
| -------- | ------------------------------------------------------------------------ |
| Linux    | ✅                                                                       |
| macOS    | no fact: OpenStack has no macOS hosts, so the collector sends no request |
| Other    | ✅ (only meaningful on an OpenStack VM)                                  |

## Example output

```json
{
  "openstack": {
    "id": "i-abc",
    "type": "m1.small",
    "zone": "nova",
    "local_ipv4": "10.0.0.5",
    "uuid": "uuid-xxx",
    "project_uid": "proj-1"
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("openstack"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.OpenStack != nil {
    fmt.Println(facts.OpenStack.ProjectUID, facts.OpenStack.Zone)
}
```

## Enable/disable

```bash
gohai collect --collector.openstack      # enable (opt-in)
gohai collect --no-collector.openstack   # disable (default)
gohai collect --category=cloud           # pulls this + all cloud collectors
```

## Dependencies

`dmi`. OpenStack writes `"OpenStack Nova"` or a similar value as `product_name`.
If `dmi` has no fact, as when it did not run, the collector fails open and
continues. On macOS, where `dmi` has no fact, the collector sends no request,
because OpenStack has no macOS hosts. A host whose DMI has no product table,
such as a container, is not OpenStack, and the collector does not probe it.

## Data sources

1. **DMI gate.** The collector continues only if `dmi.Product.Name` contains
   `"OpenStack"`. This is the same as the gate of Ohai's virtualization plugin,
   which also reads DMI.
2. **EC2-compatible tree.** The collector starts at `/latest/meta-data/` and
   reads the directory listings recursively. An entry that ends in `/` is a
   subdirectory, and the collector reads it too. Other entries are leaves. This
   is the same as Ohai's `fetch_metadata` method for the EC2-compatible tree.
   This tree gives the identity, placement and network fields: `id`, `type`,
   `image_id`, `kernel_id`, `ramdisk_id`, `reservation_id`, `local_ipv4`,
   `public_ipv4`, `zone`, `security_groups`, `block_device_mapping` and others.
3. **Nova endpoint.** The collector reads
   `GET /openstack/latest/meta_data.json`, the Nova document with more data.
   This document gives `uuid`, `name`, `project_uid`, `hostname`,
   `launch_index`, `public_keys`, `public_key_types` from `keys[]`, and the
   `devices[]` list of attached devices (type, bus, serial, path, address, mac,
   tags). If the EC2-compatible tree did not give `zone` or `hostname`, this
   document gives them. The collector does not read `network_info` and
   `random_seed`, on purpose. `network_info` is Neutron data that is different
   for each deployment. `random_seed` is sensitive and has no inventory value.
4. **Provider field.** The collector reads `/etc/passwd` for a `dhc-user` entry.
   If the entry is there, the value is `"dreamhost"`. If not, the value is
   `"openstack"`. This is the same as Ohai's `openstack_provider`.
5. **User-Agent.** The User-Agent is `gohai`, the cloudmetadata default.
6. **Timeout.** The timeout is 2 seconds. This is Ohai's default. Ohai lets you
   change it, but gohai uses the cloudmetadata default.
7. **Failures.** A document, directory or value that gets no answer or a 404 is
   not there, and is skipped. If neither the EC2-compatible tree nor the Nova
   document is there, the collector returns `(nil, nil)`. One source alone is
   sufficient to give an Info with data. When `dmi` did not run, so nothing has
   said the host is on OpenStack, any 4xx is also "not there", because it comes
   from another service. Any other failure is an error: an HTTP 5xx, a 4xx on a
   host that DMI says is on OpenStack, a Nova document that isn't valid JSON, or
   a cancelled context.

The method is the same as the recursive read of Ohai's
`Ohai::Mixin::Ec2Metadata`, which the openstack plugin also uses. Like Ohai,
gohai also reads the Nova document and finds the provider (dreamhost).

## Backing library

- [`pkg/gohai/internal/cloudmetadata`](../../pkg/gohai/internal/cloudmetadata/).
  The shared HTTP client of all cloud-provider collectors. Its transport is the
  `HTTP` of the sources, so a fake host can answer the metadata reads.
