---
name: write-an-extension
description: Write a gohai extension, a collector of a fact that only one program needs, outside gohai. Covers the typed contract (embed gohai.Extension[T]), the <vendor>.<name> name, the sources of the host, tests on a fake host, reading the fact typed with From, also after JSON, and a gohai binary of the program's own with cli.Run and cli.WithExtension. Use when asked to add a fact to a program that uses gohai, to write a collector outside gohai, to give osapi or another program its own facts, to build a gohai binary with extra collectors, or when an extension fails gohai collector validate or gohai validate.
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
- Make a struct that embeds `gohai.Extension[T]`, and a `New()` that sets it
  with `gohai.NewExtension[T]("<vendor>.<name>")`.
- Write `Category` and `Collect`. `Collect` returns a `*T`, `nil` for a host
  that does not have the fact, or an error for a failure only.
- Write `DefaultEnabled` or `Dependencies` only to change the defaults: `true`,
  and none.

The name is lower case, with one dot: the vendor, then the name, such as
`acme.raid`. `gohai collector validate` refuses a name of another form.

Do not write `Name`: `From` reads by the name of `Extension`, and `gohai.New`
refuses a `Name` that is not that name. Do not keep the name in a constant that
callers use. A caller gets the name from the extension: `raid.Name()`.

## 2. Read the host only through the sources

Give the struct a field named `FS` (`avfs.VFS`), `Exec` (`source.Runner`), `Now`,
`Resolver`, `HTTP` or `Family`, and gohai sets it. Read each file through `FS`
and run each command through `Exec`. Never use `os` or `os/exec`: a test then
cannot give a fake host, and `gohai collector get` cannot show what the
extension reads.

To read a built-in fact, name the built-in in `Dependencies` and read it with
`collector.GetDep[*<pkg>.Info](prior, "<name>")`.

## 3. Test it on a fake host

Test through `gohai.New`, as a caller does, with table rows and a
`validateFunc`:

- `gohai.WithSources(source.Sources{FS: memfs.New(), Exec: runner})`, with the
  files in the `memfs` and `runner` the `mockgen` mock of `source.Runner` from
  `pkg/gohai/source/mocks`. Do not write a fake runner by hand.
- `gohai.WithExtension(ext)` and `gohai.WithEnabled(ext.Name())`.
- Read the fact with `ext.From(facts)`. Also read it after a round trip:
  `facts.JSON()`, then `json.Unmarshal` into a `gohai.Facts`, then `From`.
- Give a row for each status in `facts.Status[ext.Name()]`: `ok`, `absent` (the
  host does not have the fact) and `failed` (with `facts.Errors`).

## 4. Put it in a gohai binary

When the program ships a gohai binary, give it each extension:

```go
os.Exit(cli.Run(os.Args, cli.WithExtension(raid.New())))
```

A program that mounts only the collector command gives the same option to
`cli.NewCollectorCommand`.

## 5. Check it with the binary

Build the binary. Then run these commands, and read what they print. Do not
copy their output into a page or a skill:

- `collector get --name <vendor>.<name>`: the fields of `T`, and what the
  extension reads on each platform. A read that is not there is a read that
  does not go through the sources.
- `collector validate`: the rules of the built-ins, for the extension too. It
  exits 1 and prints the fix of each problem.
- `collect --no-defaults --collector.<vendor>.<name> | <binary> validate`: the
  fact against the schema of `T`.
- `schema`: the schema, with the schema of `T` under the name.
