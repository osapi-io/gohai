# Azure

> **Status:** Implemented ✅

## Description

The collector reads the Azure VM metadata from the link-local Instance Metadata
Service at `http://169.254.169.254/metadata/instance`. Each request must have
the `Metadata: true` header. Azure rejects requests without it. At collect time,
the collector **negotiates an api-version** with the service. This is the same
as Ohai's `best_api_version` handshake. If `facts.Azure != nil`, the host is on
Azure.

Detection uses three Linux signals:

- The DMI chassis asset tag is `7783-7084-3265-9085-8269-3286-77`. Each Azure VM
  has this tag, and cloud-init detects Azure by it.
- `/usr/sbin/waagent` or `/usr/bin/waagent` exists. This shows that the Azure
  Linux Agent is installed.
- `/var/lib/dhcp/dhclient.eth0.leases` contains the DHCP option-245 signature
  (`unknown-245`).

The last two are Ohai's chain for hosts that are not Windows. The asset tag
finds a VM that has neither, such as an image with cloud-init and
systemd-networkd. If no signal is there, the collector stops and makes no HTTP
call.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field                            | Type                            | Description                                                                                                              |
| -------------------------------- | ------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `id`                             | `string`                        | The VM UUID.                                                                                                             |
| `name`                           | `string`                        | The VM name.                                                                                                             |
| `type`                           | `string`                        | The VM SKU, for example Standard_D2s_v3.                                                                                 |
| `resource_id`                    | `string`                        | The full ARM resource ID.                                                                                                |
| `resource_group_name`            | `string`                        | The resource group name.                                                                                                 |
| `vm_scale_set_name`              | `string`                        | The VMSS name, if the VM is part of a VMSS.                                                                              |
| `vm_scale_set_id`                | `string`                        | The ARM resource ID of the VMSS, if the VM is part of a VMSS with flexible orchestration.                                |
| `priority`                       | `string`                        | Regular, Low or Spot.                                                                                                    |
| `eviction_policy`                | `string`                        | The spot eviction policy.                                                                                                |
| `region`                         | `string`                        | The Azure region, for example eastus.                                                                                    |
| `zone`                           | `string`                        | The availability zone, for example 1.                                                                                    |
| `physical_zone`                  | `string`                        | The physical zone of the VM, for example useast-AZ01.                                                                    |
| `placement_group_id`             | `string`                        | The placement group.                                                                                                     |
| `platform_fault_domain`          | `string`                        | The fault domain index.                                                                                                  |
| `platform_sub_fault_domain`      | `*int`                          | The sub fault domain index, if the VM has one.                                                                           |
| `platform_update_domain`         | `string`                        | The update domain index.                                                                                                 |
| `account_uid`                    | `string`                        | The Azure subscription UUID.                                                                                             |
| `cloud_partition`                | `string`                        | For example AzurePublicCloud or AzureUSGovernment.                                                                       |
| `offer`                          | `string`                        | The Marketplace offer.                                                                                                   |
| `publisher`                      | `string`                        | The Marketplace publisher.                                                                                               |
| `sku`                            | `string`                        | The Marketplace SKU.                                                                                                     |
| `version`                        | `string`                        | The Marketplace image version.                                                                                           |
| `license_type`                   | `string`                        | The BYO license type.                                                                                                    |
| `os_type`                        | `string`                        | Linux or Windows.                                                                                                        |
| `provider`                       | `string`                        | The Azure RP, usually Microsoft.Compute.                                                                                 |
| `plan`                           | `*azure.Plan`                   | The Marketplace plan.                                                                                                    |
| `storage_profile`                | `*azure.StorageProfile`         | The OS disk, the data disks, the image reference and the resource disk of the VM.                                        |
| `tags`                           | `string`                        | A list of key:value tags, with a semicolon between tags.                                                                 |
| `tags_list`                      | `[]azure.Tag`                   | The parsed tags.                                                                                                         |
| `is_host_compatibility_layer_vm` | `bool`                          | Shows if the VM is a compatibility-layer VM.                                                                             |
| `security_profile`               | `*azure.SecurityProfile`        | The security type, and the secure boot, vTPM and encryption flags.                                                       |
| `public_keys`                    | `[]azure.PublicKey`             | The SSH keys that the profile attaches.                                                                                  |
| `host`                           | `*azure.Host`                   | The Azure Dedicated Host that the VM is pinned to ({id}). Empty on VMs on pooled hosts.                                  |
| `host_group`                     | `*azure.HostGroup`              | The Azure Dedicated Host Group that contains the host.                                                                   |
| `os_profile`                     | `*azure.OSProfile`              | The OS provisioning settings (admin_username, computer_name, disable_password_authentication).                           |
| `additional_capabilities`        | `*azure.AdditionalCapabilities` | The feature switches (hibernation_enabled). The values are Azure string booleans ('true' or 'false').                    |
| `extended_location`              | `*azure.ExtendedLocation`       | A special placement ({name, type}) for edge zones, Azure Arc or Azure Local.                                             |
| `interfaces`                     | `map[string]azure.Interface`    | The VNICs, with the MAC address as the key. The shape is the same as Ohai's metadata.network.interfaces, by MAC address. |
| `public_ipv4`                    | `[]string`                      | The public IPv4 address of each network interface.                                                                       |
| `local_ipv4`                     | `[]string`                      | The private IPv4 address of each network interface.                                                                      |
| `public_ipv6`                    | `[]string`                      | The public IPv6 address of each network interface.                                                                       |
| `local_ipv6`                     | `[]string`                      | The private IPv6 address of each network interface.                                                                      |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `id`: OTel `cloud.resource_id`
- `name`: OTel `host.name`
- `type`: OTel `host.type`
- `region`: OTel `cloud.region`
- `zone`: OTel `cloud.availability_zone`
- `account_uid`: OTel `cloud.account.id`
- `version`: OTel `host.image.version`
- `os_type`: OTel `os.type`
- `interfaces`: OCSF `network_interface`

