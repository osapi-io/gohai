# Alibaba

> **Status:** Implemented ✅

## Description

The collector reads the Alibaba Cloud ECS instance metadata from the link-local
server at `http://100.100.100.200/2016-01-01/`. Alibaba uses `100.100.100.200`,
not the more usual `169.254.169.254` link-local range. If
`facts.Alibaba != nil`, the host is on Alibaba Cloud.

The collector runs only if the DMI `sys_vendor` contains `"Alibaba"`. This check
is the same as Ohai's `has_ali_dmi?`.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field                             | Type                                  | Description                                                                                                                    |
| --------------------------------- | ------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `id`                              | `string`                              | The ECS instance ID.                                                                                                           |
| `name`                            | `string`                              | The instance display name.                                                                                                     |
| `type`                            | `string`                              | The ECS instance type, for example ecs.g6.large.                                                                               |
| `hostname`                        | `string`                              | The hostname.                                                                                                                  |
| `image_id`                        | `string`                              | The source image ID.                                                                                                           |
| `serial_number`                   | `string`                              | The instance serial.                                                                                                           |
| `network_type`                    | `string`                              | vpc or classic.                                                                                                                |
| `account_uid`                     | `string`                              | The Alibaba Cloud account that owns the instance.                                                                              |
| `source_address`                  | `string`                              | The URL of the package-manager mirror that Alibaba gives for the region.                                                       |
| `region`                          | `string`                              | The region, for example cn-hangzhou.                                                                                           |
| `zone`                            | `string`                              | The availability zone, for example cn-hangzhou-b.                                                                              |
| `virtualization_solution`         | `string`                              | The hypervisor family, for example ECS Virt.                                                                                   |
| `virtualization_solution_version` | `string`                              | The build version of the hypervisor.                                                                                           |
| `spot_termination_time`           | `string`                              | The ISO-8601 warning time for spot termination. Only spot instances have it.                                                   |
| `mac`                             | `string`                              | The MAC of the primary interface.                                                                                              |
| `private_ipv4`                    | `string`                              | The primary private IPv4.                                                                                                      |
| `public_ipv4`                     | `string`                              | The public IPv4 (public-ipv4), else the EIP (eipv4).                                                                           |
| `vpc_id`                          | `string`                              | The VPC ID.                                                                                                                    |
| `vpc_cidr_block`                  | `string`                              | The VPC CIDR.                                                                                                                  |
| `vswitch_id`                      | `string`                              | The vSwitch ID (VPC subnet).                                                                                                   |
| `vswitch_cidr_block`              | `string`                              | The vSwitch CIDR.                                                                                                              |
| `dns_nameservers`                 | `[]string`                            | The configured DNS resolvers.                                                                                                  |
| `ntp_servers`                     | `[]string`                            | The configured NTP servers.                                                                                                    |
| `network_interfaces`              | `map[string]alibaba.NetworkInterface` | Each elastic network interface (ENI), with its MAC as the key: its ID, its IP addresses, its gateway, its VPC and its vSwitch. |
| `max_bandwidth_ingress`           | `int64`                               | The maximum ingress bandwidth (bytes/sec).                                                                                     |
| `max_bandwidth_egress`            | `int64`                               | The maximum egress bandwidth (bytes/sec).                                                                                      |
| `max_connections`                 | `int64`                               | The maximum number of connections that the instance type permits.                                                              |
| `max_packets_per_second`          | `int64`                               | The maximum packet forwarding rate of the instance type, in packets per second.                                                |
| `ram_role_name`                   | `string`                              | The name of the attached RAM role.                                                                                             |
| `disks`                           | `map[string]alibaba.Disk`             | The ID and the name of each attached disk, with its serial number as the key.                                                  |
| `marketplace`                     | `*alibaba.Marketplace`                | The billing data of a Marketplace image. Only Marketplace images have it.                                                      |
| `tags`                            | `map[string]string`                   | The instance tags that the user defined.                                                                                       |
| `public_keys`                     | `[]string`                            | The public keys in OpenSSH format of the key pairs of the instance, in the order of the key pair IDs.                          |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `id`: OTel `cloud.resource_id`
- `name`: OTel `host.name`
- `type`: OTel `host.type`
- `hostname`: OCSF `device.hostname`
- `image_id`: OTel `host.image.id`
- `region`: OTel `cloud.region`
- `zone`: OTel `cloud.availability_zone`
- `mac`: OCSF `network_interface.mac`
- `network_interfaces`: OCSF `network_interface`

