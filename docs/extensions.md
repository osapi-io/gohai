# Writing an extension

An extension is a collector that a program outside gohai writes and registers.
gohai runs it next to the built-in collectors. Use an extension for a fact that
only your program needs. A fact that each host has goes into gohai as a built-in
collector: [adding-a-collector.md](adding-a-collector.md) has the steps for
that.

An extension is Go code that you compile in. There are two ways to compile it
in:

- **In your own program.** Your program imports the module of the extension and
  calls `gohai.New`.
- **In a gohai binary.** `gohai xbuild` builds the gohai CLI with the extension.
  [Build a gohai binary with it](#build-a-gohai-binary-with-it) has the steps.

osapi does not use extensions yet. You cannot add an extension to the facts of
an osapi agent without a change to osapi. osapi-io/osapi#1930 tracks it.

[`examples/extension`](../examples/extension/main.go) is a complete program. Its
`motd` package is the extension, with a test on a fake host. The `init` of the
package registers the extension. Its `main.go` runs the extension, reads the
fact, and checks the facts against the schema of the extension.

## Start an extension

`gohai extension create` writes an extension module, with what an agent needs to
work on it:

```bash
gohai extension create --name acme.raid --module github.com/acme/gohai-raid
cd acme-raid && go test ./...
```

The test passes with no change. The extension reads a file and gives its lines
as the fact. Change its read and its fact to yours.

`TestCollect` in the test file tests the fact of the skeleton: the lines of a
file. When you change the read and the fact, `TestCollect` fails or does not
compile. Write its cases again for your fact: the files of each fake host, and
the fact that you expect. `TestRules` needs no change.

The last part of the name is the Go package, such as `raid` for `acme.raid`.
create refuses a name whose package Go cannot build or import: a keyword such as
`acme.func`, a name that Go declares such as `acme.string`, `acme.main` and
`acme.init`. It also refuses a name that the code of the skeleton already has,
such as `acme.context` or `acme.info`. The error gives a name to use in its
place.

gohai is a tool of the module: `go.mod` has a `tool` directive for it. Thus
`go tool gohai` runs the gohai that the module requires, and the rules, the
skills and `xbuild` agree with `go.mod`. Use `go tool gohai` in the module, not
a `gohai` on PATH, which can be a different version. To upgrade gohai, change
its version in `go.mod`.

The tool has a cost: `go.mod` also lists the modules that the gohai command
needs, as indirect requires, such as `github.com/leaanthony/gosod` and
`golang.org/x/tools`. The code of the extension does not import them, and the
binary that a program builds with the extension does not link them. They are in
`go.sum`, and Dependabot updates them with gohai.

create writes three kinds of file, and prints which each one is. Then it prints
the steps to run next. With `--json`, it prints the name, the directory, each
file and the steps as one object.

| Owner   | Files                                                                                       | What create does                                   |
| ------- | ------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| author  | `go.mod`, the extension and its test                                                        | Writes them. Refuses when one of them is there.    |
| seeded  | `README.md`, `AGENTS.md`, `.golangci.yml`, `.gitignore`, a CI workflow, a Dependabot config | Writes each one that is not there. Keeps the rest. |
| managed | the skills, and the gohai section of `AGENTS.md` and `CLAUDE.md`                            | `go tool gohai skill install` writes them.         |

Thus create also works in a repository that has a `README.md` or an `AGENTS.md`,
and keeps them. create runs `go mod tidy` and `go tool gohai skill install` in
the module, so the go command must be on PATH. When one of them fails, create
says that the files are written, and names each command to run in the module.

The module of the extension requires gohai. Thus it needs the Go version of the
`go` directive of gohai, or a later version. This command prints that version.
Give the version of gohai that you use in place of `latest`:

```bash
go list -m -f '{{.GoVersion}}' github.com/osapi-io/gohai@latest
```

An older go command downloads the latest patch release of that Go version and
uses it. It prints `requires go >= <version>; switching to go<release>`. When
`GOTOOLCHAIN` is `local`, it stops with an error.

The gohai section of `AGENTS.md` names the commands and the skills, and copies
no rule. `CLAUDE.md` gets a section that imports `AGENTS.md`, unless it already
imports it: any line that is only `@AGENTS.md` counts, and install then leaves
`CLAUDE.md` as it is. After you change the version of gohai in `go.mod`, run
`go tool gohai skill install --tool claude --tool codex` again. The CI workflow
runs it with `--check`, which changes no file and fails when a managed file does
not agree with the gohai of `go.mod`.

The files come from `internal/skeleton/template/` in gohai. Each `.tmpl` file is
a Go `text/template` that [gosod](https://github.com/leaanthony/gosod) renders
with the name, the module and the package of the extension.

`go tool gohai extension spec get` prints each part of an extension, what it
does and when to use it, as
[The parts of an extension](reference/spec-extension.md) does.
`go tool gohai skill get --name write-an-extension` prints the skill that
teaches an agent the steps.

## Write the extension

`collector.New` makes an extension. Give it the name, the category and the
function that reads the fact. `T`, the type of the fact, comes from the
function:

```go
type Info struct {
	Disks int `json:"disks" doc:"The number of disks in the array."`
}

func New() *collector.Of[Info] {
	return collector.New("acme.raid", collector.CategoryHardware, collect,
		collector.Unprivileged())
}

func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.FactReader,
) (*Info, error) {
	b, err := src.FS.ReadFile("/proc/mdstat")
	if collector.Absent(err) {
		return nil, nil
	}
	// ...
}
```

The function returns a `*T`, `nil` when the host does not have the fact, or an
error. The compiler refuses a function that returns another type.

Each exported field of `T` has its JSON name in a `json` tag and its doc in a
`doc` tag. `gohai extension get` gives the name, the Go type and the doc of each
field, for a program that shows the fields. The doc is a tag and not a comment,
because the binary has no comments.

The name is `<vendor>.<name>` in lower case, such as `acme.raid`. The name has
one dot. The part before the dot names your organization. Thus no extension name
can match a built-in name, now or later. `collector.IsExtensionName` checks the
form. The category is one of the `collector.Category` constants.

An extension runs with the default set and depends on no collector. Two options
change that:

| Option                         | What it does                                                         |
| ------------------------------ | -------------------------------------------------------------------- |
| `collector.OptIn()`            | Runs the extension only when a caller names it, not with the default |
| `collector.DependsOn(dmi.Key)` | Runs the collectors of the keys first                                |

A dependency is a key, not a name, so the compiler checks it. The collect
function reads the fact of a dependency from `prior` with the same key. Each
built-in collector exports its key as `Key`, a `*collector.Of` of its `Info`, so
`dmi.Key.From(prior)` gives a `*dmi.Info`, and the compiler checks the type. It
is `nil` when the dependency gave no fact, such as `dmi` on macOS:

```go
d, err := dmi.Key.From(prior)
if err != nil {
	return nil, err
}
if d != nil && d.Product != nil {
	info.Vendor = d.Product.VendorName
}
```

An extension also says what it reads that only root can read. Give one of these
options. `gohai extension validate` refuses an extension that gives neither:

| Option                                         | What it says                                                                                                                                                                                                                  |
| ---------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `collector.Unprivileged()`                     | It reads nothing that only root can read                                                                                                                                                                                      |
| `collector.Privileged(needs, without, status)` | `needs` is what it reads that only root can read, `without` is what the fact of a run that is not root lacks, and `status` is the status of that run: `collector.StatusOK`, `StatusPartial`, `StatusFailed` or `StatusAbsent` |

A program such as the agent of osapi runs gohai as a user that is not root. It
reads this to tell which facts that run cannot have. To find what an extension
lacks, run it as a user that is not root, and compare the fact with a run as
root. `gohai extension get` prints what the extension says.

`gohai extension get` also lists what the extension reads. It runs the extension
on an empty host of each platform, and logs each file and each command. A read
that the extension makes only on a host with content is not in that log, such as
`mdadm --detail` for each array that `/proc/mdstat` lists. A program that makes
a SELinux or an AppArmor policy from the list, such as the agent of osapi,
refuses a read that the list does not show. Give these reads, and the network,
with two more options:

```go
func New() *collector.Of[Info] {
	return collector.New("acme.raid", collector.CategoryHardware, collect,
		collector.Unprivileged(),
		collector.ContentReads(func(platform string) collector.Reads {
			if platform == family.Darwin {
				return collector.Reads{}
			}

			return collector.Reads{
				Files:    []string{"/sys/block"},
				Commands: []string{"mdadm --detail <device>"},
			}
		}),
	)
}
```

| Option                                                          | What it says                                                                                                                                                                                                                                                               |
| --------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `collector.ContentReads(func(platform string) collector.Reads)` | The files and the commands that the extension reads only on a host with content, for each platform: `debian`, `rhel` or `darwin`. A file is a path or the directory that holds the paths. A file that starts with `~/` is in the home of each user, and a socket is a file |
| `collector.Network(what)`                                       | What the extension reads over the network through `src.HTTP`, such as `"the API of the RAID controller, over HTTPS"`                                                                                                                                                       |

`gohai extension get` adds the declared reads to the reads of each platform, and
prints the network. `gohai extension validate` checks the declared reads, by the
`reads` rule of [The parts of an extension](reference/spec-extension.md).

## Read the host through the sources

The function gets the host as `src`, a `source.Sources`. Read each file through
`src.FS`, run each command through `src.Exec`, and read the clock through
`src.Now`. `src` also has the family of the host, a resolver and an HTTP
transport. The sources are those of `gohai.WithSources`, or of the real host
without it. A zero field of `gohai.WithSources` is the real host's.

Commands that run through `src.Exec` get the same timeout, the same `LC_ALL=C`
and the same limit on output as the built-ins.

## Test it on a fake host

`pkg/gohai/sourcetest` is the fake host of the gohai tests. Use it for an
extension too. `sourcetest.FS` gives a file system with the files that you give.
`sourcetest.Host` gives the sources of a real host from the files that
`scripts/fixtures/capture.sh` wrote. Give the fake host to `gohai.WithSources`,
and run the extension through `gohai.New`, as a caller does. `motd_test.go` in
the example does this. To test the function alone, give the fake host to
`Collect` of the extension, such as `Raid.Collect(ctx, src, nil)`, which gives
the `*Info`.

Check the extension against its rules in the same test, with
`extensiontest.Check`. It fails the test with one error for each rule that the
extension breaks, with the fix:

```go
func TestRules(t *testing.T) {
	extensiontest.Check(t, raid.Raid)
}
```

The rules are those of `gohai extension validate`. Thus `go test` finds a broken
rule before you build a gohai binary.

`Check` also reads the code with `extensiontest.SourceProblems`: the package of
the test, and each package of the same module that the package or its tests
import. `go test` runs a test in the directory of its package, so a test in a
package of its own checks the extension that it imports. `go list` picks the
files, so a file that a build constraint leaves out, such as a `tools/main.go`
with `//go:build ignore`, is not read. A package `main`, a test file and
generated code are not read either.

The code that is not a test must not call `panic` or a helper that panics, such
as `regexp.MustCompile`. It must read the host only through `src`.
`gohai extension spec get` lists the functions that read the host, such as a
file read of `os`, `os/exec`, a client of `net/http`, a lookup of `net`, and
`time.Now`. The check resolves each name with `go/types`, so a parameter called
`time` is not a problem, and a dot import of `os` is. Each problem has its file
and line, and its fix. These rules come from gohai, not from the lint config of
the module, so a module that changes its `.golangci.yml` still keeps them.

## Register it and read the fact

Register the extension in the `init` of its package, with `gohai.Register`:

```go
var Raid = collector.New("acme.raid", collector.CategoryHardware, collect,
	collector.Unprivileged())

func init() {
	gohai.Register(Raid)
}
```

Then each `gohai.New` in a binary that imports the package has the extension. A
gohai binary that `gohai xbuild` built has it too, with no other code. Read the
fact with the extension:

```go
g, err := gohai.New(gohai.WithDefaults())
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}

info, err := acmeraid.Raid.From(facts)
if err != nil {
    log.Fatal(err)
}
```

`gohai.Register` is the one global state of gohai, as `sql.Register` is the one
of `database/sql`. An import that registers is how a binary gets a module that
no code names. `Register` runs in `init`, so it returns no error, and gohai code
does not panic. `gohai.New` returns the error and names `gohai.Register` as its
cause: for a nil extension, and for two registered extensions with one name,
such as two modules that use one name. The binary cannot run with both.
`gohai.New` also checks the rest of each registered extension.
`gohai.Extensions` gives the registered extensions.

To add an extension to one `Gohai` only, give it to `gohai.WithExtension`, and
do not register it. A registered extension that you also give to
`gohai.WithExtension` is added one time.

`From` gives the fact as a `*Info`. It gives `nil` and no error when the run has
no fact, and an error when the fact does not decode as an `Info`. `From` reads
by the key of the extension. Thus the extension that you registered and a
different one with the same name and the same `T` give the same fact. No caller
reads the fact by a string.

The facts of a run keep the fact of an extension as JSON. Thus `From` gives a
copy of the value that the collect function returned, after a JSON round trip.
This is also true in the program that ran the collector. Three things do not
come back as they were:

- A field with the tag `json:"-"` comes back empty.
- A `time.Time` loses its monotonic clock reading.
- A type whose `MarshalJSON` and `UnmarshalJSON` do not reverse each other comes
  back different.

Give the fact a type that JSON keeps, as the built-ins do.

`gohai.New` returns an error for a nil extension, for a name that is not
`<vendor>.<name>`, for a category that is not a `collector.Category` constant,
and for a name that is already registered. It also returns an error for a
dependency that is not registered, for an extension that depends on itself, and
for a dependency cycle. It returns an error for a nil collect function too. Thus
`Collect` does not find these errors later. To select an extension, give its
name, as for a built-in: `gohai.WithEnabled(raid.Name())`. Its status is in
`Facts.Status`, and an error is in `Facts.Errors`. A fact that does not encode
as JSON is an error of the extension, with the status `failed`.

## The fact in JSON

The JSON of `Facts` has the fact of an extension under its name, next to the
built-ins:

```json
{
  "platform": { "name": "ubuntu" },
  "acme.raid": { "disks": 2 },
  "collect_time": "2026-04-11T12:00:00Z",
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
}
```

`_gohai` lists each extension of the gohai that collected the facts, as
`gohai extension list` does, also an extension that gave no fact. A reader of
stored facts reads from it which `acme.raid.schema.json` the fact needs: the one
of `github.com/acme/gohai-raid` at `v1.2.0`.

`From` also reads facts that come back from JSON. It decodes the value into `T`,
as `encoding/json` does. A field that `T` does not have is ignored, and a field
of `T` that the JSON does not have stays zero. Thus `From` does not find an
extension with a different `T` over the same name: it reads that fact with no
error, and gives zero values. The guard is the name. `gohai.New` refuses two
extensions with one name, so a run has one `T` for each name. Read a fact with
the extension that collected it, or with one that has the same `T`.

When you decode a second document into the same `Facts`, it has only the
extension facts of the second document.

A program that has the extensions of `gohai.Extensions`, and not their types,
such as a program that shows the facts of each extension that a build has, reads
each fact typed with `Decode`. Each `collector.Extension` has it. It decodes the
JSON of the fact with the same code as `From`, and gives the `*T` in an `any`:

```go
for _, e := range gohai.Extensions() {
	v, err := e.Decode(raw[e.Name()]) // the *T of e, such as *acmeraid.Info
	if err != nil {
		return err
	}
	// ...
}
```

The schema that the `validate` package embeds, and that `gohai validate` uses,
has no extensions. It accepts each value under a key of the form
`<vendor>.<name>`. Thus the facts of a program with extensions pass
`gohai validate` with no extra step. To check the fact of an extension, give its
schema, as the next section tells.

## Check the extension

A gohai binary that has the extension describes and checks it, as it does the
built-in collectors. Build the binary with `gohai xbuild`, then run the commands
of [`gohai extension`](reference/gohai_extension.md) with it: `list`, `get`,
`spec get` and `validate`. Each command takes `--json`.
[The parts of an extension](reference/spec-extension.md) has each part and each
rule that `validate` checks, as the binary prints them.

`gohai version` lists the same extensions, after the build of the binary, and
`gohai version --json` has them as `extensions`. A module of a directory, such
as a `--with <package>=<dir>`, has the version `(devel)`.

`extensiontest.Problems` does the same checks in Go, and `extensiontest.Rules`
gives the rules. The rules are the checks of `gohai.New`, and four more. The
extension gives `collector.Unprivileged` or `collector.Privileged`. Each read of
`collector.ContentReads` is a path or a command that a policy can allow. The
fact is a struct that has a JSON Schema, and each exported field, also in an
embedded or a nested struct, has a json tag that is not `json:"-"`, because
`From` gives the fact after a JSON round trip. Each field that
`gohai extension get` lists has a `doc` tag.

A binary that has the extension also checks its fact with `gohai validate`. It
validates each extension fact against the schema of the extension of the binary,
with no `--schema`.

`gohai collect` collects the fact of the extension. The binary has a
`--collector.<name>` flag for each extension, as for each built-in collector.
The flag also runs an extension that gives `collector.OptIn()`:

```bash
gohai collect --collector.acme.raid --pretty
```

Add `--no-defaults` to skip the default set of collectors.

## Give the schema of an extension as data

A gohai binary that does not have the extension compiled in can check its fact
only from a schema file. The program writes the file, and the CLI reads it:

| Function                                       | What it does                                                    |
| ---------------------------------------------- | --------------------------------------------------------------- |
| `validate.ExtensionSchema(raid)`               | Gives the JSON Schema of `T`                                    |
| `validate.WriteExtensionSchema(fs, dir, raid)` | Writes that schema to `<dir>/acme.raid.schema.json`             |
| `validate.LoadExtensionSchemas(fs, paths...)`  | Reads schema files, or each `*.schema.json` file of a directory |
| `validate.WithExtensionSchemas(schemas)`       | Makes `validate.JSON` check each extension fact                 |

The name of the file is the name of the extension, then `.schema.json`. Generate
the file with `go generate`, so that it changes when `T` changes.

Give the files to the CLI with `--schema`. The flag takes a file or a directory,
and you can give it more than one time:

```bash
gohai validate --file facts.json --schema ./schemas/
```

With the flag, or with `WithExtensionSchemas`, the check is strict:

- Each extension fact must agree with the schema that has its name.
- An extension fact that has no schema is an error,
  `validate.ErrNoExtensionSchema`. The error names the file that the fact needs,
  and the module and the module version that `_gohai` lists:

```text
acme.raid: no extension schema: acme.raid.schema.json of github.com/acme/gohai-raid v1.2.0
```

Without the flag, in a binary that has no extension, an extension fact passes
with each value. A file of the flag replaces the schema of the extension of its
name in the binary.

## Build a gohai binary with it

Go cannot load a module into a binary that runs. Thus `gohai xbuild` builds a
new gohai binary with the extensions compiled in, as `xcaddy` does for Caddy. It
needs the `go` command on `PATH`, at the version that
[Start an extension](#start-an-extension) tells:

```bash
gohai xbuild --with github.com/acme/gohai-raid@v1.2.0 -o ./gohai
```

Give `--with` for each package whose `init` registers an extension:

| `--with`              | What the binary builds from                      |
| --------------------- | ------------------------------------------------ |
| `<package>`           | The latest version of the module of the package  |
| `<package>@<version>` | That version of the module                       |
| `<package>=<dir>`     | The module in `dir`, such as one that you change |

`xbuild` writes a `main.go` that runs gohai, an `extensions.go` that imports
each package, and a `go.mod`. Then it runs `go mod tidy` and `go build`. The
binary has each extension in `gohai collect`, `gohai validate` and
`gohai extension`. `--dir <dir>` writes the source in `dir` and keeps it, so
that you can read why a build failed. `-o` replaces a file that is there.

A `replace` directive in the `go.mod` of an extension does nothing in `xbuild`.
Go reads `replace` only in the main module, and the main module is the one that
`xbuild` writes. Give the module that the replace points to as its own `--with`,
such as `--with github.com/osapi-io/gohai=<dir>`.

The binary builds from the version of the gohai that runs `xbuild`. `go get`
cannot fetch the version of a development or snapshot build of gohai, such as a
`go build` of a checkout, whose version is a commit that may not be pushed. For
that build, give `--with github.com/osapi-io/gohai=<dir>` for the checkout, or
`--with github.com/osapi-io/gohai@<version>` for a release. `extension create`
takes `--gohai-path` or `--gohai-version` in the same way.
