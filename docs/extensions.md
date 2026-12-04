# Writing an extension

An extension is a collector that a program outside gohai writes and registers.
gohai runs it next to the built-in collectors. Use an extension for a fact that
only your program needs. A fact that each host has goes into gohai as a built-in
collector: [adding-a-collector.md](adding-a-collector.md) has the steps for
that.

[`examples/extension`](../examples/extension/main.go) is a complete program. Its
`motd` package is the extension, and its `main.go` is a gohai binary that has
the extension.

## Write the collector

An extension is a struct that embeds `gohai.Extension[T]`. `T` is the type of
its fact. `gohai.NewExtension[T](name)` gives the name. The struct then needs
only two methods:

| Method     | Returns                                                         |
| ---------- | --------------------------------------------------------------- |
| `Category` | One of the `collector.Category` constants                       |
| `Collect`  | A `*T`, `nil` when the host does not have the fact, or an error |

```go
type Info struct {
	Disks int `json:"disks"`
}

type Collector struct {
	gohai.Extension[Info]
	FS avfs.VFS
}

func New() *Collector {
	return &Collector{Extension: gohai.NewExtension[Info]("acme.raid")}
}
```

`Extension` gives `Name`, `DefaultEnabled` (`true`) and `Dependencies` (none).
Write your own `DefaultEnabled` or `Dependencies` to change them. Do not write
`Name`: `gohai.New` refuses a `Name` that is not the name of `Extension`.

The name is `<vendor>.<name>` in lower case, such as `acme.raid`. The name has
one dot. The part before the dot names your organization. Thus no extension name
can match a built-in name, now or later.

`gohai.WithExtension` takes only a type that embeds `Extension`. When `Collect`
gives a value that is not a `*T`, gohai records the status `failed` and the
error `gave a <type>, which its Extension does not hold`.

## Read the host through the sources

gohai sets the source fields of an extension, the same as for a built-in. Give
the type a field with one of these names and types, and gohai fills it:

| Field      | Type                |
| ---------- | ------------------- |
| `FS`       | `avfs.VFS`          |
| `Exec`     | `source.Runner`     |
| `Now`      | `func() time.Time`  |
| `Resolver` | `source.Resolver`   |
| `HTTP`     | `http.RoundTripper` |
| `Family`   | `string`            |

Commands that run through `Exec` get the same timeout, the same `LC_ALL=C` and
the same limit on output as the built-ins. A test gives the extension a fake
host with `gohai.WithSources`: a `memfs` file system of avfs for `FS`, and the
`mockgen` mock of `source.Runner` in `pkg/gohai/source/mocks` for `Exec`.

An extension can read the fact of a built-in that it names in `Dependencies`.
Use `collector.GetDep` on the `PriorResults` that `Collect` receives.

## Register it and read the fact

```go
raid := acmeraid.New()
g, err := gohai.New(gohai.WithDefaults(), gohai.WithExtension(raid))
facts, err := g.Collect(ctx)
info, ok := raid.From(facts)
```

`From` gives the fact as a `*Info`. It gives `false` when the run has no fact.
`From` reads by the name of the extension. Thus the extension that you
registered and a new one from `acmeraid.New()` give the same fact.

`gohai.New` returns an error for a name that is not `<vendor>.<name>`, and for a
name that is already registered. To select an extension, give its name, as for a
built-in: `gohai.WithEnabled(raid.Name())`. Its status is in `Facts.Status`, and
an error is in `Facts.Errors`.

## The fact in JSON

The JSON of `Facts` has the fact of an extension under its name, next to the
built-ins:

```json
{
  "platform": { "name": "ubuntu" },
  "acme.raid": { "disks": 2 },
  "collect_time": "2026-04-11T12:00:00Z"
}
```

`From` also reads facts that come back from JSON. It decodes the value into `T`.
It gives `false` when the value is not a `T`.

`gohai.Schema(gohai.WithExtension(raid))` is the JSON Schema of `Facts`, with
the schema of `T` under the name of the extension. gohai makes the schema of `T`
from its fields, as it does for a built-in. `schemas/gohai.schema.json` has no
extensions. It accepts each value under a key of the form `<vendor>.<name>`.

## Build a gohai binary with the extension

`pkg/gohai/cli` is the gohai CLI. Give it your extensions in your own `main`:

```go
func main() {
	os.Exit(cli.Run(os.Args, cli.WithExtension(acmeraid.New())))
}
```

Each command of the binary then has the extension:

| Command                           | What it does with the extension                                                      |
| --------------------------------- | ------------------------------------------------------------------------------------ |
| `collect`                         | Runs it. `--collector.acme.raid`, `--no-collector.acme.raid` and `--category` set it |
| `collector list`, `collector get` | Shows it, with its fields and what it reads on each platform                         |
| `collector validate`              | Checks it with the rules of the built-ins                                            |
| `schema`                          | Prints the schema, with the schema of its fact                                       |
| `validate`                        | Checks its fact against the schema of its type                                       |

`collector validate` checks the name, the category and the dependencies of an
extension. It also checks that `T` is a struct with fields. A program that
mounts only the collector command gives the same option:
`cli.NewCollectorCommand(path, cli.WithExtension(acmeraid.New()))`.