### NetworkInterface

| Field                     | Type                | Description                                                                                 |
| ------------------------- | ------------------- | ------------------------------------------------------------------------------------------- |
| `network_interface_id`    | `string`            | The ENI ID (`eni-...`).                                                                     |
| `primary_ip_address`      | `string`            | The primary private IPv4.                                                                   |
| `private_ipv4s`           | `[]string`          | All private IPv4 addresses on this ENI.                                                     |
| `ipv4_prefixes`           | `[]string`          | The delegated IPv4 prefixes.                                                                |
| `netmask`                 | `string`            | The subnet netmask of the primary IP.                                                       |
| `gateway`                 | `string`            | The default gateway of this ENI.                                                            |
| `vpc_id`                  | `string`            | The VPC ID.                                                                                 |
| `vpc_cidr_block`          | `string`            | The VPC IPv4 CIDR.                                                                          |
| `vpc_ipv6_cidr_blocks`    | `[]string`          | The VPC IPv6 CIDRs.                                                                         |
| `vswitch_id`              | `string`            | The vSwitch (subnet) ID.                                                                    |
| `vswitch_cidr_block`      | `string`            | The vSwitch IPv4 CIDR.                                                                      |
| `vswitch_ipv6_cidr_block` | `string`            | The vSwitch IPv6 CIDR.                                                                      |
| `ipv6s`                   | `[]string`          | All IPv6 addresses on this ENI.                                                             |
| `ipv6_prefixes`           | `[]string`          | The delegated IPv6 prefixes.                                                                |
| `ipv6_gateway`            | `string`            | The IPv6 default gateway.                                                                   |
| `ipv4_associations`       | `map[string]string` | The private IPv4 address of each elastic IPv4 address, with the elastic address as the key. |

### Disk

| Field  | Type     | Description                           |
| ------ | -------- | ------------------------------------- |
| `id`   | `string` | The disk resource ID (`d-...`).       |
| `name` | `string` | The disk name that the operator gave. |

### Marketplace

| Field          | Type     | Description                                |
| -------------- | -------- | ------------------------------------------ |
| `product_code` | `string` | The Marketplace product code.              |
| `charge_type`  | `string` | The billing method, for example `PrePaid`. |

## Platform support

| Platform | Supported                                                                    |
| -------- | ---------------------------------------------------------------------------- |
| Linux    | ✅                                                                           |
| macOS    | no fact: Alibaba Cloud has no macOS hosts, so the collector sends no request |
| Other    | ✅ (only meaningful on an Alibaba ECS)                                       |

## Example output

```json
{
  "alibaba": {
    "id": "i-abc",
    "region": "cn-hangzhou",
    "zone": "cn-hangzhou-b",
    "type": "ecs.g6.large",
    "private_ipv4": "172.16.0.5",
    "public_ipv4": "47.1.2.3",
    "vpc_id": "vpc-1",
    "ram_role_name": "ecs-default"
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("alibaba"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.Alibaba != nil {
    fmt.Println(facts.Alibaba.Region, facts.Alibaba.Type)
}
```

## Enable/disable

```bash
gohai collect --collector.alibaba      # enable (opt-in)
gohai collect --no-collector.alibaba   # disable (default)
gohai collect --category=cloud         # pulls this + all cloud collectors
```

## Dependencies

`dmi`. Alibaba writes `"Alibaba Cloud"` as `sys_vendor`. If `dmi` did not run,
the check passes and the collector continues. If `dmi` ran and found no product
table, as in a container or on a host with no `/sys/class/dmi`, the host is not
on Alibaba Cloud, and the collector sends no request.

## Data sources

01. **DMI gate:** the collector continues only if `dmi.Product.VendorName`
    contains `"Alibaba"`. The dmi collector reads `/sys/class/dmi/id/sys_vendor`
    into `Product.VendorName`. Thus this check is the same as Ohai's
    `has_ali_dmi?`.
