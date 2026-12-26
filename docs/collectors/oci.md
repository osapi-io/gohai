# OCI

> **Status:** Implemented ✅

## Description

The collector reads the Oracle Cloud Infrastructure instance metadata from the
link-local server at `http://169.254.169.254/opc/v2/`. It reads three different
JSON endpoints: `/instance`, `/vnics` and `/allVolumeAttachments`. If
`facts.OCI != nil`, the host is an OCI instance.

The collector keeps one key of the `metadata` key-value pairs of `/instance`:
`ssh_authorized_keys`. Each line of it is an SSH public key, and `public_keys`
has each key. The other pairs and `user_data` are data that OCI passes to
software in the guest, not labels of the instance. Thus the collector does not
keep them.

The collector does the detection only if the DMI `chassis.asset_tag` contains
`"OracleCloud.com"`. This is the same as Ohai's `oci_chassis_asset_tag?` regex.
Each request has the literal `Authorization: Bearer Oracle` header that OCI's
IMDSv2 requires. This value is not a real JWT. It is a fixed secret that OCI
sets.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field                   | Type                              | Description                                                                                                                                                            |
| ----------------------- | --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                    | `string`                          | The instance OCID.                                                                                                                                                     |
| `name`                  | `string`                          | The instance display name.                                                                                                                                             |
| `hostname`              | `string`                          | The instance hostname.                                                                                                                                                 |
| `type`                  | `string`                          | The compute shape, for example VM.Standard.E4.Flex.                                                                                                                    |
| `shape_config`          | `*oci.ShapeConfig`                | The resource profile of the shape.                                                                                                                                     |
| `image_id`              | `string`                          | The image OCID.                                                                                                                                                        |
| `region`                | `string`                          | The short code of the region, for example phx.                                                                                                                         |
| `canonical_region_name` | `string`                          | The full region name, for example us-phoenix-1.                                                                                                                        |
| `zone`                  | `string`                          | The OCI availability domain.                                                                                                                                           |
| `ad_name`               | `string`                          | The name of the availability domain in its region, for example iad-ad-1.                                                                                               |
| `fault_domain`          | `string`                          | The OCI fault domain.                                                                                                                                                  |
| `compartment_id`        | `string`                          | The compartment OCID.                                                                                                                                                  |
| `account_uid`           | `string`                          | The tenancy OCID.                                                                                                                                                      |
| `state`                 | `string`                          | The lifecycle state, for example RUNNING.                                                                                                                              |
| `time_created`          | `int64`                           | The creation time, in Unix milliseconds.                                                                                                                               |
| `defined_tags`          | `map[string]map[string]string`    | The OCI defined tags, by tag namespace, then by tag key, such as {'Operations': {'CostCenter': '42'}}.                                                                 |
| `freeform_tags`         | `map[string]string`               | The OCI free-form tags.                                                                                                                                                |
| `region_info`           | `*oci.RegionInfo`                 | A subrecord that identifies the geographic location.                                                                                                                   |
| `public_keys`           | `[]string`                        | The SSH public keys of the instance, from metadata.ssh_authorized_keys.                                                                                                |
| `agent_config`          | `*oci.AgentConfig`                | The Oracle Cloud Agent state: the management, monitoring and plugin switches, and the desired state of each plugin.                                                    |
| `availability_config`   | `*oci.AvailabilityConfig`         | The recovery preferences for maintenance: live migration and the recovery action.                                                                                      |
| `instance_pool_id`      | `string`                          | The OCID of the parent instance pool. It is empty on stand-alone VMs.                                                                                                  |
| `dedicated_vm_host_id`  | `string`                          | The OCID of the dedicated VM host. It is empty on shared infrastructure.                                                                                               |
| `launch_options`        | `*oci.LaunchOptions`              | The VM configuration at launch: boot volume type, firmware, network type and encryption in transit.                                                                    |
| `source_details`        | `*oci.SourceDetails`              | The image or boot volume source data: source_type, image_id, boot_volume_size_in_gbs, kms_key_id.                                                                      |
| `platform_config`       | `*oci.PlatformConfig`             | The platform configuration of the shape. Its type, such as AMD_VM or AMD_MILAN_BM, decides which other fields OCI gives.                                               |
| `vnics`                 | `[]oci.VNIC`                      | Each virtual NIC: its private IPv4 and IPv6 addresses, its MAC, its VLAN tag, its subnets and its virtual routers.                                                     |
| `volume_attachments`    | `map[string]oci.VolumeAttachment` | Each attached volume, with its attachment OCID as the key, as Ohai's metadata.volumes has them: its type, its volume, its device, its state and its multipath devices. |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `id`: OTel `cloud.resource_id`
- `name`: OTel `host.name`
- `hostname`: OCSF `device.hostname`
- `type`: OTel `host.type`
- `image_id`: OTel `host.image.id`
- `region`: OTel `cloud.region`
- `zone`: OTel `cloud.availability_zone`
- `compartment_id`: OTel `cloud.account.id`
- `vnics`: OCSF `network_interface`

