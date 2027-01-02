# Contributing

Thank you for your contribution to gohai.

## Before you start

- Read the [Code of Conduct](CODE_OF_CONDUCT.md). It applies to all
  communication in this repository.
- **Design pages.** The design pages of this repository are in
  [osapi-io/specs](https://github.com/osapi-io/specs), under
  `components/gohai/`. Read them before you change the behavior. When you change
  the behavior, change the design page in the same work. A design page in this
  repository becomes incorrect when the code changes. No check finds the
  difference.
- **Examine the work that exists.** Look for a pull request or an issue about
  the change. If you find one, use what it says in your work.
- **Keep each release compatible.** From v0.4.0, a release of osapi keeps what
  the last minor release gives its users, because a team builds its platform on
  a release
  ([ADR 0082](https://github.com/osapi-io/specs/blob/main/adr/0082-each-release-is-compatible-with-the-last-minor.md)).
  The rule covers the API, the SDK and the CLI commands with their flags and
  their `--json` output. It also covers the config keys, the cluster file, the
  join string, the NATS subjects and KV keys that components share, and the
  stored state. A form that a change removes or renames keeps working, with a
  warning, for one minor release. The next minor release removes it. A
  controller works with the agents of the last minor release. Stored state moves
  only through a migration. A form that no release has, such as a form that only
  `main` has, changes everywhere in one change, with no deprecated flag and no
  field for old callers. For a change to the API, open an issue first. Then the
  maintainers can discuss it before you do the work.

## Prerequisites

Install the tools with [mise]:

```bash
mise install
```

- **[Go].** gohai is written in Go. The project supports the two latest major
  versions of Go. Use one of them.
- **[uv].** A Python package runner. `just md-fmt` uses it to run [mdformat]. It
  installs nothing into the repository.
- **[just].** The task runner. Use it to build, test and format. Without mise,
  install it with `brew install just`.

### Coding agents

This repository works with any coding agent that reads `AGENTS.md`. `CLAUDE.md`
points to `AGENTS.md` and to the osapi-io constitution. Prepare your agent as
its documentation tells you. This repository does not need a plugin or an
extension.

## Setup

Download the shared justfiles and install the dependencies:

```bash
just fetch
just deps
```

## Project structure

The library is `pkg/gohai`. Its private support is in `pkg/gohai/internal/`. The
CLI is a consumer of the library, and the top-level `internal/` holds only code
of the CLI.

- **`main.go`.** The entry point at the repo root. It makes the command tree
  with `cmd.New()`, and runs it with `cmd.Execute()`.
- **`cmd/`.** The Cobra CLI subcommands.
  - `root.go`. The root command, the banner, the context setup and the
    `AddCommand` calls.
  - `collect.go`. `gohai collect`, the collector flags and the SDK calls. It
    sends the output to `internal/cli/`.
  - `collector.go`. `gohai collector list`, `get`, `spec get` and `validate`,
    from `internal/catalog` and `internal/spec`.
  - `extension.go`. `gohai extension list`, `get`, `spec get`, `validate` and
    `create`, for the extensions that the binary has.
    `NewExtensionCommand(path)` is exported, as `NewCollectorCommand` is, so
    that a program that embeds gohai mounts the same commands.
  - `validate.go`. `gohai validate`. It validates JSON against the schema of
    `pkg/gohai/validate`, from stdin or from `--file`.
  - `skill.go`. `gohai skill list`, `get` and `install`, for the skills of
    `internal/skills`.
  - `version.go`. `gohai version`. The build-time identity, through
    `caarlos0/go-version`.
  - `docs.go`. `WriteDocs`, which writes the reference pages of the CLI under
    `docs/reference/`: a page for each command, from the command tree, and a
    page for each spec and its rules. `docgen/` is the generator that
    `go generate` runs. `just docs-gen-check` fails when a page is stale, so a
    change to a command, a flag or a spec runs `just docs-generate` and commits
    the pages. mdformat does not format them, as gofumpt does not format
    generated Go.
  - `xbuild.go`. `gohai xbuild`. It builds a gohai binary with extensions
    compiled in, through `pkg/gohai/xbuild`, with the `main.go` of gohai, and
    finds the version of gohai that the binary builds from.
- **`internal/catalog/`.** What the CLI prints about the built-in collectors.
  `pkg/gohai/` never imports it.
  - `catalog.go`. `Specs` and `Spec`: what each collector returns and what it
    reads, from a run of each collector on an empty host of each platform, and
    the reads of a host with content that a `collector.ContentReader` declares.
  - `registry.go`. `Registry`: the sorted names and the categories of the
    collectors. The CLI uses it to list the collectors and to build its flags.
  - `builtins.gen.go`. The built-in collector list, which
    `pkg/gohai/internal/gen/` writes with the list of the SDK.
  - `extension.go`. `ExtensionSpecs`: the Specs of the extensions of the binary,
    from a run of each on the same empty hosts.
- **`internal/spec/`.** What each command group tells an author or an agent: the
  terms of what it describes, and the rules of its validate command, each with
  its fix. Each group declares a `Spec` and `Checks` one time. Its `spec get`
  prints the `Spec`, and its `validate` help and problems read the `Checks`, so
  the rules come from the binary, not from a page or a skill.
  - `guide.go`. `Term`, `Kind`, `Spec`, `Section`, `Check` and `Checks`.
  - `collector_spec.go` and `collector.go`. `CollectorSpec`, `CollectorChecks`,
    and `Problems`, which checks the specs of `catalog.Specs` against the
    checks.
  - `extension_spec.go` and `extension.go`. `ExtensionSpec`, and
    `ExtensionChecks`: the rules of `extensiontest.Rules`, which the public
    `extensiontest` package holds so that the test of an extension checks them
    too, and the rule of a schema file.
  - `facts.go`. `FactChecks`, the rules of `gohai validate`, and `FactProblems`,
    which gives a problem for each value of a document of facts that breaks the
    schema, with its JSON pointer.
- **`internal/jsonfields/`.** The fields of a struct as `encoding/json` encodes
  them. The fields of an embedded struct with no JSON name are fields of the
  struct, and a shadowed or an ambiguous name is left out. `catalog` lists the
  fields of a fact with it, and the `doc` rule of `extensiontest` checks the
  same fields.
- **`internal/readlog/`.** The empty host that logs each read, which
  `catalog.Specs` runs the collectors on, and `Logged`, which logs each read of
  a host with content, such as a host fixture.
- **`internal/skills/`.** The agent skills that the binary embeds, in
  `resources/`, one directory for each skill. `Install` writes them into a
  repository for each agent tool, and the gohai section of `AGENTS.md`, from
  `section.md`, between markers. For Claude Code it also writes a section in
  `CLAUDE.md` that imports `AGENTS.md`. With check, `Install` writes nothing and
  gives what is not current, for `gohai skill install --check`. A skill sends
  the agent to the commands of the binary, and does not copy their output.
  `section.md` is formatted by `just test`, so a repository that formats its
  markdown with mdformat does not change the section.
- **`internal/skeleton/`.** The extension module that `gohai extension create`
  writes. `template/` holds its files. gosod renders each `.tmpl` file as a
  `text/template`, and the Go files end in `.tmpl`, so the gohai module does not
  build them. `Write` keeps the seeded files that a repository has, and refuses
  an author file that is there. `TestCreateBuildsAndTests` runs create, then
  `go test` and `go tool gohai` in the new module, with the go command.
- **`internal/cli/`.** The CLI output helpers. `pkg/gohai/` never imports them.
  - `theme.go`. The Maxheadroom palette (`#b4a7d6` lavender accent), `Banner()`,
    and the color helpers for each role (`Mute`, `Accent`, `OK`, `Err`, `Info`,
    `Success`, `Failure`).
  - `output.go`. `WriteOutput`, `WriteJSON`, `WriteFlat` and
    `WriteCollectorList` for the collect subcommand.
  - `help.go`. The help of each command, Short then Long, and the errors:
    `PrintError`, `ExitCode` (0, 1, or 2 for a usage error), `Usage`, `Reported`
    and `GuardGroups`.
  - `helpjson.go`. `HelpJSON` for `help --json`, `Contract` (how a command
    reports an error, and the exit codes), `WantsJSON`, which reads the
    persistent `json` flag of the root, and the JSON error document.
- **`pkg/gohai/`.** The public SDK.
  - `gohai.go`. The `Gohai` struct, `New()` and `Collect()`.
  - `facts.go`. The `Facts` struct, with typed collector fields and the JSON and
    Flat methods. It is the one list of the built-in collectors. The facts of an
    extension are beside the fields in the JSON, under their names, and
    `collector.Of.From` reads them.
  - `builtins.gen.go`. Generated from `Facts` by `pkg/gohai/internal/gen/`: the
    built-in collector list and the setter of each `Facts` field.
  - `options.go`. The functional options (`WithEnabled`, `WithDisabled`,
    `WithCollectors`, `WithSources`, `WithExtension`).
  - `register.go`. `Register`, which an extension calls from `init`,
    `Extensions`, and `BuiltinNames`, the names of the built-in collectors that
    an extension can depend on. `Register` is the one global state of gohai, as
    `sql.Register` is of `database/sql`.
- **`pkg/gohai/collector/`.** The public contract of a collector.
  - `collector.go`. The `Collector` interface, `Category`, `Status`, and the
    errors `ErrUnsupported`, `ErrDependencyFailed` and `PanicError`.
  - `extension.go`. `New`, which makes a collector `Of[T]` from its name, its
    category and its read, for a built-in as for an extension, the options
    `OptIn`, `DependsOn`, `Unprivileged`, `Privileged`, `ContentReads` and
    `Network`, `Key`, `FactReader`, and the `Extension` interface that only `Of`
    has. Each built-in package exports its `Of` as `Key`, such as `dmi.Key`.
    `From` reads a fact typed, from the prior of a collect function or from
    facts. `Decode` reads the JSON of a fact typed, with no `T`.
  - `privilege.go`. `Privilege`, what a collector reads that only root can read,
    with `NoPrivilege`, `NeedsPrivilege` and `Problem`.
  - `reads.go`. `Reads` and the optional `ContentReader`: what a collector reads
    on a host with content, past the reads of the empty host.
  - `sources.go`. `IsDarwin(src)` and `Family(src)` select a variant.
- **`pkg/gohai/source/`.** `Sources`: the filesystem, the command runner, the
  clock, the platform family and the name resolver that a collector reads. A
  zero field is the real host. `Host()` gives the real host. `Runner` is the
  interface of the command runner, and `Resolver` of the name lookups.
- **`pkg/gohai/sourcetest/`.** The sources of a collector test, for gohai and
  for an extension. `FS` gives a memory filesystem that holds the given files.
  `Host` gives the sources of a captured host. `Commands` holds the command
  output of a table row, and its `Runner` is a `source.Runner` that answers it.
  Its helpers stop a test through `testing.TB`.
- **`pkg/gohai/extensiontest/`.** The rules of an extension: `Rules`, and
  `Problems`, which `gohai extension validate` reports. `SourceProblems` reads
  the Go code of a package, and of the packages of its module that it imports,
  with `go/packages` and `go/types`, for a panic and for a read of the host
  around `src`. `Check`, which an extension calls from its own test, fails the
  test with one error for each rule that the extension or the code of its
  package breaks, with its fix. The rules are here, not in package `gohai`, so
  that the SDK that runs facts stays small.
- **`pkg/gohai/validate/`.** The JSON Schema of the facts, embedded from
  `gohai.schema.json`. `Schema` returns it, and `JSON` validates a document.
  `just go-generate-check` fails when the schema, or a mock, differs from what
  `go generate` writes.
- **`pkg/gohai/ocsf/`.** The conversion of the facts to OCSF.
- **`pkg/gohai/xbuild/`.** The build of a binary with extensions compiled in,
  for `gohai xbuild` and for a program that embeds gohai, such as osapi. `Build`
  writes the `main.go` of the program, an `extensions.go` that blank-imports
  each extension, and a `go.mod`, and runs the go command through `Toolchain`, a
  `source.Runner` with no timeout.
- **`pkg/gohai/collectors/<name>/`.** The public sub-package of each collector.
  Use the osapi pattern of one struct for each OS, with no build tags. The
  canonical reference is `pkg/gohai/collectors/shells/`.
  - `<name>.go`. The `Info` struct, with a `json` and a `doc` tag on each field.
    A number or a flag for which 0 or false is a value, and that the source can
    leave out, is a pointer with `omitempty`, such as `*int`, `*int64` or
    `*bool`. Thus a real 0 or false stays in the fact.
    `var Key = collector.New(name, category, collect, opts...)` makes the
    collector and the typed key of its fact. The options give the rest: `OptIn`,
    `DependsOn(keys...)`, `Privileged` or `Unprivileged`, `ContentReads` and
    `Network`. `collect(ctx, src, prior) (*Info, error)` selects the variant
    from the family of `src` and runs it, such as
    `wire.Wire(newLinux(), src).Collect(ctx, prior)`: `wire.Wire` gives the
    variant the sources of `src`. A caller builds the collector with
    `Key.NewWith(src)`, a `collector.Collector`, as `sha256.New` returns
    `hash.Hash`, or reads its fact typed with `Key.Collect(ctx, src, prior)`.
    The variant is unexported, and a package has no `Collector` type of its own.
    A read that the collector does not give, such as one process, is a function
    of the package that takes the sources, such as
    `process.Read(ctx, src, pid)`. The file also has the helpers that all OS
    variants share, such as shared parsing and shared constants.
  - `linux.go`. `type linux struct { FS avfs.VFS; Exec source.Runner }`, with
    `newLinux()` and the typed `(l *linux) Collect(ctx, prior) (*Info, error)`
    method. The variants are unexported: `collect` builds them. A collector that
    reads the clock also has `Now func() time.Time`. Add a field only when the
    collector needs it. Each read of the host goes through these fields. **No
    build tag.**
  - `darwin.go`. `type darwin struct { FS avfs.VFS; Exec source.Runner }` with
    `newDarwin()` and its typed `(d *darwin) Collect(ctx, prior)` method. **No
    build tag.**
  - `debian.go` / `rhel.go`. Add these only when a distribution is really
    different. They use the same pattern, and the switch of `collect` selects
    them.
  - `<name>_public_test.go`. The **only** test file of the tests themselves. At
    the top, it has a table-driven `TestKey` for the name, the category, the
    default, the privilege and the dependencies of `Key`. It has one
    table-driven `TestCollect`. Each row has a
    `variant: "linux" | "darwin" | "host"` column. A `linux` or `darwin` row
    builds the collector with `Key.NewWith`, with the family of that OS and a
    fake for each source that it reads. A `host` row gives the real output of a
    captured host to `Key.NewWith` ([Real-host fixtures](#real-host-fixtures)).
    It can also have separate test methods for public helpers that are really
    pure, for example `TestHumanDuration` and `TestBytesToString`. There are no
    `linux_public_test.go` / `darwin_public_test.go` files.
- **`pkg/gohai/internal/`.** The private support of the library. A program
  outside gohai cannot import it.
  - `registry/`. The engine. It registers collectors, resolves the dependencies,
    runs the collectors at the same time and records the status of each.
  - `gen/`. The generator of `builtins.gen.go` and of
    `internal/catalog/builtins.gen.go`. `just generate` runs its `//go:generate`
    directive.
  - `schemagen/`. The generator of `validate/gohai.schema.json`, from
    `gohai.Facts`.
  - `factschema/`. The JSON Schema of the fact of an extension, which
    `validate.ExtensionSchema` gives.
  - `wire/`. `Wire` sets the `FS`, `Exec`, `Now`, `Resolver`, `HTTP` and
    `Family` fields of a built-in variant from the sources. A field with one of
    those names and another type gets its zero value, so the variant cannot read
    the real host through it.
  - `mocks/`. The gomock doubles of the interfaces of `collector` and `source`,
    for gohai's tests. `go generate` writes them.
  - `pattern/`, `dscl/`, `pcidev/`, `cloudmetadata/`. The shared code of the
    collectors.
- **`schemas/`.** The field-name artifacts. It has no Go code.
  - `field-mapping.md`. The tier mapping of each field (OCSF/OTel/ convention),
    with citations. It has 1175 rows. A test of `pkg/gohai/ocsf` checks that
    count.
  - `ocsf-gaps.md`. The candidates for upstream OCSF PRs, from the audit that
    the page gives the date of.
  - `ocsf-extension/` and `references/`. The OCSF vendor extension and the
    reference files of the audits.

## Code style

`just go-fmt` formats the Go code with the formatters that `.golangci.yml`
enables. [golangci-lint] runs them, and it also examines the Go code for
problems. CI makes sure that both pass.

```bash
just go-fmt-check   # Check formatting
just go-fmt         # Auto-fix formatting
just go-vet         # Run linter
just go-dead-check  # Fail on functions that nothing reaches
```

`.golangci.yml` lists the linters and the formatters that run. Read the lists
there. A copy of a list in a page becomes incorrect when the configuration
changes. Formatting does not apply to generated files (`*.gen.go`, `*.pb.go`).

Fix a `revive` finding in the name or the code. When a name must be different in
an API, give it an explicit name, such as a struct tag.

Do not write an em dash, in a page or in a Go comment. The generated docs come
from the comments, so a comment is a page too. The rule also applies to a UI. Do
not write an em dash in a comment of its source, or in the text that a person
reads.

`go-dead-check` runs `deadcode`. It fails on each function that no `main` and no
test reaches, which no linter finds. Remove the function, or call it.

### Documentation

[mdformat] formats the markdown files, through `uvx`. CI makes sure that the
format is correct.

```bash
just md-fmt-check   # Check formatting
just md-fmt         # Auto-fix formatting
```

Write each page in Simplified Technical English, as
[the osapi-io constitution](https://github.com/osapi-io/specs/blob/main/CONSTITUTION.md)
requires.

## Code standards

### Function signatures

If a function has parameters, write its signature on more than one line. Put
each parameter on its own line. Put the last `)` and the return types on their
own line:

```go
func FunctionName(
    param1 type1,
    param2 type2,
) (returnType, error) {
}
```

A test entry point, such as `func TestServerPublicTestSuite(t *testing.T)`, is
the one exception. Write it on one line, as `go test` shows it. Each other
function with parameters has the signature on more than one line.

Write a function that has no parameters on one line:

```go
func Name() string {
}
```

Then a new parameter shows as one added line in a diff, not as a changed
signature.

### File names

Give a file the name of what it holds. Do not use `helpers.go`, `utils.go` or
names of that type. They tell where code is, not what it is. They also collect
code that has no other place.

`types.go` holds only type declarations: structs, interfaces, constants and
aliases. Put a function in a file that has the name of what the function does.

A test file has the name of the production file that it tests: `foo.go` has
`foo_public_test.go` and `foo_test.go`. `export_test.go` is an exception, and so
is `unmapped_public_test.go` of a collector
([Real-host fixtures](#real-host-fixtures)). If a test file becomes too large to
read, split the production file first. Then each test file keeps its production
file. `just go-test-name-check` fails a test file that has no production file of
the same name in its directory.

### Go patterns

- Do not call `panic` in code that is not a test. Return an error, also for a
  registration error or a programming error. `main` reports the error and exits
  with a code that is not zero. A `recover` that stops a panic from a dependency
  is permitted. The `forbidigo` linter fails a `panic` outside a test.
- Read and write files through [avfs], so that a test can use a file system in
  memory. This applies to tools that run at build time too: generators,
  scaffolders and the tools that write docs.
- Use NATS through [nats-client](https://github.com/osapi-io/nats-client). A
  package may import `nats.go` or `jetstream` for their types. A call that
  connects, creates a stream, a KV bucket or an object store, publishes or
  subscribes goes through nats-client. nats-client itself is the exception.
- Wrap errors with `fmt.Errorf("context: %w", err)`. Then the chain names each
  layer. `errors.Is` and `errors.As` can examine the chain.
- Check each error. Return it or wrap it. When an error cannot change the
  result, discard it with `_ =`. Examples are the `Close` or the stderr write of
  a process that stops. Do not discard the error of a parse, a decode, a flag or
  a metric. A discarded error of that kind gives a silent zero value. Do not
  write a `//nolint` comment. Fix each linter finding in the code, or change
  `.golangci.yml` in each repository.
- Declare a value that has a meaning one time, as a constant, and use the
  constant. The `goconst` linter fails a string that a package repeats, outside
  the arguments of a call and outside the tests. The defaults of goconst set the
  limits.
- Return early. Do not put the successful path inside conditions.
- Give an unused parameter the name `_`.
- Put imports in three groups, with a blank line between them: the standard
  library, third-party packages, then local packages. The gci formatter of the
  lint checks the groups and their order.
- A package holds one kind of thing, and its name tells what. Do not make a
  package named `util`, `common`, `helpers` or `shared`.
- The name of a package is the last part of its path. An exported name does not
  repeat it inside a longer name: `atomicfile.Write`, not
  `atomicfile.WriteFileAtomic`. The main type can have the name of the package,
  as `time.Time` does.
- A caller does not need an alias. If two packages that a file imports have the
  same name, rename one of them. Mock packages are the exception. Each is named
  `mocks`, so a test that uses two of them gives one an alias. A clash with a
  package outside the module, or between two names that are both correct, also
  takes an alias.
- A directory can group packages that belong together. Do not put many packages
  under one package.
  [A Go package is one thing](https://github.com/osapi-io/specs/blob/main/CONSTITUTION.md#a-go-package-is-one-thing)
  tells why.
- A read of a store gives "not found" only when the store says that the item is
  absent. Return each other error of the read. If you do not, an outage looks
  like a missing item: a 404, a short list, or a delete that reports success.
- Give the ctx of the caller to each call that can block, such as a request, a
  read of a store or a command. Do not call `context.Background()` in a function
  that has a ctx. Then a stop or a timeout cancels the call. For work that must
  continue after the caller stops, use `context.WithoutCancel(ctx)`, and write a
  comment that tells why. Outside the tests, the `contextcheck` linter fails a
  call that does not get the ctx of its caller.
- A change of more than one file can stop after each write, for example when the
  process stops or the disk is full. Put the writes in an order where each state
  between two writes is valid. If no order is valid, write a record first, and
  let the next run read the record and complete the change.

### Test doubles

For an interface that this organization defines, generate the double with
`mockgen` and commit it. Do not write a struct by hand for it.

A generated mock is in a `mocks` package next to the code that it mocks. A
`generate.go` file in that package holds the directive:

```go
package mocks

//go:generate go tool go.uber.org/mock/mockgen -source=../types.go -destination=types.gen.go -package=mocks
```

The tool dependencies of the module supply the generator. Thus each checkout
runs the version that `go.mod` records. The names of the generated files end in
`.gen.go`. Commit these files. Do not put mocks in `gen/`. That name is for API
code generation.

If the interface is **unexported**, a sibling package cannot hold the mock. The
mock must import the package to name the types of the interface. The tests of
the package must import the mock. Thus generate the mock into the package. Give
the mock a destination that only tests use. Then the mock library is not a
dependency of code that imports the package:

```go
// generate.go, in the package that declares the interface
package thispackage

//go:generate go tool go.uber.org/mock/mockgen -source=thing.go -destination=thing.gen_test.go -package=thispackage
```

In both cases, the directives are in a `generate.go` that holds no code. The
name of the generated file has `.gen`, so a reader knows not to edit it.

If many tests set the same expectations, write a constructor that returns a
configured mock. Do not write a type by hand for it. The generated mock is still
the type that satisfies the interface.

Write these three doubles by hand, because a generated one gives no advantage:

- A double for a standard library interface: `net.Conn`, `fs.File`, `io.Writer`,
  `slog.Handler`. These interfaces do not change when our code changes.
- A double that has a real implementation of the behavior under test, for
  example signatures from a key pair that the test generates.
- A recorder for a dependency that a goroutine calls, if the test cannot wait
  for that goroutine. A generated mock counts the calls at a time that the test
  cannot control. Write that reason where you define the recorder.

### File headers

Start each `.go` file with the MIT license header. Copy the words of the header
from a Go file in the repository, but not its year. In a file with a build tag,
put `//go:build` on line 1, then a blank line, then the header.

The year in the header of a file is the year that somebody created the file. A
new file gets the current year. Do not change the year after that, also when you
move or change the file. Do not copy the year from a different file or from
`LICENSE`. The files of a repository have different years.

`LICENSE` has the years of the project: the year of the first commit, a hyphen,
and the current year, such as `2025-2026`. When the two years are the same, it
has one year. Change the second year in the first change of each new year.

### Regular expressions

A `Must` helper, such as `regexp.MustCompile` or `template.Must`, panics, and
`forbidigo` fails it outside a test. Keep a regular expression in a package
variable with `pattern.New` from `pkg/gohai/internal/pattern`. A bad expression
then matches nothing, and a test in `pkg/gohai` fails.

### Descriptions as data

`catalog.Specs()` in `internal/catalog` describes each collector, and
`gohai collector list|get|spec get|validate` prints it. osapi mounts the same
command as `osapi agent collector` (`cmd.NewCollectorCommand(path)`). Thus a
change to a collector, to its description or to these commands changes what
osapi prints too. Change the data, never a copy. Then tag a release, so osapi
can take it. The rule is in
[Keep the descriptions in sync](https://github.com/osapi-io/specs/blob/main/CONTRIBUTING.md#keep-the-descriptions-in-sync).

### Error wrapping at the module boundary

Never let raw error types of a library go out through the public API. Wrap them.
Then callers do not need these packages in their module graph to handle an
error.

### The module stays on v1

gohai stays on v1.x, and does not move to a v2 module path. A minor release can
change the API of `pkg/gohai`, and no CI check, such as apidiff or gorelease,
guards the API. Only osapi depends on gohai, and osapi takes each change of the
API with its bump of gohai. A reviewer does not ask for a v2 or for a check of
the API.

## Tests

```bash
just test           # Run all tests (lint + unit + coverage + markdown format)
just go-unit       # Run unit tests only
just go-unit-cov   # Generate coverage report
go test -run TestName -v ./...  # Run a single test
```

The coverage target is 100%. `just test` fails when the total coverage is less
than the target. Thus a change that adds code without tests fails on your
machine and in CI:

```bash
just go-unit-cov-check   # Report coverage and fail below the target
```

`.github/codecov.yml` and the shared `go` justfile module both declare the
target. Change the two together. Put the Codecov settings only in
`.github/codecov.yml`. A `codecov.yml` at the root replaces it, and nothing
fails. The `threshold` of `.github/codecov.yml` absorbs the rounding of Codecov
only. `just go-unit-cov-check` is the exact gate at the target.

`.coverignore` names the code that the total does not count, such as the
generated mocks or the examples. Do not add a file to it to make the total reach
the target. Write a test.

### Test file conventions

- Public tests: `*_public_test.go`, in package `<name>_test`. They test the
  exported API. Write this type of test first.
- Internal tests: `*_test.go`, in package `<name>`. Use them only for what the
  exported API cannot reach.
- A test in package `<name>_test` has a name that ends in `_public_test.go`. A
  `*_test.go` file is always an internal test.
- Suite names: `*_public_test.go` has `{Name}PublicTestSuite`, and `*_test.go`
  has `{Name}TestSuite`.
- Use `testify/suite` with table-driven cases.
- Do not write a custom assertion message. Write `s.Equal(want, got)`, not
  `s.Equal(want, got, "expected equal")`. The name of the row tells what failed.
- Each row can fail, and it tests what its name says. A row whose check passes
  for any result, or that keeps a defect as the expected result, is not a test.
- Use example values in a test, a sample, a comment and a page: `example.com`,
  `192.0.2.0/24`, `2001:db8::/32`, and users such as `alice`. Do not copy a
  value from a real host, such as its hostname, its address, its users or the
  names of its applications. The repository is public.
- Write one suite method for each function under test. Success, errors and edge
  cases are rows in one table, not different methods.
- `export_test.go` gives external tests access to unexported symbols, through an
  alias or a setter. Do not use an alias to test again what the test of the
  caller already reaches. Use it for a helper that has its own contract.

### Tests in this repository

External tests in this repository are in a `_test` package next to the code that
they test. Tables have `validateFunc` callbacks. The setter form is
`SetXFn(fn) func()`. It returns a restore func, and the caller defers it.

`.coverignore` leaves out the generated mocks, the generators in
`pkg/gohai/internal/gen`, `pkg/gohai/internal/schemagen` and `cmd/docgen`, the
examples, and the root `main.go`. `main.go` gives the process's arguments,
streams and signals to `cmd.Execute`, which the tests of `cmd` run. The
`main.go` line is anchored to the root, so that a file named `main.go` in a
package is counted.

These rules are specific to collectors:

- **One `TestCollect` for each collector.** The one second suite is
  `unmapped_public_test.go` ([Real-host fixtures](#real-host-fixtures)). All
  scenarios are rows in one table with a `variant` column: `linux`, `darwin` or
  `host`. The rows include Linux, Darwin and each captured host, and the success
  paths and the error paths. Do not split into `TestCollectLinux` /
  `TestCollectDarwin`.
- **No alias of a variant.** The test of a collector builds each variant with
  `Key.NewWith` and the family of the OS.
- Use separate test methods only for public helpers that are really pure and
  have their own contract (`TestHumanDuration`, `TestBytesToString`). Do not use
  them for bridge code that `Collect` already tests.
- **Replace at the boundary.** Each `TestCollect` row replaces the raw call to
  the upstream library (`hostInfoFn`, `partitionsFn`, ...). Thus the bridge
  mapping runs on each row.

### Real-host fixtures

A fixture that a person writes can have the same error as the parser. Both come
from the same idea of the output. Thus each collector also has rows that read
the real output of real hosts (#774).

`pkg/gohai/collectors/<name>/testdata/<distro>-<version>/` holds what one host
gave:

- `fs/` holds each file at its path on the host. `fs/proc/meminfo` is
  `/proc/meminfo`. A `.keep` file holds a directory that is empty.
- `exec/` holds the output of each command line, in a file named for the line,
  escaped as `url.PathEscape` escapes it. A line that failed also has a file
  with the same name and `.exit`, which holds its exit status, and one with
  `.stderr` when it wrote to stderr.
- `link/` holds each symbolic link that `sources.txt` names, such as the
  `driver` link of a sysfs device, as a file at the link's path that holds its
  target.

A host path can have a character that the zip of a Go module refuses, such as
the `:` of a PCI address in `/sys/bus/pci/devices/0000:00:01.0`. Then give the
`testdata` directory a `go.mod` of its own, as `pci` and `packages` have. The
zip leaves out a directory with a `go.mod`, and the tests still read the files
from the repository.

`sourcetest.Host(t, dir)` gives these sources to a collector. Give the result to
the collector's `Key.NewWith`. Then the collector selects its variant from the
captured `os-release` or `SystemVersion.plist`, as it does on the host. A line
that failed gives an error with an `ExitCode` method, as `*exec.ExitError` does.
A row asserts values that you read from the captured files, not from the
collector.

A test of `internal/catalog` runs each collector on each of its host fixtures,
with `readlog.Logged`, and fails each read that `gohai collector list` does not
name for the family of the fixture. A Fedora or a SUSE fixture compares with
`rhel`. When a collector reads more on a host with content than on the empty
host, declare the reads with `ContentReads` (`collector.ContentReader`).

`Host` leaves `Now`, `Resolver` and `HTTP` at zero. Thus `Wire` gives the
collector the real clock and resolver, and the shared transport of the cloud
collectors. Set them on the result when a row needs them. The capture keeps the
stderr of a line that failed, and `Host` puts it in the line's error, as the
runner does. Thus a collector that tells a failure by its message, such as
ethtool's `Operation not supported`, sees it. It keeps only the links that
`sources.txt` names.

To capture the output again, for example when a distro updates, run this on a
machine that reaches the lab:

```bash
just fixtures-capture                 # each lab VM, and this machine
just fixtures-capture fedora-1        # one host
just fixtures-capture lab-hub         # the Mac hub of the lab
```

`scripts/fixtures/sources.txt` names the sources of each collector. Add the
sources of a collector there first. The capture replaces each private value,
such as a hostname, a user, an IPv4 or IPv6 address, a MAC, a UUID, a serial,
the provisioning UDID of a Mac, the value of a JSON field named for a serial
number, a disk's UUID, label or by-id name, the volume ID of a FAT partition, a
file system or partition label, a macOS volume name, a DNS domain of the host,
such as a search domain or a VPN's ts.net name, or an OpenSSH key or certificate
with its comment and the environment and command options before it, with a
placeholder. A key's placeholder has the same type and length. It finds them in
each form that a tool writes, such as the `\x2d` of an escaped systemd unit name
or the 32 hex digits of `/proc/net/if_inet6`, and also in the file names and the
command lines. On macOS it also replaces the name of each piece of software that
is not Apple's, such as a launchd label, an app, a kext or a system extension,
and the pid, status or port on its line, and each hash of 64 hex digits or more,
such as the boot-object hash of `kern.bootobjectspath`. Thus a capture from a
person's own Mac does not tell what that person installed. The capture reads
each file and runs each command as root on Linux, so a file under `/root` and a
command in `/usr/sbin` count. Then it searches the output and its paths for each
value, and for any UUID, UDID, serial-number field, disk name, volume ID, label,
volume name, ts.net name, address, hash or key blob, in any line, that is not a
placeholder. If it finds one, it writes no testdata and fails. Do not change a
captured file by hand. Capture it again.

When the lab has no host with the source, such as a cloud or a hypervisor, write
the fixture from the response that the provider or the tool documents, in
`testdata/documented/`. Give it each key that the documentation lists, with
example values, and name the page in the test. Do not copy a sample of the
documentation.

`unmapped_public_test.go` of a collector runs the collector on such a fixture,
or on a capture, and decides each key of the source. `mapped` names the key of
the fact that maps it. `dropped` gives the reason that the fact does not keep
it, such as `secret: ...` or `not a fact of the host: ...`. A key that is a fact
of the host is mapped. A map that the provider defines as labels of the resource
is a fact, and the fact keeps it: the tags of EC2, Azure, OCI, Alibaba Cloud and
DigitalOcean, and the labels of a Docker container. A map that the provider
passes as data to software in the guest is dropped: user data, vendor data, the
attributes of GCE, the metadata of OCI, the meta of OpenStack and the values of
the environment of a container. `unmapped.Problems` fails a key of the source
that no list decides. Thus a new key of a source fails the test.
`go_test_name_skip` in the justfile names each such file, because no production
file has its name.

## Quick reference

```bash
just fetch / just deps / just test / just go-unit / just go-vet / just go-fmt
gohai collect --pretty             # run default collectors
gohai collect --no-defaults --collector.cpu  # specific collectors
gohai collect --pretty | gohai validate      # validate against schema
gohai version                      # build info
```

## VFS and executor abstractions

A collector that reads files or runs commands uses two shared abstractions. It
does not read the host in a different way. Inject them as struct fields on the
variant for each OS. This is the same pattern as the Agent struct of osapi.

### `avfs.VFS`: filesystem

Use [`github.com/avfs/avfs`](https://github.com/avfs/avfs) directly, with no
custom wrapper. Production uses the real OS filesystem through
`osfs.NewWithNoIdm()`. Tests use `memfs.New()` with canned files at real
absolute paths, for example `/proc/meminfo` and `/etc/os-release`. Tests run the
real `ReadFile` / `Open` / `Stat` code path against content in memory. This is a
real integration test of how the collector uses the filesystem. It does not
replace a function with a stub.

The rule covers each file that gohai reads or writes, also in a tool that runs
at build time, such as the schema generator. Do not call `os.ReadFile` or
`os.WriteFile`.

**Struct shape for each OS:**

```go
type linux struct {
    FS avfs.VFS
}

func newLinux() *linux {
    return &linux{}
}

func (l *linux) Collect(
    ctx context.Context,
    prior collector.FactReader,
) (*Info, error) {
    b, err := l.FS.ReadFile("/etc/shells")
    // ...
}
```

**Test shape:**

```go
f := memfs.New()
s.Require().NoError(f.MkdirAll("/etc", 0o755)) // memfs requires the directory
s.Require().NoError(f.WriteFile("/etc/shells", canned, 0o644))
c := shells.Key.NewWith(source.Sources{Family: family.Debian, FS: f})
got, err := c.Collect(ctx, nil)
```

The reference implementation is `pkg/gohai/collectors/shells/`.

### `source.Runner`: command execution

`pkg/gohai/source` gives a minimal interface with one method:
`Execute(ctx, name, args...) ([]byte, error)`. Its gomock mock is `MockRunner`,
at `pkg/gohai/internal/mocks/`. The production implementation,
`source.Commands()`, wraps `exec.CommandContext`. It returns stdout, and puts
stderr in the error. A collector that runs commands (sysctl, sw_vers,
lsb_release, loginctl, lscpu, kextstat and others) holds the Runner as a struct
field.

**Struct for each OS, with a Runner:**

```go
type darwin struct {
    Exec source.Runner
}

func newDarwin() *darwin {
    return &darwin{Exec: source.Commands()}
}
```

`collect` sets the fields from the sources with `wire.Wire`. A variant is not
exported, so a test does not make one directly.

**Test shape (gomock):**

```go
ctrl := gomock.NewController(t)
mockExec := mocks.NewMockRunner(ctrl)
mockExec.EXPECT().
    Execute(gomock.Any(), "sw_vers", "-productVersionExtra").
    Return([]byte("(a)\n"), nil)

c := platform.Key.NewWith(source.Sources{
    Family: family.Darwin,
    FS:     memfs.New(),
    Exec:   mockExec,
})
```

To make the mocks again, run `go generate ./pkg/gohai/internal/mocks/...`, then
commit them. The pinned tool is `go.uber.org/mock`, the maintained fork of the
archived `golang/mock`.

### Migration status

All collectors use these abstractions. No Go file has the old `ReadFileFn` or
`RunCmdFn` struct fields. All new code and new collectors use them too. The
references are `pkg/gohai/collectors/shells/` (VFS only) and
`pkg/gohai/collectors/platform/` (VFS and Executor).

## Adding a new collector

[docs/adding-a-collector.md](docs/adding-a-collector.md) gives the steps. It has
the code examples, the file layout, the test setup and the commit template.

The **reference implementation** is `pkg/gohai/collectors/shells/`. Copy its
patterns exactly.

### A program can write a collector

The collector contract is public in `pkg/gohai/collector`. A program uses a
built-in collector with `pkg.Key.Collect(ctx, src, nil)`, which gives its
`*Info`, and a zero field of `src` is the real host. It reads a fact typed with
`pkg.Key.From`. A program that needs a fact that only it uses writes an
extension: `collector.New` makes it from its name, its category and its read, as
it makes each built-in, and its package registers it with `gohai.Register` from
`init`. `gohai xbuild` builds a gohai binary with it.
[docs/extensions.md](docs/extensions.md) has the steps, and the
`gohai-extension` skill teaches them to an agent. A fact that each host has goes
into gohai as a built-in.

### Done-definition (every collector, every time)

Before you mark a collector as complete, each item below must be true:

01. **You analyzed Ohai's plugin and spec** for HOW it collects: the data
    sources, the special cases of each distribution and the fallback chains. Our
    collection logic is the same as theirs, so we get their years of bug fixes.
    Each difference has a documented reason.

02. **You checked the OCSF schema** ([schema.ocsf.io](https://schema.ocsf.io/))
    for canonical field names. If OCSF has no field, you checked the
    [OpenTelemetry Resource Semantic Conventions][otel-semconv]. You recorded
    the schema mappings after the Collected fields table on the collector page,
    and in `schemas/field-mapping.md`. If a schema has a field that we can
    report but do not, add the field or write why not.

03. **The osapi pattern of one struct for each OS**. No build tags. The collect
    function selects the variant from the family of its sources. Each struct for
    an OS implements Collect, and reads the host only through its `FS`, `Exec`
    and `Now` fields.

04. **100% test coverage.**
    `go tool cover -func=/tmp/cov.out | grep -v '100.0%'` returns nothing for
    the files of the collector.

05. **One `<name>_public_test.go`, one `TestCollect`.** The one permitted second
    file is `unmapped_public_test.go`
    ([Real-host fixtures](#real-host-fixtures)). Linux and Darwin scenarios are
    in the same table, with a `variant` column. No separate
    `linux_public_test.go` / `darwin_public_test.go` files. No `TestReadX`
    methods that test bridge code that `TestCollect` already tests. The only
    permitted extra test methods are tests of pure public helpers, for example
    `TestHumanDuration`.

06. **The seams are the sources.** A test row gives the files, the command
    output, the clock and the name lookups, through `pkg/gohai/sourcetest` and
    the generated mocks of `pkg/gohai/internal/mocks`. Thus the parse runs on
    each row. No package `var` that a test replaces for a read, and no
    `readXFn = readX` wrappers in the middle of the collector.

07. **`docs/collectors/<name>.md`** is a functional spec that is complete in
    itself. It has these sections:

    - Description: what and why, in our voice.
    - Collected fields: the table that `just docs-generate` writes from the
      `doc` tag of each field of `Info`, then the schema mapping of each field
      that has one. Give the OCSF path first. If OCSF has no field, give the
      OpenTelemetry attribute.
    - Platform support.
    - Example output.
    - SDK usage.
    - Enable/disable.
    - Dependencies.
    - Data sources: the method, step by step, in OUR voice. Not an Ohai parity
      table.
    - Backing library.

    **No "Known gaps vs. Ohai" section.** Methodology gaps are GitHub issues
    with the labels `methodology-gap` and `component/collectors`, with the name
    of the collector in the title, such as `process: ...`.

08. **docs/collectors/README.md**: the row of the collector shows
    `✅ (<backing>)`.

09. **Lint clean**: `just go-vet` returns 0 issues.

10. **The commit message** tells the "why". It names the Ohai and OCSF
    references that gave the implementation, the extensions that we added to the
    upstream library, and each intentional difference.

11. **Check the GitHub issues** for tracked methodology gaps:
    `gh issue list --label methodology-gap --search "<name> in:title"`. If the
    work closes a tracked issue, the "Doc after this fix lands" block of the
    issue IS the content to paste into Data sources. The PR description must
    include `Closes #N`.

For the full steps, refer to
[docs/adding-a-collector.md](docs/adding-a-collector.md). It has the code
examples, the test setup, the doc template and the commit template.

## Color palette (Max Headroom)

```
#b4a7d6  lavender  accent, banner
#00d4ff  cyan      info hints
#50fa7b  green     success
#ff6ec7  pink      errors
```

`internal/cli/theme.go` defines all palette values as named constants. Never
pass raw ANSI escape strings in command code. Use the theme roles (`Accent`,
`OK`, `Err`, `Info`, `Mute`). `install.sh` uses the same `#b4a7d6` hex value as
a truecolor escape. Thus the install banner and the CLI show the same color.

## CLI architecture

All CLI output style and format is in `internal/cli/`:

- **`theme.go`.** The maxheadroom palette, `Banner()`, and the color helpers for
  each role (`Mute`, `Accent`, `OK`, `Err`, `Info`, `Success`, `Failure`).
- **`output.go`.** `WriteOutput`, `WriteJSON`, `WriteFlat` and
  `WriteCollectorList` for the collect subcommand, and `Print` and `Printf`.
- **`help.go`.** The help of each command, and how a command reports an error:
  exit 1, or 2 for an error in how it ran, and with `--json` one JSON document
  on stderr. An error of `Reported` writes nothing, because the output of its
  command already says what failed.
- **`helpjson.go`.** `help --json`, and `WantsJSON`. A command reads the
  persistent `json` flag of its root, so a command that a program mounts reads
  the flag of that program.

`cmd.Execute` decides color for each stream and wraps it with `cli.Colored`. A
stream takes color when it is a terminal, `NO_COLOR` is not set, and `TERM` is
not `dumb`. The helpers of `theme.go` paint only for a stream that `cli.Colored`
turned on.

The `cmd/` files are thin. They parse flags, call the SDK, and send all output
to `internal/cli/`. Do not use raw `fmt.Fprintf` with color codes in `cmd/`.

## Before you commit

Run `just ready` before you commit. It corrects what a tool can correct, such as
the format of each file:

```bash
just ready
```

## Branches

Make all changes on a branch. Make the branch from `main`. Give it the name
`type/short-description`, where `type` is the [Conventional Commits] type:

- `feat/add-retry-logic`
- `fix/null-pointer-crash`
- `docs/update-api-reference`
- `refactor/simplify-handler`
- `chore/update-dependencies`

## Commit messages

Use [Conventional Commits] with the 50/72 rule:

- **Subject line.** 50 characters or fewer, in the imperative mood, with no
  period at the end.
- **Body.** Wrap it at 72 characters. Put a blank line between the subject and
  the body.
- **Format.** `type(scope): description`.
- **Types.** `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `ci`,
  `chore`.
- Tell what changed and why, not how.

Write commit messages that help the reader. Keep the number of commits in a pull
request small. Most pull requests have one commit. A large pull request can have
a few. Use squash and rebase to combine commits.

## Submit a pull request

- **Describe your changes.** Tell what changed and why. Then a reviewer does not
  have to read the diff to find the reason.
- **Links to issues and pull requests.** Link to related issues and pull
  requests. Tell how your change is different from that work, or how it adds to
  it.
- **Examples.** Add examples or screenshots that show the effect of your change.
- **Checks.** A pull request merges only when each check that branch protection
  requires passes. `.github/repos.json` names them.
- **Draft pull requests.** If your change is not complete but you want to
  discuss it, open the pull request as a draft. Start the discussion in a
  comment, not in the description. Then you can change the description later and
  keep the discussion.

## AI usage

We write this repository with the help of AI tools. The
[AI Usage Policy](AI_POLICY.md) applies to all contributions. Tell which tool
you used. Make sure that you can explain what your change does without the help
of an AI tool.

## FAQ

> I want to contribute. Where do I start?

All contributions are welcome, from a typo fix to a new feature. You can also
vote or comment on issues, or help answer questions.

> I need help. Where do I ask?

Open a [Discussion] on GitHub.

[avfs]: https://github.com/avfs/avfs
[conventional commits]: https://www.conventionalcommits.org
[discussion]: https://github.com/osapi-io/gohai/discussions
[go]: https://go.dev
[golangci-lint]: https://golangci-lint.run
[just]: https://just.systems
[mdformat]: https://pypi.org/project/mdformat/
[mise]: https://mise.jdx.dev
[otel-semconv]: https://opentelemetry.io/docs/specs/semconv/resource/
[uv]: https://docs.astral.sh/uv/
