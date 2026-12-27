<p align="center">
  <picture>
    <source srcset="asset/logo-dark.svg" media="(prefers-color-scheme: dark)">
    <source srcset="asset/logo-light.svg" media="(prefers-color-scheme: light)">
    <img src="asset/logo-dark.svg" alt="gohai" width="250">
  </picture>
</p>

<p align="center">An SDK-first Go library that collects system facts.</p>

<p align="center">
  <a href="https://github.com/osapi-io/gohai/releases/latest"><img alt="release" src="https://img.shields.io/github/v/release/osapi-io/gohai?style=for-the-badge"></a>
  <a href="https://codecov.io/gh/osapi-io/gohai"><img alt="codecov" src="https://img.shields.io/codecov/c/github/osapi-io/gohai?style=for-the-badge"></a>
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-brightgreen.svg?style=for-the-badge"></a>
  <a href="https://github.com/osapi-io/gohai/actions/workflows/go.yml"><img alt="build" src="https://img.shields.io/github/actions/workflow/status/osapi-io/gohai/go.yml?style=for-the-badge"></a>
  <a href="https://github.com/goreleaser"><img alt="powered by" src="https://img.shields.io/badge/powered%20by-goreleaser-green.svg?style=for-the-badge"></a>
  <a href="https://conventionalcommits.org"><img alt="conventional commits" src="https://img.shields.io/badge/Conventional%20Commits-1.0.0-yellow.svg?style=for-the-badge"></a>
  <a href="https://just.systems"><img alt="built with just" src="https://img.shields.io/badge/Built_with-Just-black?style=for-the-badge&logo=just&logoColor=white"></a>
  <img alt="gitHub commit activity" src="https://img.shields.io/github/commit-activity/m/osapi-io/gohai?style=for-the-badge">
  <a href="https://pkg.go.dev/github.com/osapi-io/gohai/pkg/gohai"><img alt="go reference" src="https://img.shields.io/badge/go-reference-00ADD8?style=for-the-badge&logo=go&logoColor=white"></a>
</p>

<p align="center">
<b>SDK first, CLI second, one contract for both.</b>
</p>

<p align="center">
Sixty-two collectors in ten categories. Each collector wraps a maintained
library and does not write the logic again. Each collector returns a typed
struct. Import the library, or use the CLI with the same collectors.
</p>

## 📦 Install

```bash
curl -fsSL https://github.com/osapi-io/gohai/raw/main/install.sh | bash
```

The script installs to `~/.local/bin`, or to `/usr/local/bin` as root. It
verifies the SHA-256 checksums. To change the directory, set
`GOHAI_INSTALL_DIR=/some/path`. To install one version, set
`GOHAI_VERSION=1.0.0`.

<details>
<summary>Other install methods</summary>

### Go install

```bash
go install github.com/osapi-io/gohai@latest
```

### As a library dependency

```bash
go get github.com/osapi-io/gohai
```

### Build from source

```bash
git clone https://github.com/osapi-io/gohai.git
cd gohai
go build -o gohai .
```

</details>

## ✨ Features

