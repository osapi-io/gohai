# EC2

> **Status:** Implemented ✅

## Description

The collector reads the AWS EC2 instance metadata from the link-local server at
`http://169.254.169.254/`. By default, it uses IMDSv2, which needs a token. If
the collector cannot reach the token endpoint, it uses IMDSv1. The collector
**negotiates the API version** with the EC2 IMDS. It does not use a fixed
version. `facts.EC2 != nil` is the signal that the host is on EC2.

Detection uses all of Ohai's signals that are not for Windows:

- `dmi.BIOS.Manufacturer` contains `"Amazon"` (the same as
  `has_ec2_amazon_dmi?`)
- `dmi.BIOS.Ver` contains `"amazon"` in lowercase (the same as
  `has_ec2_xen_dmi?`)
- `/sys/hypervisor/uuid` starts with `"ec2"` (the same as `has_ec2_xen_uuid?`)

On macOS, `dmi` has no fact, so only the metadata service can tell an EC2 Mac
instance. There the collector sends the HTTP request. If no signal is found on
Linux, the collector does not send the HTTP request. Otherwise, the collector
reads:

- The `/meta-data/` tree. This is a selected list of paths, and
  `security-groups` and `local-ipv4s` as arrays split on newlines.
- The full subtree of each ENI under
  `/meta-data/network/interfaces/macs/<mac>/`.
- The IAM information, from `iam/info` only. The collector intentionally does
  not read `security-credentials`. Ohai also removes this subtree, because it
  holds secrets.
- The dynamic instance identity document (`accountId`, `region`,
  `availabilityZone`, `instanceId`).

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field                                | Type                              | Description                                                                                                                           |
| ------------------------------------ | --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                                 | `string`                          | The EC2 instance ID.                                                                                                                  |
| `type`                               | `string`                          | The instance type, for example t3.micro.                                                                                              |
| `instance_life_cycle`                | `string`                          | on-demand, spot or scheduled.                                                                                                         |
| `image_id`                           | `string`                          | The ID of the boot AMI.                                                                                                               |
| `ami_launch_index`                   | `string`                          | The launch index in the reservation.                                                                                                  |
| `ami_manifest_path`                  | `string`                          | The legacy manifest path.                                                                                                             |
| `ancestor_ami_ids`                   | `[]string`                        | The IDs of the AMIs that EC2 rebundled to make the boot AMI.                                                                          |
| `architecture`                       | `string`                          | The architecture of the instance, for example x86_64 or arm64.                                                                        |
| `system`                             | `string`                          | The virtualization system of the instance: nitro or xen.                                                                              |
| `pending_time`                       | `string`                          | The time that the instance started, in ISO-8601.                                                                                      |
| `hostname`                           | `string`                          | The hostname that EC2 gives.                                                                                                          |
| `local_hostname`                     | `string`                          | The internal DNS name.                                                                                                                |
| `public_hostname`                    | `string`                          | The public DNS name, if there is one.                                                                                                 |
| `local_ipv4`                         | `string`                          | The primary private IPv4 address.                                                                                                     |
| `local_ipv4s`                        | `[]string`                        | All private IPv4 addresses of the primary interface.                                                                                  |
| `public_ipv4`                        | `string`                          | The primary public IPv4 address.                                                                                                      |
| `ipv6`                               | `string`                          | The IPv6 address of the primary interface.                                                                                            |
| `mac`                                | `string`                          | The MAC address of the primary interface.                                                                                             |
| `security_groups`                    | `[]string`                        | The security group names.                                                                                                             |
| `network_interfaces`                 | `map[string]ec2.NetworkInterface` | Each elastic network interface (ENI), with its MAC as the key: its ID, its IP addresses, its subnet, its VPC and its security groups. |
| `region`                             | `string`                          | The AWS region, for example us-east-1.                                                                                                |
| `zone`                               | `string`                          | The availability zone, for example us-east-1a.                                                                                        |
| `account_uid`                        | `string`                          | The AWS account ID, from the identity document.                                                                                       |
| `availability_zone_id`               | `string`                          | The AZ identifier, for example use1-az1.                                                                                              |
| `group_name`                         | `string`                          | The placement group name.                                                                                                             |
| `host_id`                            | `string`                          | The Dedicated Host ID. It is empty on shared hosts.                                                                                   |
| `partition_number`                   | `string`                          | The partition index, for partition placement.                                                                                         |
| `kernel_id`                          | `string`                          | The legacy paravirtual kernel ID. It is empty on HVM.                                                                                 |
| `ramdisk_id`                         | `string`                          | The legacy paravirtual ramdisk ID.                                                                                                    |
| `instance_action`                    | `string`                          | The pending instance action (none, shutdown, stop, terminate).                                                                        |
| `spot_instance_action`               | `string`                          | The spot lifecycle signal (stop, terminate, hibernate).                                                                               |
| `spot_termination_time`              | `string`                          | The time of the spot termination warning, in ISO-8601.                                                                                |
| `rebalance_notice_time`              | `string`                          | The time of the Spot rebalance recommendation, in ISO-8601.                                                                           |
| `autoscaling_target_lifecycle_state` | `string`                          | The lifecycle state that Auto Scaling moves the instance to, for example InService or Terminated.                                     |
| `services_domain`                    | `string`                          | The domain of the AWS service endpoints. GovCloud and China use a domain that is not amazonaws.com.                                   |
| `cloud_partition`                    | `string`                          | The AWS partition (aws, aws-us-gov, aws-cn).                                                                                          |
| `product_codes`                      | `[]string`                        | The Marketplace product codes of the AMI.                                                                                             |
| `billing_products`                   | `[]string`                        | The billing product codes of the instance, for example of a Windows license.                                                          |
| `devpay_product_codes`               | `[]string`                        | The DevPay product codes of the instance.                                                                                             |
| `public_keys`                        | `[]string`                        | The public keys in OpenSSH format that EC2 adds at launch.                                                                            |
| `block_device_mapping`               | `map[string]string`               | The virtual disk name to the device path, for example ami to /dev/xvda.                                                               |
| `reservation_id`                     | `string`                          | The reservation ID.                                                                                                                   |
| `profile`                            | `string`                          | The virtualization profile (default-hvm).                                                                                             |
| `iam_info`                           | `*ec2.IAMInstanceInfo`            | The IAM instance profile of the instance: its ARN, its ID and the time of its last update. The collector does not read credentials.   |
| `instance_monitoring`                | `string`                          | The state of CloudWatch detailed monitoring: enabled or disabled.                                                                     |
| `tags`                               | `map[string]string`               | The instance tags, with the tag key as the key. EC2 gives them only when the instance permits tags in the metadata.                   |
| `api_version`                        | `string`                          | The IMDS API version that the collector negotiated.                                                                                   |

