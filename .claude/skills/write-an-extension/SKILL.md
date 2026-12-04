---
name: write-an-extension
description: Write a gohai extension, a collector of a fact that only one program needs, outside gohai. Covers the typed contract (embed collector.Of[T]), the <vendor>.<name> name, the sources of the host, tests on a fake host with sourcetest, reading the fact typed with From, also after JSON, and the checks of the spec and the schema with gohai.Collectors, spec.Problems, gohai.Schema and validate.JSONWith, and the schema file that gohai validate --extension-schemas reads. Use when asked to add a fact to a program that uses gohai, to write a collector outside gohai, to give a program its own facts, to ship a collector with no source in gohai, or when an extension fails spec.Problems or its schema.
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

## 1. Write the fact type and the collector

- Make `T`, a struct with JSON tags, the fact. Each field has a tag.
- Make a struct that embeds `collector.Of[T]`, and a `New()` that sets it with
  `collector.NewOf[T]("<vendor>.<name>")`.
- Write `Category` and `Collect`. `Collect` returns a `*T`, `nil` for a host
  that does not have the fact, or an error for a failure only.
- Write `DefaultEnabled` or `Dependencies` only to change the defaults: `true`,
  and none.

The name is lower case, with one dot: the vendor, then the name, such as
`acme.raid`. `spec.Problems` and `gohai.New` refuse a name of another form.

Do not write `Name`: `From` reads by the key of `Of`, and `gohai.New` refuses a
`Name` that is not that name. Do not keep the name in a constant that callers
use. A caller gets the name from the extension: `raid.Name()`.

## 2. Read the host only through the sources

Give the struct a field named `FS` (`avfs.VFS`), `Exec` (`source.Runner`),
`Now`, `Resolver`, `HTTP` or `Family`, and gohai sets it. Read each file through
`FS` and run each command through `Exec`. Never use `os` or `os/exec`: a test
then cannot give a fake host, and `gohai.Collectors` cannot show what the
extension reads.

To read a built-in fact, name the built-in in `Dependencies` and read it with
`collector.GetDep[*<pkg>.Info](prior, "<name>")`.

## 3. Test it on a fake host

Test through `gohai.New`, as a caller does, in a testify suite with table rows
and a `validateFunc`:

- `gohai.WithSources(source.Sources{FS: sourcetest.FS(t, files)})`, with the
  files of the host. For commands, give `Exec` the `mockgen` mock of
  `source.Runner` from `pkg/gohai/source/mocks`. Do not write a fake by hand.
- `gohai.WithExtension(ext)` and `gohai.WithCollectors(ext.Name())`.
- Read the fact with `ext.From(facts)`. Also read it after a round trip:
  `facts.JSON()`, then `json.Unmarshal` into a `gohai.Facts`, then `From`.
- Give a row for each status in `facts.Status[ext.Name()]`: `ok`, `absent` (the
  host does not have the fact) and `failed` (with `facts.Errors`).

## 4. Check the spec and the schema

Add a test, or a step of the program, that runs the checks that the gohai CLI
runs for the built-ins:

- `specs, err := gohai.Collectors(gohai.WithExtension(ext))`, then
  `spec.Problems(specs)`. Each problem has its rule and its fix. Expect none.
- The spec of the extension is the last one. Its `Reads` show what it reads on
  each platform. A read that is not there is a read that does not go through
  the sources.
- `schema, err := gohai.Schema(gohai.WithExtension(ext))`, then
  `validate.JSONWith(schema, b)` on the JSON of the facts. Expect no error.
- Write the schema of the extension as a file, for the gohai CLI:
  `validate.WriteExtensionSchema(fs, dir, ext)`, from `go generate`. Then
  `gohai validate --file facts.json --extension-schemas <dir>` checks the fact.
  With the flag, an extension fact with no schema file fails.

Do not copy what these functions return into a page or a skill. Read it.
