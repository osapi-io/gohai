# Virtualization

> **Status:** Implemented ✅

## Description

The collector finds each hypervisor and container runtime that the host is part
of. It reports the host as **guest**, **host**, or both. One host can correctly
report more than one system. Examples are a Docker host that is also a KVM guest
on EC2, and an LXD host on bare metal. The checks are the same as the sequences
in Ohai's linux/virtualization.rb and darwin/virtualization.rb.

Consumers use this to:

- Tag telemetry with each virtualization layer.
- Stop or start metric collection inside containers.
- Find nesting that is not expected. An example is a container that must not run
  on a hypervisor guest, or the opposite.
- Tell the host role from the guest role for the same runtime. An example is a
  vbox host on bare metal and a vbox guest under VirtualBox.

## Collected fields

| Field             | Type              | Description                                                                                                                         | Schema mapping            |
| ----------------- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------- | ------------------------- |
| `system`          | string            | The primary system, that is, the last positive result (`"docker"`, `"kvm"`, `"lxc"`, `""` for bare metal).                          | No direct schema mapping. |
| `role`            | string            | `"host"`, `"guest"`, or `""`.                                                                                                       | No direct schema mapping. |
| `systems`         | map[string]string | Each layer that the collector finds: `{"kvm": "guest", "docker": "host"}`. One entry on a host with one layer. Empty on bare metal. | No direct schema mapping. |
| `hypervisor_host` | string            | The hostname of the hypervisor, if the guest can see it. On Linux, the value comes from the Hyper-V KVP pool.                       | No direct schema mapping. |

An empty `system` and an empty `systems` mean that the collector found no
virtualization (bare metal). If the collector finds more than one layer,
`system` and `role` give the last positive result in the order of the checks. If
a consumer needs each layer, it must read all of `systems`.

## Platform support

| Platform | Supported                                                                             |
| -------- | ------------------------------------------------------------------------------------- |
| Linux    | ✅ (all Ohai checks: systemd-detect-virt, DMI, cgroup and 12 file and command checks) |
| macOS    | ✅ (Ohai checks: PATH checks, sysctl, ioreg and system_profiler)                      |

## Example output

### Bare metal

```json
{ "virtualization": {} }
```

### KVM guest running Docker

```json
{
  "virtualization": {
    "system": "docker",
    "role": "host",
    "systems": {
      "kvm": "guest",
      "docker": "host"
    }
  }
}
```

### VMware Fusion host on macOS

```json
{
  "virtualization": {
    "system": "vmware",
    "role": "host",
    "systems": { "vmware": "host" }
  }
}
```

### Apple virtualization.framework guest

```json
{
  "virtualization": {
    "system": "apple",
    "role": "guest",
    "systems": { "apple": "guest" }
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("virtualization"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

v := facts.Virtualization
if len(v.Systems) == 0 {
    // bare metal
}
for name, role := range v.Systems {
    fmt.Printf("%s: %s\n", name, role)
}
```

`InContainer()` reports whether the host runs as a guest of a container system:
docker, crio, kubernetes, podman, lxc, lxd, nspawn, openvz and the others. A
Docker host, or a virtual machine such as a KVM guest, is not in a container.
osapi uses it to leave out what an agent in a container cannot do.

```go
if v.InContainer() {
    // the runtime owns the hostname, the clock and the kernel parameters
}
```

## Enable/disable

```bash
gohai collect --collector.virtualization      # enable (default)
gohai collect --no-collector.virtualization   # disable
```

## Dependencies

`cpu`. On Linux, step 05 reads the earlier result of the `cpu` collector to find
a KVM guest. On macOS, the collector does not use it.

## Data sources

On Linux, the collector does each check that Ohai's `linux/virtualization.rb`
does, in sequence. For each positive result, it sets `systems[<name>] = role`.
The order is important. The last positive result sets the primary `system`, but
each layer stays in `systems`. `role` is always the role that `systems` keeps
for the primary `system`, so the two never disagree:

01. **`systemd-detect-virt` fast path.** If `systemd-detect-virt` is on PATH,
    the collector runs `systemd-detect-virt --vm` and
    `systemd-detect-virt --container`. Each result that is not `none` and not
    empty is a guest.

02. **Container-runtime hosts.** A CLI on the PATH is not a runtime, because a
    container image can hold the docker CLI. `command -v docker` → host only
    when the daemon's socket, `/var/run/docker.sock` or `/run/docker.sock`, is
    there, or a rootless daemon's socket, `/run/user/<uid>/docker.sock`.
    `command -v podman` → host only outside a podman container, that is, with no
    `/run/.containerenv`. `command -v nova` → host.

03. **Xen.** `/proc/xen` is there → guest. `/proc/xen/capabilities` has
    `control_d` → host.

04. **VirtualBox.** A `vboxdrv` line in `/proc/modules` → host. `vboxguest` →
    guest.

05. **KVM.** `/proc/cpuinfo` has `QEMU Virtual CPU`, `Common KVM processor` or
    `Common 32-bit KVM processor` → guest. `/sys/devices/virtual/misc/kvm` is
    there → host. It is a guest if the `hypervisor` cpuinfo flag is set. Also,
    the collector reads the earlier result of the `cpu` collector (from
    `lscpu`). If it has `HypervisorVendor == "KVM"` and a `VirtualizationType`
    of `full` or `para`, the collector records a kvm guest. This check finds
    nested VMs that do not have the `/sys/devices/virtual/misc/kvm` node.