<!-- END fields -->

These fields have a schema mapping.
[`schemas/field-mapping.md`](../../schemas/field-mapping.md) has the mapping of
each field.

- `id`: OTel `cloud.resource_id`
- `type`: OTel `host.type`
- `image_id`: OTel `host.image.id`
- `local_hostname`: OCSF `device.hostname`
- `mac`: OCSF `network_interface.mac`
- `region`: OTel `cloud.region`
- `zone`: OTel `cloud.availability_zone`
- `account_uid`: OTel `cloud.account.id`
- `network_interfaces`: OCSF `network_interface`
- `architecture`: OCSF `device_hw_info.cpu_architecture`

### NetworkInterface

| Field                     | Type                | Description                                                                               |
| ------------------------- | ------------------- | ----------------------------------------------------------------------------------------- |
| `device_number`           | `string`            | The ENI device-number index.                                                              |
| `interface_id`            | `string`            | The ENI ID (`eni-xxx`).                                                                   |
| `local_hostname`          | `string`            | The internal DNS name of this ENI.                                                        |
| `local_ipv4s`             | `[]string`          | All private IPv4 addresses of this ENI.                                                   |
| `mac`                     | `string`            | The MAC address.                                                                          |
| `network_card_index`      | `string`            | The network card index.                                                                   |
| `owner_id`                | `string`            | The account that owns the ENI.                                                            |
| `public_hostname`         | `string`            | The public DNS name of this ENI.                                                          |
| `public_ipv4s`            | `[]string`          | All public IPv4 addresses of this ENI.                                                    |
| `security_group_ids`      | `[]string`          | The security group IDs.                                                                   |
| `security_groups`         | `[]string`          | The security group names.                                                                 |
| `subnet_id`               | `string`            | The subnet ID.                                                                            |
| `subnet_ipv4_cidr_block`  | `string`            | The subnet IPv4 CIDR.                                                                     |
| `subnet_ipv6_cidr_blocks` | `[]string`          | The subnet IPv6 CIDRs.                                                                    |
| `vpc_id`                  | `string`            | The VPC ID.                                                                               |
| `vpc_ipv4_cidr_block`     | `string`            | The VPC IPv4 CIDR.                                                                        |
| `vpc_ipv4_cidr_blocks`    | `[]string`          | The VPC IPv4 CIDRs.                                                                       |
| `vpc_ipv6_cidr_blocks`    | `[]string`          | The VPC IPv6 CIDRs.                                                                       |
| `ipv6s`                   | `[]string`          | All IPv6 addresses of this ENI.                                                           |
| `ipv4_associations`       | `map[string]string` | The private IPv4 address of each public IPv4 address, with the public address as the key. |
| `ipv6_prefixes`           | `[]string`          | The IPv6 prefixes of this ENI.                                                            |