### ShapeConfig

| Field                          | Type      | Description                                 |
| ------------------------------ | --------- | ------------------------------------------- |
| `ocpus`                        | `float64` | The number of Oracle CPUs.                  |
| `memory_in_gbs`                | `float64` | The memory in GB.                           |
| `networking_bandwidth_in_gbps` | `float64` | The network bandwidth.                      |
| `max_vnic_attachments`         | `int`     | The maximum number of VNICs for this shape. |
| `gpus`                         | `int`     | The number of GPUs.                         |

### RegionInfo

| Field                    | Type     | Description                                       |
| ------------------------ | -------- | ------------------------------------------------- |
| `realm_key`              | `string` | The realm identifier.                             |
| `realm_domain_component` | `string` | The DNS domain component of the realm.            |
| `region_key`             | `string` | The short key of the region, for example `PHX`.   |
| `region_identifier`      | `string` | The full region name, for example `us-phoenix-1`. |

### VNIC

| Field                        | Type       | Description                                           |
| ---------------------------- | ---------- | ----------------------------------------------------- |
| `vnic_id`                    | `string`   | The VNIC OCID.                                        |
| `private_ip`                 | `string`   | The private IPv4 address.                             |
| `vlan_tag`                   | `*int`     | The 802.1Q VLAN tag.                                  |
| `mac_addr`                   | `string`   | The MAC address.                                      |
| `virtual_router_ip`          | `string`   | The IP address of the virtual router (the gateway).   |
| `subnet_cidr_block`          | `string`   | The subnet CIDR.                                      |
| `nic_index`                  | `*int`     | The NIC index.                                        |
| `secondary_private_ips`      | `[]string` | The other private IPv4 addresses of the VNIC.         |
| `secondary_private_ip_cidrs` | `[]string` | The other private IPv4 addresses, in CIDR form.       |
| `subnet_cidr_blocks`         | `[]string` | The IPv4 CIDRs of the subnet.                         |
| `ipv6_addresses`             | `[]string` | The IPv6 addresses of the VNIC.                       |
| `ipv6_address_cidrs`         | `[]string` | The IPv6 addresses, in CIDR form.                     |
| `ipv6_subnet_cidr_block`     | `string`   | The IPv6 CIDR of the subnet.                          |
| `ipv6_subnet_cidr_blocks`    | `[]string` | The IPv6 CIDRs of the subnet.                         |
| `ipv6_virtual_router_ip`     | `string`   | The IPv6 address of the virtual router (the gateway). |

### VolumeAttachment

| Field                   | Type                    | Description                                                                            |
| ----------------------- | ----------------------- | -------------------------------------------------------------------------------------- |
| `id`                    | `string`                | The attachment OCID.                                                                   |
| `attachment_type`       | `string`                | `paravirtualized` or `iscsi`.                                                          |
| `display_name`          | `string`                | The display name of the attachment.                                                    |
| `volume_id`             | `string`                | The volume OCID.                                                                       |
| `is_read_only`          | `bool`                  | True if the attachment is read-only.                                                   |
| `lifecycle_state`       | `string`                | The lifecycle state of the attachment.                                                 |
| `device`                | `string`                | The device path on the instance.                                                       |
| `iqn`                   | `string`                | The iSCSI IQN. Only for iSCSI.                                                         |
| `ipv4`                  | `string`                | The IPv4 address of the iSCSI target.                                                  |
| `port`                  | `int`                   | The port of the iSCSI target.                                                          |
| `encryption_in_transit` | `bool`                  | True if encryption in transit is on.                                                   |
| `multipath_devices`     | `[]oci.MultipathDevice` | The other iSCSI paths of a multipath attachment: the `ipv4`, `iqn` and `port` of each. |

