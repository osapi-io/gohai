# Docker

> **Status:** Implemented ✅

## Description

The collector reports the Docker server version, the running and stopped
containers, and the local images. If the `docker` command is not on the PATH,
Collect returns nil and no error, as Ohai's `docker.rb` does when Docker is
missing. Any other failure is an error: a daemon that does not run, a daemon
that refuses the caller (a user outside the `docker` group), a timeout or a
cancelled context. Thus a host with Docker installed and its daemon stopped
gives a collector error that says why, not a missing fact.

Ohai's docker plugin reports the total container counts from `docker info`.
gohai also lists each container and each image with `docker ps -a --no-trunc`
and `docker images`. Thus consumers can see the state of each container. Then
one `docker inspect` call, with the ID of each container, gives the time each
container was made and last started, its command, its labels, whether it is
privileged, its restart policy, its health, its ports, its mounts, its networks,
the names of its environment variables, its resource limits, and whether the
kernel stopped it for memory. When `docker inspect` fails, each container has
only what `docker ps` gives, and the collector returns the error with the facts,
so the status is `partial`.

The collector reads through the `docker` CLI, which `source.Sources` runs. A
host that runs `dockerd` but has no `docker` CLI on the PATH has no container
facts, also when the Docker socket is there.

The environment of a container often holds a secret, such as a database
password. Thus the collector gives only the names of the variables, never their
values.

## Collected fields

<!-- BEGIN fields: just docs-generate writes this table from the doc tags. -->

| Field        | Type                 | Description                                    |
| ------------ | -------------------- | ---------------------------------------------- |
| `version`    | `string`             | The Docker server version, for example 24.0.5. |
| `containers` | `[]docker.Container` | All containers, running and stopped.           |
| `images`     | `[]docker.Image`     | The images on the local host.                  |

<!-- END fields -->

Each row of the next table is a field inside a field of the table above.

| Field                         | Type     | Description                                                                                                                                                                                                                                                      | Schema mapping              |
| ----------------------------- | -------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------- |
| `containers[].id`             | `string` | The full container ID, which `docker start`, `stop`, `exec` and `rm` take.                                                                                                                                                                                       | OCSF `container.uid`        |
| `containers[].name`           | `string` | The container name, without the leading `/`.                                                                                                                                                                                                                     | OCSF `container.name`       |
| `containers[].image`          | `string` | The image reference that started the container.                                                                                                                                                                                                                  | OCSF `container.image.name` |
| `containers[].state`          | `string` | The Docker state, for example `running`, `exited` or `paused`.                                                                                                                                                                                                   | No direct OCSF/OTel mapping |
| `containers[].status`         | `string` | The status text from `docker ps`.                                                                                                                                                                                                                                | No direct OCSF/OTel mapping |
| `containers[].created`        | `string` | When the container was made, RFC 3339, from `docker inspect`.                                                                                                                                                                                                    | No direct OCSF/OTel mapping |
| `containers[].started_at`     | `string` | When the container last started, RFC 3339, from `docker inspect`. `0001-01-01T00:00:00Z` when it never started.                                                                                                                                                  | No direct OCSF/OTel mapping |
| `containers[].command`        | `list`   | The command that the container runs: the `Path`, then the `Args` of `docker inspect`.                                                                                                                                                                            | No direct OCSF/OTel mapping |
| `containers[].labels`         | `map`    | The labels of the container, by name.                                                                                                                                                                                                                            | No direct OCSF/OTel mapping |
| `containers[].privileged`     | `bool`   | Whether the container has all the devices and capabilities of the host. Unset when `docker inspect` has no details of it.                                                                                                                                        | No direct OCSF/OTel mapping |
| `containers[].restart_policy` | `string` | The policy that restarts the container, such as `unless-stopped`, or `no`.                                                                                                                                                                                       | No direct OCSF/OTel mapping |
| `containers[].health`         | `string` | The status of its health check, such as `healthy`. Empty when it has none.                                                                                                                                                                                       | No direct OCSF/OTel mapping |
| `containers[].ports`          | `list`   | Each port and protocol (`container_port`, such as `80/tcp`), and the `host_ip` and `host_port` it is published on, by port.                                                                                                                                      | No direct OCSF/OTel mapping |
| `containers[].mounts`         | `list`   | Each volume and bind mount: `name` (of a volume), `type`, `source`, `destination`, `read_only`.                                                                                                                                                                  | No direct OCSF/OTel mapping |
| `containers[].networks`       | `list`   | Each network, by name, with the container's `ip_address` and the `gateway`.                                                                                                                                                                                      | No direct OCSF/OTel mapping |
| `containers[].env_names`      | `list`   | The names of its environment variables. The values are left out.                                                                                                                                                                                                 | No direct OCSF/OTel mapping |
| `containers[].resources`      | `object` | The resource limits of the container, from `HostConfig` of `docker inspect`: `memory` and `memory_reservation` in bytes, `nano_cpus`, `cpu_shares`, `pids_limit` and `blkio_weight`. A limit of 0 is no limit. Unset when `docker inspect` has no details of it. | No direct OCSF/OTel mapping |
| `containers[].oom_killed`     | `bool`   | Whether the kernel stopped the container because it used more memory than it can have (an OOM kill), the last time that it stopped.                                                                                                                              | No direct OCSF/OTel mapping |
| `images[].id`                 | `string` | The image ID, the full SHA256 digest.                                                                                                                                                                                                                            | No direct OCSF/OTel mapping |
| `images[].repository`         | `string` | The repository name.                                                                                                                                                                                                                                             | No direct OCSF/OTel mapping |
| `images[].tag`                | `string` | The image tag.                                                                                                                                                                                                                                                   | No direct OCSF/OTel mapping |
| `images[].size`               | `string` | The size as text, from `docker images`.                                                                                                                                                                                                                          | No direct OCSF/OTel mapping |
| `images[].created_at`         | `string` | When the image was made, as `docker images` gives it, such as `2026-04-16 23:53:24 +0000 UTC`.                                                                                                                                                                   | No direct OCSF/OTel mapping |
| `images[].digest`             | `string` | The content digest of the image, such as `sha256:...`, or `<none>` when it has none.                                                                                                                                                                             | No direct OCSF/OTel mapping |