### IAMInstanceInfo

| Field                  | Type     | Description                               |
| ---------------------- | -------- | ----------------------------------------- |
| `code`                 | `string` | `Success` or an error code.               |
| `last_updated`         | `string` | The time of the last rotation.            |
| `instance_profile_arn` | `string` | The full ARN of the attached IAM profile. |
| `instance_profile_id`  | `string` | The IAM profile ID.                       |

The collector **intentionally does not read** `security-credentials` (the access
keys). Ohai also removes this subtree, because it holds secrets.

## Platform support

| Platform | Supported                           |
| -------- | ----------------------------------- |
| Linux    | ✅                                  |
| macOS    | ✅ (useful only on an EC2 instance) |
| Other    | ✅ (useful only on an EC2 instance) |

## Example output

```json
{
  "ec2": {
    "id": "i-abc",
    "type": "t3.micro",
    "region": "us-east-1",
    "zone": "us-east-1a",
    "local_ipv4": "10.0.0.5",
    "public_ipv4": "1.2.3.4",
    "account_uid": "123456789012",
    "iam_info": {
      "code": "Success",
      "instance_profile_arn": "arn:aws:iam::123456789012:instance-profile/web"
    }
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("ec2"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.EC2 != nil {
    fmt.Println(facts.EC2.Region, facts.EC2.AccountUID)
}
```

## Enable/disable

```bash
gohai collect --collector.ec2      # enable (opt-in)
gohai collect --no-collector.ec2   # disable (default)
gohai collect --category=cloud     # pulls this + all cloud collectors
```

## Dependencies

`dmi`. EC2 writes `"Amazon"` or `"Amazon EC2"` as `bios_vendor`. On Xen hosts,
`bios_version` contains `amazon`. The collector also checks
`/sys/hypervisor/uuid`, for Xen PV instances and older HVM instances on Xen. If
dmi did not run, the check fails open: the collector continues to the HTTP
request. On macOS, dmi has no fact, so the collector also continues to the HTTP
request. This is how it finds an EC2 Mac instance.

## Data sources