06. **DMI.** The collector first compares `/sys/class/dmi/id/sys_vendor` with
    the manufacturer table of Ohai's `guest_from_dmi_data`: `OpenStack`, `Xen`,
    `VMware`, `Microsoft` (with `Virtual Machine` in the product) → hyperv,
    `Amazon EC2`, `QEMU` → kvm, `Veertu`, `Parallels`. If no manufacturer
    agrees, the collector compares `/sys/class/dmi/id/product_name` with the
    product table: `VirtualBox` → vbox, `OpenStack` (the Red Hat variant), `KVM`
    or `RHEV` → kvm, `BHYVE`.

07. **OpenVZ.** `/proc/bc/0` → host. `/proc/vz` → guest.

08. **Hyper-V.** `/var/lib/hyperv/.kvp_pool_3` → guest.

09. **linux-vserver.** `s_context: 0` or `VxID: 0` in `/proc/self/status` →
    host. A value that is not zero → guest.

10. **Containers through cgroup and environ.** The collector compares
    `/proc/self/cgroup` with two regexes:

    - Direct: `/(docker|lxc|containerd)/…` → the runtime in the path. The
      collector records containerd as docker.

    - Nested (systemd-managed, docker-ce, cgroup v2): `/<parent>/docker-…` or
      `/<parent>/lxc-…`. This regex finds `/system.slice/docker-<hash>.scope`,
      `/docker-ce/docker/<hash>`, `/kubepods/.../docker-<hash>.scope` and the
      GitHub Actions runner layouts.

    - Scope (cgroup v2, such as a Kubernetes pod):
      `/…/cri-containerd-<hash>.scope`, `/…/crio-<hash>.scope` or
      `/…/docker-<hash>.scope` → docker, crio or docker. The collector records
      containerd as docker.

    The collector also reads `/proc/1/environ` and `/proc/self/environ` for a
    variable that starts with `container=lxc`, `container=systemd-nspawn` or
    `container=podman`. Only root can read `/proc/1/environ`, so a run as
    another user misses these values there. It still reads its own environment,
    which has `container=` only when PID 1 passed it down. The
    `systemd-detect-virt --container` check in step 01 covers a non-root run on
    a systemd host.

    `KUBERNETES_SERVICE_HOST` in one of the two environments →
    `systems[kubernetes] = guest`. Kubernetes is not a runtime, so it is the
    primary `system` only when no other check set one. A pod that has its own
    cgroup namespace has the cgroup path `0::/`, and the environment is the only
    sign of the pod.

    `/run/.containerenv` → podman guest. podman writes this file in each
    container that it runs.

11. **LXC host.** This check runs only if no earlier check set `system`, and
    each line of `/proc/self/cgroup` has the root path `/`. A root path of `/`
    shows that the process is not inside the cgroup namespace of a container. If
    `command -v lxc-version` or `command -v lxc-start` is successful, the
    collector records the host as an `lxc` host. This is the same as Ohai's
    OHAI-573 guard.

12. **`.dockerenv` override.** `/.dockerenv` or `/.dockerinit` → docker guest.
    This result replaces the earlier results.

13. **LXD.** `/dev/lxd/sock` → guest. `/var/lib/lxd/devlxd` or
    `/var/snap/lxd/common/lxd/devlxd` → host.

On macOS, the checks are the same as Ohai's `darwin/virtualization.rb`:

1. **Hypervisor host binaries.** `command -v docker` → `systems[docker] = host`.
   `command -v VBoxManage` → `vbox` host. `command -v prlctl` → `parallels`
   host.
2. **VMware Fusion host.** `/Applications/VMware Fusion.app` is there.
3. **Parallels guest.** The output of `ioreg -n pci1ab8,4000` has
   `pci1ab8,4000`.
4. **VirtualBox, VMware or Apple VM guest.** The collector parses
   `system_profiler SPHardwareDataType`. It looks for `VirtualBox` or `VMW` in
   `Boot ROM Version`, and for `VirtualMac` in `Model Identifier`.
5. **QEMU guest.** `sysctl -n kern.hv_vmm_present` returns `1`, and no check
   above named the hypervisor. Each hypervisor's guest has this value, also
   Virtualization.framework, VMware Fusion and Parallels, so it names `qemu`
   only when nothing else does.

A bare-metal Mac with no hypervisor software gives an empty `systems` map and an
empty `system` and `role`.

All file reads use the injected `avfs.VFS`. All commands run through the shared
`source.Runner`. Tests mock the two with `memfs` and `go.uber.org/mock`.

## Backing library

- [`github.com/avfs/avfs`](https://github.com/avfs/avfs). The virtual filesystem
  for the checks of `/proc`, `/sys`, `/var/lib/...` and `/Applications/...`.
  Tests inject `memfs` with fixed fixtures.
- [`source.Runner`](../../pkg/gohai/source). The shared command runner. The
  collector uses it to run `systemd-detect-virt`, `command -v <bin>`, `sysctl`,
  `ioreg` and `system_profiler`. Tests mock it with `go.uber.org/mock`.