| Feature                        | Description                                                                                                                                                                              |
| ------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 🔌 Pluggable Collectors        | Enable or disable each fact collector                                                                                                                                                    |
| 🏗️ Typed Structs               | Strongly typed Go structs for all facts                                                                                                                                                  |
| 📄 JSON Output                 | Nested JSON output for the CLI and for programs                                                                                                                                          |
| 🗺️ Flat Map Access             | Key-value access with dot-separated keys                                                                                                                                                 |
| 🐧 Cross-Platform              | Linux first, macOS where possible                                                                                                                                                        |
| 🔗 Collector Dependencies      | gohai resolves the dependencies between facts                                                                                                                                            |
| ⚡ Concurrent Collection       | Collectors run at the same time. When a collector declares dependencies, the dependency graph sets the order.                                                                            |
| ⏱️ Per-Collector Timings       | The optional `--with-timings` / `WithTimings()` adds the duration, status and error message of each collector under `_timings` in the JSON output                                        |
| 📊 OCSF + OpenTelemetry + Ohai | Field names follow [OCSF](https://schema.ocsf.io/), then [OpenTelemetry](https://opentelemetry.io/docs/specs/semconv/resource/). The data sources are the same as in Chef Ohai's plugins |
| 🔄 Native OCSF Output          | `--format ocsf` makes an OCSF `inventory_info` event (class_uid 5001) that follows the standard. You can send it directly to SIEMs and data lakes                                        |
| 🔌 SDK Integration             | Import it as a Go package into a Go service                                                                                                                                              |

## 🧰 Collectors

63 collectors in 10 categories. The
[Collectors reference](docs/collectors/README.md) has the full catalog, the
implementation status, the default set, the schema mappings, and a page for each
collector. It lists 65 entries. The other three entries are deprecated and have
no implementation.

You enable or disable each collector with flags in the node_exporter style.
`--collector.<name>` enables a collector. `--no-collector.<name>` disables it.
The command refuses both flags for one collector. It also refuses `--flat` and
`--with-timings` with `--format ocsf`, because the OCSF event has no place for
either. SDK consumers use `gohai.WithEnabled(...)` / `gohai.WithDisabled(...)` /
`gohai.WithCollectors(...)`. `WithCollectors` names each collector to run, so
`gohai.New` refuses it with `WithDisabled`. `gohai.New` also refuses to disable
a collector that a selected collector depends on, such as `dmi` with `ec2`,
because the run needs the dependency. The error names both collectors.

The defaults are optional. `gohai.New()` returns an empty registry. Pass
`gohai.WithDefaults()` to get the recommended set. This set has collectors that
are fast and work on almost all hosts: identity, base hardware, network, load
and virtualization detection. The CLI adds `WithDefaults()` automatically. To
use only the collectors that you name with `--collector.X` flags, pass
`--no-defaults`.

## 🚀 Usage

### CLI

```bash
gohai collect --pretty                          # default collectors, pretty JSON
gohai collect --format ocsf --pretty            # OCSF inventory_info event
gohai collect --flat                            # flat key=value pairs
gohai collect --no-defaults --collector.cpu     # specific collectors only
gohai collect --pretty | gohai validate          # validate against schema
gohai collector list                            # each collector, its category and dependencies
gohai collector get --name services             # its constructor, privilege, fields, and what it reads on each platform
gohai collector spec get                        # the parts of a collector, for an author
gohai collector validate                        # check each collector against the rules
gohai version                                   # the build, and each extension of the binary
gohai help collector get --json                 # the flags of a command, as JSON
```

Each command takes `-j` or `--json`. With it, an error is one JSON document on
stderr, with `error` and `reason`. The exit code is 0, 1 for an error, or 2 for
an error in how the command ran. `gohai help --json` gives this contract.

### SDK

If you import the package, read the
[full API reference on pkg.go.dev][package documentation] for each `Option`,
`Facts` field and `Info` struct. That reference is the authoritative list. The
examples below show the two ways to use the package.

### Collect facts

The producer side:

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/osapi-io/gohai/pkg/gohai"
)

func main() {
    g, err := gohai.New(
        gohai.WithDefaults(),                      // the recommended set
        gohai.WithEnabled("process", "packages"),  // plus these two
    )
    if err != nil {
        log.Fatal(err)
    }

    facts, err := g.Collect(context.Background())
    if err != nil {
        log.Fatal(err)
    }

    // Typed access. pkg.go.dev documents the fields of each Info struct.
    fmt.Printf("OS:     %s %s\n", facts.Platform.Name, facts.Platform.Version)
    fmt.Printf("Cores:  %d\n", facts.CPU.Cores)
    fmt.Printf("Memory: %d bytes\n", facts.Memory.Total)

    // Serialize for transport / storage.
    b, err := facts.PrettyJSON()
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(string(b))
}
```

### Read stored facts

The decoder side, for example a server that received a blob of facts from an
agent:

```go
var facts gohai.Facts
if err := json.Unmarshal(payload, &facts); err != nil {
    log.Fatal(err)
}