01. **Detection.** The collector continues if one of these signals is found:

    - `dmi.BIOS.Manufacturer` contains `"Amazon"` (Ohai's `has_ec2_amazon_dmi?`)
    - `dmi.BIOS.Ver` contains `"amazon"` in lowercase (Ohai's
      `has_ec2_xen_dmi?`). This finds HVM instances on Xen-based hypervisors.
    - `/sys/hypervisor/uuid` starts with `"ec2"` (Ohai's `has_ec2_xen_uuid?`)
    - `dmi` has no fact, as when it did not run or on macOS. Ohai has no signal
      for an EC2 Mac instance, so on macOS this one is gohai's.

02. **IMDSv2 token.** The collector sends `PUT /latest/api/token` with
    `X-aws-ec2-metadata-token-ttl-seconds: 60`. The response body is the token.
    If the response is 404, the collector uses IMDSv1 and sends no token header
    on the subsequent reads. Ohai does the same.

03. **API version negotiation.** `GET /` gives the versions that EC2 knows, one
    on each line. The collector compares this list with its
    `supportedAPIVersions` allowlist and selects the latest version that is in
    both. The allowlist is the same set as Ohai's `EC2_SUPPORTED_VERSIONS`. If
    the negotiation fails, the collector uses `"latest"`. EC2 uses `"latest"` as
    an alias for its newest supported version. The negotiation fails on a
    transport error, a 404, no common version, or an empty body. This is the
    same as Ohai's `best_api_version` handshake.

04. **Meta-data tree.** The collector sends a GET request for each path in a
    selected list of `/<version>/meta-data/*` paths. The list has the main
    identity and network fields. It also has:

    - The placement subpaths (`placement/availability-zone-id`,
      `placement/group-name`, `placement/host-id`,
      `placement/partition-number`).
    - The legacy paravirtual boot paths (`kernel-id`, `ramdisk-id`).
    - The lifecycle signals (`instance-action`, `spot/instance-action`,
      `spot/termination-time`).
    - `product-codes`.
    - The `services/{domain,partition}` endpoints. The collector needs them to
      tell GovCloud and China from the commercial partition.
    - `autoscaling/target-lifecycle-state`, `ipv6` and `system`.
    - `/<version>/dynamic/fws/instance-monitoring`, which gives `enabled` or
      `disabled`.

    The collector splits `security-groups`, `local-ipv4s`, `product-codes` and
    `ancestor-ami-ids` on newlines into arrays. This is the same as Ohai's
    `EC2_ARRAY_VALUES`. The body of `events/recommendations/rebalance` is JSON.
    The collector keeps its `noticeTime` as `rebalance_notice_time`.

05. **ENI subtree.** The collector reads
    `/<version>/meta-data/network/interfaces/macs/` to list the ENIs. Then it
    reads the subdirectory of each MAC recursively, and fills the typed
    `NetworkInterface` (subnet, VPC, security groups, IP arrays). This is the
    same as Ohai's `fetch_dir_metadata` for `EC2_ARRAY_DIR`.

06. **Directory listings.** The collector reads these listings into typed
    collections. It does not store them as raw text:

    - `GET /<version>/meta-data/public-keys/` gives lines such as `0=my-key`.
      For each index, the collector reads `public-keys/<i>/openssh-key`. It adds
      the OpenSSH-format string to `public_keys[]`. If a line has no `=`
      delimiter, or if the read of one key fails, the collector continues.
    - `GET /<version>/meta-data/block-device-mapping/` lists the virtual names
      (`ami`, `root`, `ebs1` and others). The collector reads each leaf and
      stores it in `block_device_mapping[<name>] = <device-path>`. This is the
      same shape that Ohai gives under `block_device_mapping`.
    - `GET /<version>/meta-data/tags/instance/` lists the tag keys. The
      collector reads each tag into `tags[<key>]`. EC2 gives the tags only when
      the instance permits tags in the metadata.
    - `ipv4-associations/` of each ENI lists its public IPv4 addresses. The
      collector reads the private address of each one into
      `ipv4_associations[<public-address>]`.
    - The collector skips a listed name, index or MAC that has a character other
      than a letter, a digit, `_`, `.`, `:` or `-`, and the names `.` and `..`.
      Such a name would change the path or the query of the next request.

07. **Security filter.** The collector removes
    `identity_credentials_ec2_security_credentials_ec2_instance` from all lists
    that it splits on newlines. Ohai also skips this item explicitly.

08. **IAM information.** The collector sends `GET /<version>/meta-data/iam/info`
    and parses the response as JSON. It intentionally does NOT read
    `iam/security-credentials/<role>/`, because that path contains short-lived
    AWS access keys. Ohai also removes these secrets.

09. **Identity document.** The collector sends
    `GET /<version>/dynamic/instance-identity/document`. The response is JSON
    with `accountId`, `region`, `availabilityZone` and `instanceId`. These
    values fill the top-level fields when the meta-data tree does not give them.
    The document also gives `architecture`, `billingProducts`,
    `devpayProductCodes` and `pendingTime`, which only the document has.

10. **No user-data.** The collector does not read `/user-data/`. User-data often
    holds cloud-init passwords and bootstrap tokens, and facts that a program
    ships to a central store would give them to each reader of that store. Ohai
    reports it; gohai does not.

11. **User-Agent.** `gohai` (the cloudmetadata default).

12. **Timeout.** 10 seconds for each request. This is the same as Ohai's
    `read_timeout` and `keep_alive_timeout`. The whole collection also has a
    deadline, `ec2.WalkTimeout` (30 seconds), so an IMDS that answers the first
    request and then hangs cannot hold it for minutes. When the deadline ends,
    the collector returns the context error with the metadata read so far. The
    deadline is less than the 60 second life of the IMDSv2 token, so the token
    cannot expire during a walk.

13. **Failures.** A path that the IMDS does not answer, such as a 404, a 429, a
    5xx or no connection, is left out: if it is the first request (`/ami-id`),
    the collector returns `(nil, nil)`, as for a host that is not on EC2.
    Otherwise that field keeps its zero value. Any other failure stops the walk:
    the walk deadline, or a response that is more than `cloudmetadata.MaxBody`.
    The metadata read before it is kept with the error, so the status is
    `partial` and a half-read instance never looks like a full one. A failure of
    the first request, or a cancelled context, gives no fact.

The method is the same as Ohai's `Ohai::Mixin::Ec2Metadata`. These parts are the
same:

- the change from IMDSv2 to IMDSv1
- the version negotiation
- the recursive ENI read
- the security filters
- the 10 s timeout

gohai does not implement the Windows signal
(`Win32_ComputerSystemProduct.identifyingnumber`).

## Backing library

- [`pkg/gohai/internal/cloudmetadata`](../../pkg/gohai/internal/cloudmetadata/).
  The shared HTTP client of all cloud-provider collectors. Its transport is the
  `HTTP` of the sources, so a fake host can answer the metadata reads. It does
  not follow a redirect: a 3xx answer is a failure. A redirect would send the
  request again, with its token headers, to the host that the redirect names.
