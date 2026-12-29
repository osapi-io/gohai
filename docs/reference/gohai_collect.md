# gohai collect

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Collect system facts.

```text
It prints the facts as JSON: the default set of collectors, or the
collectors that the flags select. gohai collector list shows each
collector, and whether it runs by default.

The JSON of --format ohai also has _gohai: the version of gohai and each
extension of the binary, as gohai version --json lists them. A reader of
stored facts reads from it which schemas the facts need.

Output formats:
  --format ohai    Collector-centric JSON (default)
  --format ocsf    OCSF inventory_info event (class_uid 5001)
```

## Usage

```text
gohai collect [flags]
```

## Examples

```bash
gohai collect --pretty
gohai collect --format ocsf --pretty
gohai collect --no-defaults --collector.cpu --collector.memory
gohai collect --pretty | gohai validate
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--category` | stringSlice |  | enable every collector in a category (repeatable): system, hardware, network, cloud, virtualization, security, software, users, linux, misc |
| `--collector.alibaba` | bool |  | Enable the alibaba collector |
| `--collector.apparmor` | bool |  | Enable the apparmor collector |
| `--collector.azure` | bool |  | Enable the azure collector |
| `--collector.block_device` | bool |  | Enable the block_device collector |
| `--collector.ca_certificates` | bool |  | Enable the ca_certificates collector |
| `--collector.cgroup` | bool |  | Enable the cgroup collector |
| `--collector.command` | bool |  | Enable the command collector |
| `--collector.cpu` | bool |  | Enable the cpu collector |
| `--collector.digital_ocean` | bool |  | Enable the digital_ocean collector |
| `--collector.disk` | bool |  | Enable the disk collector |
| `--collector.dmi` | bool |  | Enable the dmi collector |
| `--collector.dns` | bool |  | Enable the dns collector |
| `--collector.docker` | bool |  | Enable the docker collector |
| `--collector.ec2` | bool |  | Enable the ec2 collector |
| `--collector.filesystem` | bool |  | Enable the filesystem collector |
| `--collector.fips` | bool |  | Enable the fips collector |
| `--collector.gce` | bool |  | Enable the gce collector |
| `--collector.gpu` | bool |  | Enable the gpu collector |
| `--collector.grub2` | bool |  | Enable the grub2 collector |
| `--collector.hardware` | bool |  | Enable the hardware collector |
| `--collector.hostname` | bool |  | Enable the hostname collector |
| `--collector.hostnamectl` | bool |  | Enable the hostnamectl collector |
| `--collector.init` | bool |  | Enable the init collector |
| `--collector.interrupts` | bool |  | Enable the interrupts collector |
| `--collector.ipc` | bool |  | Enable the ipc collector |
| `--collector.kernel` | bool |  | Enable the kernel collector |
| `--collector.kernel_modules` | bool |  | Enable the kernel_modules collector |
| `--collector.languages` | bool |  | Enable the languages collector |
| `--collector.libvirt` | bool |  | Enable the libvirt collector |
| `--collector.linode` | bool |  | Enable the linode collector |
| `--collector.livepatch` | bool |  | Enable the livepatch collector |
| `--collector.load` | bool |  | Enable the load collector |
| `--collector.lsb` | bool |  | Enable the lsb collector |
| `--collector.machine_id` | bool |  | Enable the machine_id collector |
| `--collector.mdadm` | bool |  | Enable the mdadm collector |
| `--collector.memory` | bool |  | Enable the memory collector |
| `--collector.network` | bool |  | Enable the network collector |
| `--collector.oci` | bool |  | Enable the oci collector |
| `--collector.openstack` | bool |  | Enable the openstack collector |
| `--collector.os_release` | bool |  | Enable the os_release collector |
| `--collector.package_mgr` | bool |  | Enable the package_mgr collector |
| `--collector.packages` | bool |  | Enable the packages collector |
| `--collector.pci` | bool |  | Enable the pci collector |
| `--collector.platform` | bool |  | Enable the platform collector |
| `--collector.process` | bool |  | Enable the process collector |
| `--collector.root_group` | bool |  | Enable the root_group collector |
| `--collector.rpm` | bool |  | Enable the rpm collector |
| `--collector.scaleway` | bool |  | Enable the scaleway collector |
| `--collector.scsi` | bool |  | Enable the scsi collector |
| `--collector.selinux` | bool |  | Enable the selinux collector |
| `--collector.services` | bool |  | Enable the services collector |
| `--collector.sessions` | bool |  | Enable the sessions collector |
| `--collector.shard` | bool |  | Enable the shard collector |
| `--collector.shells` | bool |  | Enable the shells collector |
| `--collector.ssh` | bool |  | Enable the ssh collector |
| `--collector.sysconf` | bool |  | Enable the sysconf collector |
| `--collector.sysctl` | bool |  | Enable the sysctl collector |
| `--collector.systemd_paths` | bool |  | Enable the systemd_paths collector |
| `--collector.tc` | bool |  | Enable the tc collector |
| `--collector.timezone` | bool |  | Enable the timezone collector |
| `--collector.uptime` | bool |  | Enable the uptime collector |
| `--collector.users` | bool |  | Enable the users collector |
| `--collector.virtualbox` | bool |  | Enable the virtualbox collector |
| `--collector.virtualization` | bool |  | Enable the virtualization collector |
| `--collector.vmware` | bool |  | Enable the vmware collector |
| `--collector.zpools` | bool |  | Enable the zpools collector |
| `--flat` | bool |  | Output flat key=value pairs |
| `--format` | string | `ohai` | output format: ohai (default) or ocsf |
| `--list-collectors` | bool |  | list available collectors and exit |
| `--no-collector.alibaba` | bool |  | Disable the alibaba collector |
| `--no-collector.apparmor` | bool |  | Disable the apparmor collector |
| `--no-collector.azure` | bool |  | Disable the azure collector |
| `--no-collector.block_device` | bool |  | Disable the block_device collector |
| `--no-collector.ca_certificates` | bool |  | Disable the ca_certificates collector |
| `--no-collector.cgroup` | bool |  | Disable the cgroup collector |
| `--no-collector.command` | bool |  | Disable the command collector |
| `--no-collector.cpu` | bool |  | Disable the cpu collector |
| `--no-collector.digital_ocean` | bool |  | Disable the digital_ocean collector |
| `--no-collector.disk` | bool |  | Disable the disk collector |
| `--no-collector.dmi` | bool |  | Disable the dmi collector |
| `--no-collector.dns` | bool |  | Disable the dns collector |
| `--no-collector.docker` | bool |  | Disable the docker collector |
| `--no-collector.ec2` | bool |  | Disable the ec2 collector |
| `--no-collector.filesystem` | bool |  | Disable the filesystem collector |
| `--no-collector.fips` | bool |  | Disable the fips collector |
| `--no-collector.gce` | bool |  | Disable the gce collector |
| `--no-collector.gpu` | bool |  | Disable the gpu collector |
| `--no-collector.grub2` | bool |  | Disable the grub2 collector |
| `--no-collector.hardware` | bool |  | Disable the hardware collector |
| `--no-collector.hostname` | bool |  | Disable the hostname collector |
| `--no-collector.hostnamectl` | bool |  | Disable the hostnamectl collector |
| `--no-collector.init` | bool |  | Disable the init collector |
| `--no-collector.interrupts` | bool |  | Disable the interrupts collector |
| `--no-collector.ipc` | bool |  | Disable the ipc collector |
| `--no-collector.kernel` | bool |  | Disable the kernel collector |
| `--no-collector.kernel_modules` | bool |  | Disable the kernel_modules collector |
| `--no-collector.languages` | bool |  | Disable the languages collector |
| `--no-collector.libvirt` | bool |  | Disable the libvirt collector |
| `--no-collector.linode` | bool |  | Disable the linode collector |
| `--no-collector.livepatch` | bool |  | Disable the livepatch collector |
| `--no-collector.load` | bool |  | Disable the load collector |
| `--no-collector.lsb` | bool |  | Disable the lsb collector |
| `--no-collector.machine_id` | bool |  | Disable the machine_id collector |
| `--no-collector.mdadm` | bool |  | Disable the mdadm collector |
| `--no-collector.memory` | bool |  | Disable the memory collector |
| `--no-collector.network` | bool |  | Disable the network collector |
| `--no-collector.oci` | bool |  | Disable the oci collector |
| `--no-collector.openstack` | bool |  | Disable the openstack collector |
| `--no-collector.os_release` | bool |  | Disable the os_release collector |
| `--no-collector.package_mgr` | bool |  | Disable the package_mgr collector |
| `--no-collector.packages` | bool |  | Disable the packages collector |
| `--no-collector.pci` | bool |  | Disable the pci collector |
| `--no-collector.platform` | bool |  | Disable the platform collector |
| `--no-collector.process` | bool |  | Disable the process collector |
| `--no-collector.root_group` | bool |  | Disable the root_group collector |
| `--no-collector.rpm` | bool |  | Disable the rpm collector |
| `--no-collector.scaleway` | bool |  | Disable the scaleway collector |
| `--no-collector.scsi` | bool |  | Disable the scsi collector |
| `--no-collector.selinux` | bool |  | Disable the selinux collector |
| `--no-collector.services` | bool |  | Disable the services collector |
| `--no-collector.sessions` | bool |  | Disable the sessions collector |
| `--no-collector.shard` | bool |  | Disable the shard collector |
| `--no-collector.shells` | bool |  | Disable the shells collector |
| `--no-collector.ssh` | bool |  | Disable the ssh collector |
| `--no-collector.sysconf` | bool |  | Disable the sysconf collector |
| `--no-collector.sysctl` | bool |  | Disable the sysctl collector |
| `--no-collector.systemd_paths` | bool |  | Disable the systemd_paths collector |
| `--no-collector.tc` | bool |  | Disable the tc collector |
| `--no-collector.timezone` | bool |  | Disable the timezone collector |
| `--no-collector.uptime` | bool |  | Disable the uptime collector |
| `--no-collector.users` | bool |  | Disable the users collector |
| `--no-collector.virtualbox` | bool |  | Disable the virtualbox collector |
| `--no-collector.virtualization` | bool |  | Disable the virtualization collector |
| `--no-collector.vmware` | bool |  | Disable the vmware collector |
| `--no-collector.zpools` | bool |  | Disable the zpools collector |
| `--no-defaults` | bool |  | skip the recommended default collector set; only --collector.X flags are honoured |
| `--pretty` | bool |  | Pretty-print JSON output |
| `--with-timings` | bool |  | embed per-collector timings and errors under _timings in the JSON output |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