// Typed access on the decoded value, with no map[string]any to guess at.
fmt.Println(facts.Platform.Name, facts.CPU.Cores)
fmt.Println(facts.Network.DefaultInterface)
```

A collector that fails, or panics, has no typed field in Facts, the same as one
that was not selected. `Facts.Errors` (`_errors` in the JSON) has the error of
each collector that failed, and the others run. `Facts.Status` (`_status` in the
JSON) tells why each collector that ran has its fact or has none: `ok`, `absent`
(nothing on the host), `unsupported` (nothing to read on the platform),
`failed`, or `partial` (a fact and an error, which is also in `Errors`). A
cancelled context stops the run with an error. `Collect` then returns the Facts
of the collectors that finished with that error, so a caller with a deadline
keeps what it collected.

`Facts.Gohai` (`_gohai` in the JSON) tells which gohai collected the facts, and
each extension that it had. Thus a reader of stored facts knows which schemas
the facts need. These are the schema of that gohai, and the
`<vendor>.<name>.schema.json` of each extension at its module version:

```json
"_gohai": {
  "version": "v1.32.0",
  "extensions": [
    {
      "name": "acme.raid",
      "kind": "collector",
      "module": "github.com/acme/gohai-raid",
      "module_version": "v1.2.0"
    }
  ]
}
```

The version is what `gohai version` prints, and each extension is an item of
`gohai extension list`. `gohai.Version()` and
`gohai.ExtensionModules(gohai.Extensions())` give them in a program. A program
that imports gohai has the version of the gohai module in its build information.
A development build has the version `devel`. `--format ocsf` puts the version in
`metadata.product.version` of the event.

`Facts.Err(name)` returns the error value of a collector, not only its text. For
a collector that panicked, it is a `*collector.PanicError`, whose `Stack` has
the stack at the panic. For a collector that did not run because a collector
that it depends on failed, the error wraps `collector.ErrDependencyFailed`:

```go
var p *collector.PanicError
if errors.As(facts.Err("cpu"), &p) {
	log.Printf("%s\n%s", p, p.Stack)
}
```

To add the timing of each collector to Facts, add `gohai.WithTimings()` to
`gohai.New(...)`. Use this to find slow collectors. Refer to the `Timings` field
on [pkg.go.dev][package documentation].

### Find the cloud of the host

Enable the cloud collectors (`WithCategory("cloud")`). Then switch on
`Facts.Cloud()`. It returns a `*Cloud` with `Name` set to a provider identifier.
If gohai found no cloud, it returns nil. Use the exported constants
`gohai.CloudAWS` / `CloudGCE` / `CloudAzure` and the others. Do not use raw
strings:

```go
g, err := gohai.New(gohai.WithCategory("cloud"))
if err != nil {
    return err
}
facts, err := g.Collect(ctx)
if err != nil {
    return err
}

cloud := facts.Cloud()
if cloud == nil { return nil } // not on a supported cloud

