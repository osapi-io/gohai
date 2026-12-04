# Writing an extension

An extension is a collector that a program outside gohai writes and registers.
gohai runs it next to the built-in collectors. Use an extension for a fact that
only your program needs. A fact that each host has goes into gohai as a built-in
collector: [adding-a-collector.md](adding-a-collector.md) has the steps for
that.

[`examples/extension`](../examples/extension/main.go) is a complete program. Its
`motd` package is the extension, with a test on a fake host. Its `main.go` runs
the extension, reads the fact, and checks the extension and the facts.

## Write the collector

An extension is a struct that embeds `collector.Of[T]`. `T` is the type of its
fact. `collector.NewOf[T](name)` gives the name. The struct then needs only two
methods:

| Method     | Returns                                                         |
| ---------- | --------------------------------------------------------------- |
| `Category` | One of the `collector.Category` constants                       |
| `Collect`  | A `*T`, `nil` when the host does not have the fact, or an error |

```go
type Info struct {
	Disks int `json:"disks"`
}

type Collector struct {
	collector.Of[Info]
	FS avfs.VFS
}

func New() *Collector {
	return &Collector{Of: collector.NewOf[Info]("acme.raid")}
}
```

`Of` gives `Name`, `DefaultEnabled` (`true`) and `Dependencies` (none). Write
your own `DefaultEnabled` or `Dependencies` to change them. Do not write `Name`:
`gohai.New` refuses a `Name` that is not the name of `Of`.

The name is `<vendor>.<name>` in lower case, such as `acme.raid`. The name has
one dot. The part before the dot names your organization. Thus no extension name
can match a built-in name, now or later. `collector.IsExtensionName` checks the
form.

When `Collect` gives a value that is not a `*T`, gohai records the status
`failed` and the error `gave a <type>, not the *<T> of its collector.Of`.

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

gohai sets the fields on a copy of the extension. Thus the value that you give
to `gohai.WithExtension` does not change. The sources are those of
`gohai.WithSources`, or of the real host without it.

Commands that run through `Exec` get the same timeout, the same `LC_ALL=C` and
the same limit on output as the built-ins.

An extension can read the fact of a built-in that it names in `Dependencies`.
Use `collector.GetDep` on the `PriorResults` that `Collect` receives.

## Test it on a fake host

`pkg/gohai/sourcetest` is the fake host of the gohai tests. Use it for an
extension too. `sourcetest.FS` gives a file system with the files that you give.
`sourcetest.Host` gives the sources of a real host from the files that
`scripts/fixtures/capture.sh` wrote. Give the fake host to `gohai.WithSources`,
and run the extension through `gohai.New`, as a caller does. `motd_test.go` in
the example does this.

## Register it and read the fact

```go
raid := acmeraid.New()
g, err := gohai.New(gohai.WithDefaults(), gohai.WithExtension(raid))
facts, err := g.Collect(ctx)
info, ok := raid.From(facts)
```

`From` gives the fact as a `*Info`. It gives `false` when the run has no fact.
`From` reads by the key of `Of`. Thus the extension that you registered and a
new one from `acmeraid.New()` give the same fact. No caller reads the fact by a
string.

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

## Check the extension and its facts

The gohai CLI checks the built-ins. A program checks its extensions with the
same functions, with the same option:

| Function                                       | What it does with the extension                                                    |
| ---------------------------------------------- | ---------------------------------------------------------------------------------- |
| `gohai.Collectors(gohai.WithExtension(raid))`  | Gives its spec after the built-ins: its fields, and what it reads on each platform |
| `spec.Problems(specs)`                         | Checks it with the rules of the built-ins, which `gohai collector validate` prints |
| `gohai.Schema(gohai.WithExtension(raid))`      | Gives the JSON Schema of `Facts`, with the schema of `T` under its name            |
| `validate.JSONWith(schema, b)`                 | Checks the facts against that schema, as `gohai validate` does                     |
| `gohai.NewRegistry(gohai.WithExtension(raid))` | Lists it with the built-ins, with its category                                     |

`spec.Problems` checks the name, the category and the dependencies of an
extension. It also checks that `T` is a struct with fields.

The schema that the `validate` package embeds, and that `gohai validate` uses,
has no extensions. It accepts each value under a key of the form
`<vendor>.<name>`. Thus the facts of a program with extensions pass
`gohai validate` with no extra step.

## Give the schema of an extension as data

The gohai CLI does not import the code of an extension. Thus it can check the
fact of an extension only from a schema file. The program writes the file, and
the CLI reads it:

| Function                                       | What it does                                                                    |
| ---------------------------------------------- | ------------------------------------------------------------------------------- |
| `validate.ExtensionSchema(raid)`               | Gives the JSON Schema of `T`, the same schema that `gohai.Schema` puts under it |
| `validate.WriteExtensionSchema(fs, dir, raid)` | Writes that schema to `<dir>/acme.raid.schema.json`                             |
| `validate.LoadExtensionSchemas(fs, paths...)`  | Reads schema files, or each `*.schema.json` file of a directory                 |
| `validate.WithExtensionSchemas(schemas)`       | Makes `validate.JSON` and `validate.JSONWith` check each extension fact         |

The name of the file is the name of the extension, then `.schema.json`. Generate
the file with `go generate`, so that it changes when `T` changes.

Give the files to the CLI with `--extension-schemas`. The flag takes a file or a
directory, and you can give it more than one time:

```bash
gohai validate --file facts.json --extension-schemas ./schemas/
```

With the flag, or with `WithExtensionSchemas`, the check is strict:

- Each extension fact must agree with the schema that has its name.
- An extension fact that has no schema is an error,
  `validate.ErrNoExtensionSchema`.

Without the flag, an extension fact passes with each value.