## Platform support

| Platform | Supported                                                          |
| -------- | ------------------------------------------------------------------ |
| Linux    | ✅                                                                 |
| macOS    | no fact: OCI has no macOS hosts, so the collector sends no request |
| Other    | ✅ (only meaningful on an OCI instance)                            |

## Example output

```json
{
  "oci": {
    "id": "ocid1.instance.oc1.phx.xxx",
    "type": "VM.Standard.E4.Flex",
    "region": "phx",
    "zone": "pPrU:PHX-AD-1",
    "compartment_id": "ocid1.compartment.oc1..zzz",
    "vnics": [{ "private_ip": "10.0.1.5", "mac_addr": "02:00:17:01:02:03" }]
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("oci"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.OCI != nil {
    fmt.Println("running on OCI,", facts.OCI.CanonicalRegionName)
}
```

## Enable/disable

```bash
gohai collect --collector.oci      # enable (opt-in)
gohai collect --no-collector.oci   # disable (default)
gohai collect --category=cloud     # pulls this + all cloud collectors
```

## Dependencies

`dmi`. OCI writes `"OracleCloud.com"` into the chassis asset tag. The collector
continues only if the asset tag contains this substring. If `dmi` has no fact,
as when it did not run, the collector fails open and continues. On macOS, where
`dmi` has no fact, the collector sends no request, because OCI has no macOS
hosts. A host whose DMI has no such table, such as a container, is not this
cloud, and the collector does not probe it. A cancelled collection is an error,
not a host without metadata.

## Data sources

1. **DMI gate.** The collector continues only if `dmi.Chassis.AssetTag` contains
   `"OracleCloud.com"`. This is the same as Ohai's `oci_chassis_asset_tag?`.
2. **Endpoints.** The collector reads three JSON documents:
   `GET /opc/v2/instance`, `GET /opc/v2/vnics` and
   `GET /opc/v2/allVolumeAttachments`.
3. **Required header.** Each request has the literal header
   `Authorization: Bearer Oracle`.
4. **User-Agent.** The User-Agent is `gohai`, the cloudmetadata default.
5. **Timeout.** The timeout is 6 seconds. This is the same as Ohai's
   `read_timeout` in `mixin/oci_metadata.rb`.
6. **Failures.** If the instance document gets no answer or a 404, the host is
   not on OCI, and the collector returns `(nil, nil)`. If `/vnics` or
   `/allVolumeAttachments` returns 404, as small shapes do, that section stays
   empty. When `dmi` did not run, so nothing has said the host is on OCI, any
   4xx is also "not there", because it comes from another service. Any other
   failure of a document is an error: an HTTP 5xx, a 4xx on a host that DMI says
   is on OCI, malformed JSON, or a cancelled context.
7. **Transformation.** The collector unmarshals the raw camelCase fields and
   maps them to snake_case in the typed Info. The instance document can have
   optional subobjects: `agent_config`, `availability_config`, `launch_options`
   and `source_details`. If they are there, they become typed nested records.
   `platform_config` is a typed record too. Its fields are the union of the
   `PlatformConfig` types of the OCI Core Services API, which
   `core/*_platform_config.go` of oci-go-sdk has: a virtual machine shape gives
   the five boot and memory settings, and a bare metal shape gives more, such as
   `numa_nodes_per_socket` and `config_map`. A setting is a pointer to a bool,
   because OCI leaves out a setting that the platform does not have, and `false`
   is a setting. The collector copies `instance_pool_id` and
   `dedicated_vm_host_id` directly from the instance document. They are empty on
   stand-alone VMs and on shared infrastructure. The OCID of each volume
   attachment is its key. This is the same as Ohai's `metadata.volumes[<id>]`
   output shape.

The method is the same as Ohai's `Ohai::Mixin::OciMetadata`. It uses the same
endpoint, the same auth header, the same three reads, the same volume keys and
the same 6-second timeout.

## Backing library

- [`pkg/gohai/internal/cloudmetadata`](../../pkg/gohai/internal/cloudmetadata/).
  The shared HTTP client of all cloud-provider collectors. Its transport is the
  `HTTP` of the sources, so a fake host can answer the metadata reads.
