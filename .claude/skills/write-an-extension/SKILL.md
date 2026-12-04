---
name: write-an-extension
description: Write a gohai extension, a collector of a fact that only one program needs, outside gohai. Covers the typed constructor collector.New, the <vendor>.<name> name, the sources of the host, tests on a fake host with sourcetest, reading the fact typed with From, also after JSON, and the schema of the extension with validate.ExtensionSchema, validate.WithExtensionSchemas and the schema file that gohai validate --extension-schemas reads. Use when asked to add a fact to a program that uses gohai, to write a collector outside gohai, to give a program its own facts, to ship a collector with no source in gohai, or when gohai.New refuses an extension or its facts fail their schema.
license: MIT
metadata:
  author: osapi-io
  source: https://github.com/osapi-io/gohai
---

# Write an extension

An extension is a collector that a program outside gohai owns. gohai runs it
next to the built-ins, gives it the same sources, and puts its fact in the JSON
under its name. A caller reads the fact typed. No caller reads it by a string.

Decide first: a fact that each host has is a built-in collector in gohai, not an
extension. `docs/adding-a-collector.md` has those steps. An extension is for a
fact that only the program needs.

[docs/extensions.md](../../../docs/extensions.md) is the reference.
[examples/extension](../../../examples/extension/main.go) is a complete program.
Read both before you start.

## 1. Write the fact type and the extension

- Make `T`, a struct with JSON tags, the fact. Each field has a tag. `From`
  gives the fact after a JSON round trip, also in the program that collected
  it. Thus do not use `json:"-"`, and do not rely on the monotonic reading of a
  `time.Time`.
- Write the read: `func(ctx, src source.Sources, prior collector.PriorResults)
  (*T, error)`. It returns a `*T`, `nil` for a host that does not have the fact,
  or an error for a failure only.
- Make the extension in a `New()`:
  `collector.New("<vendor>.<name>", collector.Category<X>, read, opts...)`. Give
  `collector.OptIn()` for a read that is slow, needs privilege or returns a lot,
  and `collector.DependsOn(...)` for the built-ins that it reads.

The name is lower case, with one dot: the vendor, then the name, such as
`acme.raid`. `gohai.New` refuses a name of another form, a category that is not
a `collector.Category` constant, a dependency that is not registered, a
dependency on the extension itself, a dependency cycle and a nil read. Do not keep the name in a constant that callers use. A
caller gets the name from the extension: `raid.Name()`.

One name has one `T`. `From` decodes as `encoding/json` does, so an extension
with a different `T` over the same name reads zero values with no error.
`gohai.New` refuses two extensions with one name.

## 2. Read the host only through the sources

Read each file through `src.FS`, run each command through `src.Exec`, and read
the clock through `src.Now`. Never use `os` or `os/exec`: a test then cannot
give a fake host.

To read a built-in fact, name the built-in with `collector.DependsOn` and read
it with `collector.GetDep[*<pkg>.Info](prior, "<name>")`.

## 3. Test it on a fake host

Test through `gohai.New`, as a caller does, in a testify suite with table rows
and a `validateFunc`:

- `gohai.WithSources(source.Sources{FS: sourcetest.FS(t, files)})`, with the
  files of the host. For commands, give `Exec` the runner of a
  `sourcetest.Commands`. Do not write a fake by hand.
- `gohai.WithExtension(ext)` and `gohai.WithCollectors(ext.Name())`.
- Read the fact with `ext.From(facts)`. Also read it after a round trip:
  `facts.JSON()`, then `json.Unmarshal` into a `gohai.Facts`, then `From`.
- Give a row for each status in `facts.Status[ext.Name()]`: `ok`, `absent` (the
  host does not have the fact) and `failed` (with `facts.Errors`).

## 4. Check the schema

- Write the schema of the extension as a file, for the gohai CLI:
  `validate.WriteExtensionSchema(fs, dir, ext)`, from `go generate`. Then
  `gohai validate --file facts.json --extension-schemas <dir>` checks the fact.
  With the flag, an extension fact with no schema file fails.
- In the program or its test, check the JSON of the facts with
  `validate.JSON(b, validate.WithExtensionSchemas(schemas))`, with the schema of
  `validate.ExtensionSchema(ext)`. Expect no error.

Do not copy what these functions return into a page or a skill. Read it.
