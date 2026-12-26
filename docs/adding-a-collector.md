# Adding a new collector

The steps to build a new built-in collector. For the rules and the principles
(library first, OCSF + OpenTelemetry names, no build tags and others), refer to
[CONTRIBUTING.md](../CONTRIBUTING.md). A built-in is for a fact that each host
has. For a fact that only one program needs, write an extension in that program:
[extensions.md](extensions.md) has the steps.

**Reference implementation:** `pkg/gohai/collectors/shells/`. Copy its file
layout and its patterns exactly.

## Done-definition

Refer to
[CONTRIBUTING.md: Done-definition](../CONTRIBUTING.md#done-definition-every-collector-every-time).
Each item there must be true before you mark the collector as complete.

## Step 1: create the sub-package

Path: `pkg/gohai/collectors/<name>/`. The package is public, because consumers
such as OSAPI import the `Info` structs directly.

## Step 2: `<name>.go` (top-level factory + shared surface)

```go
// (MIT header)
// Package cpu collects CPU topology and feature facts.
package cpu

import (
    "context"

    "github.com/osapi-io/gohai/pkg/gohai/collector"
    "github.com/osapi-io/gohai/pkg/gohai/family"
    "github.com/osapi-io/gohai/pkg/gohai/source"
)

// Info holds CPU information. Field names follow OCSF first, then
// OpenTelemetry when OCSF is silent.
type Info struct {
    CPUCount  int      `json:"cpu_count"`            // OCSF: device.cpu_count
    CPUCores  int      `json:"cpu_cores"`            // OCSF: device.cpu_cores
    VendorID  string   `json:"vendor_id,omitempty"`  // OTel: host.cpu.vendor.id
    ModelName string   `json:"model_name,omitempty"` // No direct schema
    Flags     []string `json:"flags,omitempty"`      // No direct schema
}

// Key is the cpu collector. A collector that depends on it reads its fact
// with Key.From(prior).
var Key = collector.New(
    "cpu",
    collector.CategoryHardware,
    collect,
    collector.Unprivileged(),
)

// collect reads the fact with the variant for the family of src, which
// reads the host through src. A zero field of src is the real host's.
func collect(
    ctx context.Context,
    src source.Sources,
    prior collector.FactReader,
) (*Info, error) {
    switch collector.Family(src) {
    case family.Darwin:
        return wire.Wire(newDarwin(), src).Collect(ctx, prior)
    case family.Debian: // only if debian diverges; else drop this case
        return wire.Wire(newDebian(), src).Collect(ctx, prior)
    case family.RHEL, family.Fedora, family.Amazon: // only if RPM hosts diverge
        return wire.Wire(newRHEL(), src).Collect(ctx, prior)
    default:
        return wire.Wire(newLinux(), src).Collect(ctx, prior)
    }
}

// Cross-OS helpers (shared parsers, shared constants) live here too.
```

`collector.New` makes the collector from its name, its category and its
`collect` function, as it makes an extension. Its options say the rest:
`collector.OptIn()` for a collector that does not run by default,
`collector.DependsOn(keys...)` for the collectors that run first, such as
`collector.DependsOn(dmi.Key)`, `collector.ContentReads(reads)` for what it
reads on a host with content, and `collector.Network(what)` for what it reads
over the network, such as the metadata service of a cloud.

The privilege option says what the collector reads that only root can read. Give
`collector.Unprivileged()` when it reads nothing that only root can read. Else
give `collector.Privileged(needs, without, status)`: `needs` is what it reads,
such as `/etc/shadow`, `without` is what the facts of a run that is not root
lack, and `status` is the status of that run, `collector.StatusOK` when it
leaves the fields empty, or `StatusPartial`, `StatusFailed` or `StatusAbsent`.
To find it, run the collector as root and as a user that is not root, and
compare the facts. `gohai collector validate` refuses a collector that does not
say. A program that runs gohai as a user that is not root, such as the agent of
osapi, reads it to tell which facts that run cannot have.

`Key` is the typed key of the fact, a `*collector.Of[Info]`. Each built-in
exports it with that name. A caller runs the collector alone with
`Key.Collect(ctx, src, prior)`, which gives the `*Info` with no type assertion,
or builds it with `Key.NewWith(src)`. It reads the fact typed with `Key.From`,
from the facts of a run or from the prior of a collect function. A collector
that depends on `dmi` reads `dmi.Key.From(prior)`, a `*dmi.Info`, which the
compiler checks:

```go
d, err := dmi.Key.From(prior)
if err != nil {
    return nil, err
}
if d == nil {
    // dmi gave no fact, such as on macOS.
}
```

The variant is unexported, and `collect` selects it with the family of `src`. Do
not add a `Collector` interface to the package. A read that the collector does
not give, such as one process, is a function of the package that takes the
sources: `process.Read(ctx, src, pid)`.

## Step 3: per-OS struct implementations (no build tags)

Each file declares an unexported struct for its OS. A caller builds the
collector only with `Key.NewWith`, so the variants are not part of the SDK. The
struct has a typed `Collect`, which `collect` calls. The struct reads the host
only through its source fields: `FS` for files, `Exec` for commands, and `Now`
for the clock. `wire.Wire` sets these fields from the caller's sources. Thus a
test, or osapi's fake host, gives the files and the command output, and the
collector reads them as it reads a real host.

**`linux.go`:**

```go
// (MIT header). The file has no //go:build tag.
package cpu

import (
    "context"
    "fmt"

    "github.com/avfs/avfs"
    "github.com/avfs/avfs/vfs/osfs"

    "github.com/osapi-io/gohai/pkg/gohai/collector"
    "github.com/osapi-io/gohai/pkg/gohai/source"
)

type linux struct {
    FS   avfs.VFS      // files: /proc, /sys, /etc
    Exec source.Runner // commands: lscpu, ip, df
}

func newLinux() *linux {
    return &linux{FS: osfs.NewWithNoIdm(), Exec: source.Commands()}
}

func (l *linux) Collect(
    ctx context.Context,
    _ collector.FactReader,
) (*Info, error) {
    b, err := l.FS.ReadFile("/proc/cpuinfo")
    if err != nil {
        return nil, fmt.Errorf("read /proc/cpuinfo: %w", err)
    }

    return parseCPUInfo(b), nil
}
```

`darwin.go` has the same shape, with `type darwin struct`, `newDarwin()` and its
own `Collect`. Darwin reads through `sysctl`, `ioreg` and other commands, run
through `Exec`. It has no build tag.

The values that `Collect` returns set the status of the collector in the facts
(`_status`):

| `Collect` returns                                    | Status        |
| ---------------------------------------------------- | ------------- |
| the fact and no error                                | `ok`          |
| `nil` and no error: the host has nothing to report   | `absent`      |
| `nil` and `collector.ErrUnsupported`                 | `unsupported` |
| `nil` and an error                                   | `failed`      |
| the fact and an error: what it read before the error | `partial`     |

A variant with nothing to read on its platform, such as the macOS variant of a
Linux-only collector, returns `nil, collector.ErrUnsupported`. When one read of
several fails, return the fact of the reads that worked with the error, so the
status is `partial` and the other facts stay.

Add `debian.go` / `rhel.go` **only** when the distribution is really different
from generic Linux. For example, `package_mgr` needs apt or dnf. In all other
cases, the generic `linux` struct covers all hosts that are not darwin.

Read the source the way Ohai reads it. When a fact has a value today, keep the
arithmetic that gives that value.

## Step 4: add the `Facts` field, then generate

Add one field to the `Facts` struct in `pkg/gohai/facts.go`, with the type of
your collector's `*Info` and a JSON name equal to the name that `collector.New`
got:

```go
CPU *cpu.Info `json:"cpu,omitempty"`
```

Then run `go generate ./pkg/gohai/internal/gen/...` or `just generate`. The
generator in `pkg/gohai/internal/gen/` reads the `Facts` struct and writes
`pkg/gohai/builtins.gen.go`: the `builtinCollectors` list, which calls
`Key.NewWith(src)` for each collector, the `set()` switch that puts each result
into its field, and the `builtin()` switch that `Facts.Fact` reads each field
with. Do not edit `builtins.gen.go` by hand.

`registerBuiltins` returns an error when a `Register` call fails, such as on a
duplicate name, and `gohai.New` returns it. `TestBuiltinCollectors` in
`pkg/gohai` fails when a collector has no `Facts` field of its name, no schema
property or no docs page.

## Step 5: tests (100% coverage, one test file)

**One file only**: `<name>_public_test.go`. Do not split into
`linux_public_test.go` or `darwin_public_test.go` files. The test builds each
variant with `Key.NewWith`, as a caller does. The family of `src` selects the
variant, and a fake gives each source that the variant reads. Do not add an
alias of a variant in `export_test.go`. Use `export_test.go` only for a helper
that `Key.NewWith` cannot reach, such as a limit or a timeout that a row must
make short.

A source that a row leaves zero is the real host's, so give each one that the
variant reads: `sourcetest.FS(s.T(), nil)` is a host with no files, and
`sourcetest.Commands{}.Runner(s.T())` is a host with no commands. A variant
always has its sources, so it does not check them for nil.

The file must have these contents, in this order:

1. `TestKey`. It builds the collector with `Key.NewWith`, and asserts `Name()` /
   `Category()` / `DefaultEnabled()` / `Dependencies()` / `Privilege()`.
2. `TestCollect`. **One** table-driven method, with a
   `variant: "linux" | "darwin"` column. Each row gives its files and its
   command output. The loop builds the collector for each OS:
   ```go
   switch tt.variant {
   case "linux":
       c = cpu.Key.NewWith(source.Sources{
           Family: family.Debian,
           FS:     sourcetest.FS(s.T(), tt.files),
           Exec:   tt.runner.Runner(s.T()),
       })
   case "darwin":
       c = cpu.Key.NewWith(source.Sources{
           Family: family.Darwin,
           FS:     sourcetest.FS(s.T(), nil),
           Exec:   tt.runner.Runner(s.T()),
       })
   }
   ```
   `tt.runner` is a `sourcetest.Commands`: its `Out` and `Err` maps answer a
   command line, such as `"sysctl -n hw.logicalcpu"`. `Runner` makes the
   `source.Runner` that answers them. Never write a runner by hand.
3. Optional: separate test methods for public helper functions that are really
   pure and independent (`TestHumanDuration`, `TestBytesToString`,
   `TestNeighFamily`). These are permitted because the helper has its own
   contract. **Do not** make `TestReadX` methods that test bridge code that
   `TestCollect` already tests.

**The test seams are the sources.** A row gives files, command output, a clock
and name lookups. Do not add a package `var` that a test replaces for a read. Do
NOT add wrappers in the middle, such as `readCPUFn = readCPU`. That is test-only
code in production code, and the consistency rule forbids it.

No test file has a build tag. `go test ./...` runs all tests on each development
OS.

**Coverage check:**

```bash
go test ./... -coverprofile=/tmp/cov.out
go tool cover -func=/tmp/cov.out | grep -v '100.0%'
```

The expected result is empty output. All files are at 100%.

## Step 6: write the collector doc

`docs/collectors/<name>.md` is a functional spec that is complete in itself. It
must have these sections, in this order:

- `# <Name>` and **Status:** Implemented ✅
- **Description**. What the fact is, why consumers want it, and typical values
  on Linux and on macOS. Use our voice.
- **Signals**. Only for complex collectors. Refer to `docs/collectors/fips.md`
  as an example.
- **Collected fields**. The table of the fields of `Info`, between the markers
  `<!-- BEGIN fields: ... -->` and `<!-- END fields -->`. Do not write it:
  `just docs-generate` writes it from the `doc` tag of each field, and
  `just docs-gen-check` fails when it is stale. Give each field that
  `gohai collector get` lists a `doc` tag, such as
  `doc:"The short hostname, for example web01."`: `gohai collector validate`
  refuses a field with none. The doc is plain text, with no backticks and no
  Markdown. After the table, give the schema mapping of each field that has one:
  its OCSF path first (`os.kernel_release`, `device.cpu_count`), else the
  OpenTelemetry attribute (`host.cpu.vendor.id`). `schemas/field-mapping.md` has
  the mapping of each field. Fields inside a field, such as the fields of each
  process, get a table of their own, written by hand.
- **Platform support**. A table.
- **Example output**. Realistic JSON for Linux and macOS.
- **SDK usage**. A Go snippet that uses `gohai.New(...).Collect(ctx)`.
- **Enable/disable**. The CLI flags.
- **Dependencies**. Other collectors.
- **Data sources**. The method, step by step, in OUR voice. Use a section for
  each OS when the behavior is different. No "vs. Ohai" parity comparison. Name
  Ohai in the text only when a specific method choice needs attribution.
- **Backing library**. The Go library or libraries that we wrap.

**No "Known gaps vs. Ohai" section.** Methodology gaps are GitHub issues with
the labels `methodology-gap` and `component/collectors`, with the name of the
collector in the title.

Use `docs/collectors/shells.md` as the canonical template.

## Step 7: update `docs/collectors/README.md`

In `docs/collectors/README.md`, change the "Implemented" column of the collector
from 🚧 to ✅, with the source in parentheses: `✅ (procfs + sysctl)`,
`✅ (stdlib)`.

## Step 8: verify

Run `gohai collector validate`, and read what
`gohai collector get --name <name>` shows: the constructor, what it needs
privilege for, the fields, and the files and commands that the collector reads
on each platform. `gohai collector spec get` lists each part of a collector, as
[The parts of a collector](reference/spec-collector.md) does. A program that
embeds gohai mounts the same commands with `cmd.NewCollectorCommand(path)`, so
it prints the same list. osapi mounts them as `osapi agent collector`.

```bash
go build ./...
go test ./... -count=1
just go-vet
go run . collect --collector.<name> --pretty
```

## Step 9: commit

```
feat(<name>): add <name> collector

Reads <files / commands> through the collector's sources, as Ohai's
<Y> does. Field names follow OCSF / OpenTelemetry conventions where
applicable (<list>). Supports Linux and macOS; collect selects the
variant from the family of its sources.

Closes #<N>  (if work closes a methodology issue)
```

Follow [Conventional Commits](https://www.conventionalcommits.org/) with the
50/72 rule. For the full conventions, refer to
[CONTRIBUTING.md#commit-messages](../CONTRIBUTING.md#commit-messages).