02. **Endpoint:** `http://100.100.100.200/2016-01-01/`. This link-local address
    is not standard. It is `100.100.100.200`, not `169.254.169.254`.
03. **Recursive walk:** the collector starts at `/` and gets each directory
    listing. A listing has one entry on each line. The collector goes into each
    entry that ends in `/`, and gets each leaf as a value. This algorithm is the
    same as Ohai's `fetch_metadata` in `mixin/alibaba_metadata.rb`. The walk
    goes at most 8 directory levels down, and sends at most 256 requests, so a
    server that lists a directory in itself cannot make it run without end. Ohai
    has no such limit.
04. **`/user-data` excluded:** the collector skips `/user-data`, at the root
    level only. Ohai also skips it. The cloud-init scripts in it can contain
    credentials. The walk also skips a listed name that has a character other
    than a letter, a digit, `_`, `.`, `:` or `-`, and the names `.` and `..`.
    Such a name would change the path or the query of the next request. Ohai
    does not check the names.
05. **Leaf parsing:** the collector keeps each leaf as its trimmed text, and
    reads the bandwidth fields and the limits of the instance type as integers
    from that text. Ohai parses each leaf as JSON first. That turns a numeric
    leaf, such as `owner-account-id`, into a number, which loses digits above
    2^53 and which a text field cannot keep.
06. **Key sanitization:** dashes and slashes in the names of the documented
    structure become underscores in the map keys. The collector removes
    underscores at the end of a key. This is the same as Ohai's `sanitize_key`.
    The walk keeps each entry of a data directory as it is: a disk serial, a
    MAC, a key pair ID and a tag key. Thus the tag key `cost-center` stays
    `cost-center`. Ohai changes it to `cost_center`.
07. **Transformation:** the collector puts the walked tree into the typed
    `Info`. It flattens the identity, location and network fields from
    `meta-data/`. It also adds the nested sub-objects `instance/` (with
    `spot/termination-time` and `instance-type-spec/`), `image/market-place/`,
    `tags/instance/`, `disks/<serial>/` and `network/interfaces/macs/<mac>/`
    (with `ipv4-associations/`). It puts the `openssh-key` of each
    `public-keys/<keypair>/` into `public_keys`, in the order of the key pair
    IDs. All reported fields are typed. There is no `Raw` field for other data.
08. **Deliberately excluded:** of `meta-data/ram/security-credentials/`, the
    walk reads only the listing, which names the role (`ram_role_name`). It
    reads no path below it, which holds a short-lived AccessKey and
    SecurityToken, so the credentials are never fetched or held in memory.
09. **User-Agent:** `gohai` (the cloudmetadata default). Alibaba's metadata
    service filters some requests by User-Agent.
10. **Timeout:** 6 seconds for each request. This is the same as Ohai's
    `read_timeout` + `keep_alive_timeout`. The whole walk also has a deadline,
    `alibaba.WalkTimeout` (30 seconds). Without it, a server that answers the
    first listing and then hangs could hold the walk for 256 requests of 6
    seconds each, about 25 minutes. When the deadline ends, the collector
    returns the context error.
11. **Failure handling:** a path that the server does not answer, such as a 404,
    a 5xx or no connection, is left out: if it is the root listing, the
    collector returns `(nil, nil)`, as for a host that is not on Alibaba.
    Otherwise those fields stay empty in the typed output. Any other failure
    stops the walk and is the collector's error: a cancelled or expired context,
    a response that is more than `cloudmetadata.MaxBody`, or a walk that reaches
    its 256-request limit.

The method is the same as Ohai's `Ohai::Mixin::AlibabaMetadata`. These parts are
the same:

- the endpoint
- the recursive walk
- the key sanitization of the names of the structure
- the `/user-data` removal
- the User-Agent pattern
- the 6s timeout

## Backing library

- [`pkg/gohai/internal/cloudmetadata`](../../pkg/gohai/internal/cloudmetadata/).
  The shared HTTP client of all cloud-provider collectors. Its transport is the
  `HTTP` of the sources, so a fake host can answer the metadata reads.