switch cloud.Name {
case gohai.CloudAWS:
    fmt.Println(facts.EC2.Region, facts.EC2.IAMInfo.InstanceProfileARN)
case gohai.CloudGCE:
    fmt.Println(facts.GCE.ProjectUID, facts.GCE.Zone)
}
```

The full data of each provider is in its typed field, for example `Facts.EC2` or
`Facts.GCE`. Refer to [docs/collectors/cloud.md](docs/collectors/cloud.md) for
the full pattern.

## 🧪 Examples

Each example is a standalone Go program that you can read and run.

| Example                                                   | What it shows                                                |
| --------------------------------------------------------- | ------------------------------------------------------------ |
| [default-collection](examples/default-collection/main.go) | Collect the default set and print it as JSON                 |
| [select-collectors](examples/select-collectors/main.go)   | Collect only from the named collectors                       |
| [categories](examples/categories/main.go)                 | Select by category, then remove one                          |
| [typed-facts](examples/typed-facts/main.go)               | Read results as typed fields, by key path, and as a flat map |
| [timings](examples/timings/main.go)                       | Show the duration and failure of each collector              |
| [extension](examples/extension/main.go)                   | Add a fact of your own program, register it, read it typed   |

## 📚 Documentation

- [Package documentation] on pkg.go.dev. The generated API reference. It
  documents each `Option`, `Facts` field and `Info` struct. This is the
  authoritative SDK reference.
- [Command reference](docs/reference/README.md). A page for each command and
  each spec, which the binary writes, so it agrees with the build.
- [Collectors reference](docs/collectors/README.md). One page for each
  collector, with the fields, the schema mappings (OCSF + OpenTelemetry), and
  the comparison with the Ohai sources.
- [Schemas](schemas/README.md). The JSON Schema, the rules for field names (OCSF
  \> OTel > convention), the OCSF gap analysis, and the canonical cloud overlay.
- [Extensions](docs/extensions.md). How a program writes a collector of its own,
  registers it with `gohai.Register`, reads its fact typed, and builds a gohai
  binary with it with `gohai xbuild`.
- Agent skills, in the binary. `gohai skill list` lists them, and
  `gohai skill install` writes them into a repository for Claude Code or Codex,
  with the gohai section of `AGENTS.md`. `gohai skill install --check` fails
  when they are not current. Each sends the agent to the commands that describe
  gohai, such as `gohai collector spec get` and `gohai extension spec get`.
- [Contributing](CONTRIBUTING.md). The prerequisites, the setup, the tests and
  the commit conventions.
- [Collector methodology](docs/methodology.md). How to select a library, how to
  name fields, and the data sources.

## 🔗 Related works

gohai uses these projects in three ways. Some are methodology references. Some
are backing libraries that gohai wraps. Some are peers that solve related
problems.

### Fact collectors (direct peers)

- [Chef Ohai]. The canonical reference. A fact collector in Ruby, made of
  plugins. Each gohai collector compares with the related Ohai plugin for the
  data sources and for the special cases of each distribution.
- [Puppet Facter](https://github.com/puppetlabs/facter). The Puppet equivalent.
  It has a different JSON shape and many of the same facts.
- [osquery](https://github.com/osquery/osquery). Meta's endpoint visibility
  tool, based on SQL. It uses a different abstraction (SQL) for the same data.
  People often compare inventory tools with it.
- [Ansible setup](https://docs.ansible.com/ansible/latest/collections/ansible/builtin/setup_module.html)
  is the built-in fact collection of Ansible. Playbooks get the facts as
  `ansible_facts`.
- [Salt Grains](https://docs.saltproject.io/en/latest/topics/grains/). The
  static facts of SaltStack.

### Libraries gohai reads through

- [avfs](https://github.com/avfs/avfs). A virtual filesystem abstraction. Each
  collector reads files through it, so a caller can give a fake host and tests
  can run against in-memory fixtures. gohai reads `/proc`, `/sys` and the
  commands of a host itself, as Ohai does.

### Other Go libraries in the space

- [ghw]. A library for the physical hardware topology: CPU NUMA, DIMMs, block
  devices, DMI, GPU and PCI. gohai used it for dmi, gpu and pci, until those
  collectors read sysfs through their sources.
- [procfs]. A parser of Linux `/proc` and `/sys`.
- [go-sysinfo](https://github.com/elastic/go-sysinfo). The Elastic library for
  host, platform and kernel facts.
- [gosigar](https://github.com/cloudfoundry/gosigar). The Cloud Foundry Go port
  of Hyperic Sigar. An old reference for host metrics in Go.
- [go-ps](https://github.com/mitchellh/go-ps). A small library that lists
  processes. gohai reads `/proc` and `ps` itself.
- [goprocinfo](https://github.com/c9s/goprocinfo). A small `/proc` parser. For
  gohai, its own parsers of `/proc` do the same work.

### Methodology references (gohai reads them, but does not import them)

- [node_exporter](https://github.com/prometheus/node_exporter). The reference
  for difficult parsing of Linux `/proc` and `/sys`. It is Apache-2, but gohai
  writes the code again in its own style and does not import it.
- [psutil](https://github.com/giampaolo/psutil). The original design reference
  for the dynamic-state facts.

## 🤝 Contributing

Refer to the [Contributing](CONTRIBUTING.md) guide for the prerequisites, the
setup, the conventions and the PR workflow.

## 📄 License

The [MIT] License.

[chef ohai]: https://docs.chef.io/ohai/
[ghw]: https://github.com/jaypipes/ghw
[mit]: LICENSE
[package documentation]: https://pkg.go.dev/github.com/osapi-io/gohai/pkg/gohai
[procfs]: https://github.com/prometheus/procfs