Each row of the next table is a field inside a field of the table above.

| Field                        | Type       | Description                                         | Schema mapping            |
| ---------------------------- | ---------- | --------------------------------------------------- | ------------------------- |
| `public_ipv4` / `local_ipv4` | `[]string` | Flat lists of the IP addresses of all interfaces.   | No direct schema mapping. |
| `public_ipv6` / `local_ipv6` | `[]string` | Flat lists of the IPv6 addresses of all interfaces. | No direct schema mapping. |

The details of the sub-structs (`Plan`, `StorageProfile`, `Disk`, `ManagedDisk`,
`ImageReference`, `Tag`, `SecurityProfile`, `PublicKey`, `Host`, `HostGroup`,
`OSProfile`, `AdditionalCapabilities`, `ExtendedLocation`, `Interface`,
`IPAddrs`, `IPAddress`, `Subnet`) are on pkg.go.dev.

## Platform support

| Platform | Supported                           |
| -------- | ----------------------------------- |
| Linux    | ✅                                  |
| macOS    | ✅ (useful only on an Azure VM)     |
| Other    | ✅ (only meaningful on an Azure VM) |

## Example output

```json
{
  "azure": {
    "id": "abcd-1234",
    "name": "web-1",
    "type": "Standard_D2s_v3",
    "region": "eastus",
    "zone": "1",
    "account_uid": "sub-uuid",
    "interfaces": {
      "000D3A...": {
        "mac_address": "000D3A...",
        "ipv4": { "ip_addresses": [{ "private_ip": "10.0.0.4" }] }
      }
    }
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("azure"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.Azure != nil {
    fmt.Println(facts.Azure.AccountUID, facts.Azure.Region)
}
```

## Enable/disable

```bash
gohai collect --collector.azure      # enable (opt-in)
gohai collect --no-collector.azure   # disable (default)
gohai collect --category=cloud       # pulls this + all cloud collectors
```

## Dependencies

`dmi`, for the chassis asset tag. When you enable `azure`, the registry enables
`dmi` too. A local Hyper-V VM has the same DMI vendor as Azure,
`Microsoft Corporation`, but not the asset tag, so the vendor alone is not a
signal.

## Data sources

1. **Detection gate:** the collector returns `(nil, nil)` unless one of these is
   true:
   - The `dmi` chassis asset tag is `7783-7084-3265-9085-8269-3286-77`. This
     check is the same as cloud-init's `DataSourceAzure`.
   - `/usr/sbin/waagent` or `/usr/bin/waagent` exists. This shows that the Azure
     Linux Agent is installed. This check is Ohai's `has_waagent?`, with the
     second path added.
   - `/var/lib/dhcp/dhclient.eth0.leases` contains `"unknown-245"`. This check
     is the same as Ohai's `has_dhcp_option_245?`.
2. **API version negotiation:** the collector sends `GET /metadata/instance`
   without `api-version`. Azure returns HTTP 400 with
   `{"newest-versions": [...]}`. The collector compares this list with its list
   of supported versions and selects the latest version in both. If the
   negotiation fails, the collector uses the latest hardcoded version. This is
   the same as Ohai's `best_api_version` in `mixin/azure_metadata.rb`.
3. **Metadata fetch:** `GET /metadata/instance?api-version=<negotiated>`.
4. **Required header:** `Metadata: true`. Azure rejects requests without it. The
   header gives protection against lateral SSRF.
5. **User-Agent:** `gohai` (the cloudmetadata default).
6. **Timeout:** 6 seconds. This is the same as Ohai's `read_timeout`.
7. **Failure handling:** if the transport fails, or Azure returns 404 or an
   other error, the collector returns `(nil, nil)`.
8. **Transformation:** the collector flattens the `compute` sub-object into the
   top-level `Info` (identity, placement, marketplace, tags). It keeps the
   optional nested records as typed sub-structs when Azure gives them: `host`,
   `host_group`, `os_profile`, `additional_capabilities`, `extended_location`,
   `plan`, `storage_profile`, `security_profile` and `public_keys`. It also
   collects the IP addresses of each interface from
   `network.interface[].ipv4/ipv6` into the flat top-level `public_ipv4`,
   `local_ipv4`, `public_ipv6` and `local_ipv6` lists. These lists are in
   addition to the map of interfaces, which has the MAC address as the key.
9. **No user data.** The collector leaves out `userData` and `customData`. They
   often hold provisioning secrets, and facts that a program ships to a central
   store would give them to each reader of that store. Ohai reports them; gohai
   does not.

The method is the same as Ohai's `Ohai::Mixin::AzureMetadata`. These parts are
the same:

- the waagent and DHCP option-245 signals (for hosts that are not Windows)
- the version-negotiation handshake
- the 6s timeout
- the structure of network interfaces, with the MAC as the key

The collector does not implement the detection signals that are specific to
Windows (`C:\WindowsAzure`, the `DhcpDomain` registry key).

## Backing library

- [`pkg/gohai/internal/cloudmetadata`](../../pkg/gohai/internal/cloudmetadata/).
  The shared HTTP client of all cloud-provider collectors. Its transport is the
  `HTTP` of the sources, so a fake host can answer the metadata reads.