## Platform support

| Platform | Supported |
| -------- | --------- |
| Linux    | ✅        |
| macOS    | ✅        |

## Example output

```json
{
  "docker": {
    "version": "24.0.5",
    "containers": [
      {
        "id": "abc123def4567890abc123def4567890abc123def4567890abc123def4567890",
        "name": "web",
        "image": "nginx:latest",
        "state": "running",
        "status": "Up 2 hours",
        "created": "2026-11-22T10:00:00.123456789Z",
        "started_at": "2026-11-22T10:00:01Z",
        "command": ["/docker-entrypoint.sh", "nginx", "-g", "daemon off;"],
        "labels": { "role": "web" },
        "privileged": false,
        "restart_policy": "unless-stopped",
        "health": "healthy",
        "ports": [
          { "container_port": "80/tcp", "host_ip": "0.0.0.0", "host_port": "8080" }
        ],
        "mounts": [
          {
            "name": "data",
            "type": "volume",
            "source": "/var/lib/docker/volumes/data/_data",
            "destination": "/data",
            "read_only": false
          }
        ],
        "networks": [
          { "name": "bridge", "ip_address": "172.17.0.2", "gateway": "172.17.0.1" }
        ],
        "env_names": ["PATH", "NGINX_VERSION"],
        "resources": { "memory": 536870912, "nano_cpus": 1500000000, "pids_limit": 64 },
        "oom_killed": false
      }
    ],
    "images": [
      {
        "id": "sha256:abc123",
        "repository": "nginx",
        "tag": "latest",
        "size": "187MB",
        "created_at": "2026-11-01 10:00:00 +0000 UTC",
        "digest": "sha256:0123"
      }
    ]
  }
}
```

## SDK usage

```go
g, err := gohai.New(gohai.WithCollectors("docker"))
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

if facts.Docker != nil {
    for _, c := range facts.Docker.Containers {
        fmt.Printf("%s  %s  %s\n", c.Name, c.Image, c.State)
    }
}
```

## Enable/disable

Default: **disabled** (opt-in). Docker is not on all hosts. On a host with many
containers, the commands that list containers can be slow.

```bash
gohai collect --collector.docker          # enable
gohai collect --no-collector.docker       # disable
```

## Dependencies

None.

## Data sources

Ohai's `docker.rb` plugin gets the Docker version and the total container counts
from `docker info`. gohai also lists each container and each image with
`docker ps` and `docker images`. Thus consumers see the state of each container,
not only the totals.

On both Linux and macOS:

1. The collector runs `docker version --format '{{.Server.Version}}'`. This
   finds if Docker is there and gets the version. If `docker` is not on the
   PATH, Collect returns nil and no error. If the command fails for any other
   reason, such as a daemon that does not run, Collect returns the error.
2. The collector runs `docker ps -a --format '{{json .}}'` to list all
   containers. The output is NDJSON, one JSON object on each line. The collector
   skips blank lines. A line that is not valid JSON is an error: the collector
   keeps the containers of the other lines with the error, so the status is
   `partial`. This is a gohai extension. Ohai does not list each container.
3. The collector runs `docker images --format '{{json .}}'` to list the local
   images. It parses the NDJSON in the same way. Then one `docker inspect` of
   all the containers gives their details. A container that went away after
   `docker ps` makes `docker inspect` exit with an error and give the others;
   that container has no details, and it is not an error. An inspect that gives
   no output, or output that does not parse, is an error, and the containers
   keep what `docker ps` gave. If `docker ps` or `docker images` fails, Collect
   keeps the version and the other list with the error, and leaves the failed
   list out, not empty, because an empty list says that the host has no
   containers or images. The status is `partial`. A cancelled context gives no
   fact. This is also a gohai extension that Ohai does not have.
4. Docker gives the container `Names` field with a leading `/`. The collector
   removes it before it stores the name.

## Backing library

`source.Runner` to run the commands.
