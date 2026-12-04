# Writing an extension

An extension is a collector that a program outside gohai writes and registers.
gohai runs it next to the built-in collectors. Use an extension for a fact that
only your program needs. A fact that each host has goes into gohai as a built-in
collector: [adding-a-collector.md](adding-a-collector.md) has the steps for
that.

[`examples/extension`](../examples/extension/main.go) is a complete program. Its
`motd` package is the extension, with a test on a fake host. Its `main.go` runs
the extension, reads the fact, and checks the facts against the schema of the
extension.

## Write the extension

`collector.New` makes an extension. Give it the name, the category and the
function that reads the fact. `T`, the type of the fact, comes from the
function:

```go
type Info struct {
	Disks int `json:"disks"`
}

func New() *collector.Of[Info] {
	return collector.New("acme.raid", collector.CategoryHardware, collect)
}

func collect(
	ctx context.Context,
	src source.Sources,
	prior collector.PriorResults,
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

The name is `<vendor>.<name>` in lower case, such as `acme.raid`. The name has
one dot. The part before the dot names your organization. Thus no extension name
can match a built-in name, now or later. `collector.IsExtensionName` checks the
form. The category is one of the `collector.Category` constants.

An extension runs with the default set and depends on no collector. Two options
change that:

| Option                       | What it does                                                         |
| ---------------------------- | -------------------------------------------------------------------- |
| `collector.OptIn()`          | Runs the extension only when a caller names it, not with the default |
| `collector.DependsOn("dmi")` | Runs the named collectors first. `collector.GetDep` reads their fact |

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
`NewWith`, and call `Collect` on the result.

## Register it and read the fact

```go
raid := acmeraid.New()
g, err := gohai.New(gohai.WithDefaults(), gohai.WithExtension(raid))
facts, err := g.Collect(ctx)
info, err := raid.From(facts)
```

`From` gives the fact as a `*Info`. It gives `nil` and no error when the run has
no fact, and an error when the fact does not decode as an `Info`. `From` reads
by the key of the extension. Thus the extension that you registered and a new
one from `acmeraid.New()` give the same fact. No caller reads the fact by a
string.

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
  "collect_time": "2026-04-11T12:00:00Z"
}
```

`From` also reads facts that come back from JSON. It decodes the value into `T`,
as `encoding/json` does. A field that `T` does not have is ignored, and a field
of `T` that the JSON does not have stays zero. Thus `From` does not find an
extension with a different `T` over the same name: it reads that fact with no
error, and gives zero values. The guard is the name. `gohai.New` refuses two
extensions with one name, so a run has one `T` for each name. Read a fact with
the extension that collected it, or with one that has the same `T`.

When you decode a second document into the same `Facts`, it has only the
extension facts of the second document.

The schema that the `validate` package embeds, and that `gohai validate` uses,
has no extensions. It accepts each value under a key of the form
`<vendor>.<name>`. Thus the facts of a program with extensions pass
`gohai validate` with no extra step. To check the fact of an extension, give its
schema, as the next section tells.

## Give the schema of an extension as data

The gohai CLI does not import the code of an extension. Thus it can check the
fact of an extension only from a schema file. The program writes the file, and
the CLI reads it:

| Function                                       | What it does                                                    |
| ---------------------------------------------- | --------------------------------------------------------------- |
| `validate.ExtensionSchema(raid)`               | Gives the JSON Schema of `T`                                    |
| `validate.WriteExtensionSchema(fs, dir, raid)` | Writes that schema to `<dir>/acme.raid.schema.json`             |
| `validate.LoadExtensionSchemas(fs, paths...)`  | Reads schema files, or each `*.schema.json` file of a directory |
| `validate.WithExtensionSchemas(schemas)`       | Makes `validate.JSON` check each extension fact                 |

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
