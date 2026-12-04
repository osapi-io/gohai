---
name: write-an-extension
description: Write a gohai extension, a collector of a fact that only one program needs, in a Go module outside gohai, test it on a fake host, and build gohai with it. Use when asked to add a fact to a program that uses gohai, to write a collector outside gohai, to start an extension module, to build gohai with an extension, or when gohai.New, gohai extension validate or gohai validate refuses an extension.
license: MIT
metadata:
  author: osapi-io
  source: https://github.com/osapi-io/gohai
---

# Write an extension

An extension is a collector in a Go module outside gohai. The `init` of its
package registers it with `gohai.Register`. A program that imports the module
has the extension, and `gohai xbuild` builds a gohai binary that has it.

Decide first. A fact that each host has goes into gohai as a built-in collector,
not an extension. An extension is for a fact that only one program needs.

The gohai binary has the parts and the rules of an extension. Read them from the
binary, with `--json`. Do not copy them into a page or a skill: a copy is not
correct after the next release.

| Command                                    | What it gives                                                  |
| ------------------------------------------ | -------------------------------------------------------------- |
| `gohai extension spec get --json`          | Each part of an extension, what it does and when to use it     |
| `gohai extension validate --help`          | Each rule of an extension, with its fix                        |
| `gohai extension init --help`              | The skeleton that init writes, and its flags                   |
| `gohai xbuild --help`                      | How to build a gohai binary with the extension                 |
| `gohai collector list --json`              | The built-in collectors, which an extension can depend on      |
| `gohai collector get --name <name> --json` | The fields of a built-in, which an extension reads with GetDep |

## 1. Start the module

```bash
gohai extension init <vendor>.<name> --module <module path>
cd <vendor>-<name> && go mod tidy && go test ./...
```

The name is your organization, a dot, and the fact, such as `acme.raid`. The
skeleton builds, and its test passes. Its `README.md` has the next commands.

## 2. Write the read and the fact

Change the read and the fact type of the skeleton to yours. Read each part that
you use in `gohai extension spec get --json` first.

- Read the host only through the sources that the read gets: each file through
  `src.FS`, each command through `src.Exec`, the clock through `src.Now`. Never
  use `os` or `os/exec`. A test cannot give a fake host to a read that does.
- Return `nil` and no error for a host that does not have the fact. Return an
  error only for a failure.
- To read a built-in fact, name the built-in in `collector.DependsOn`, and read
  its fact with `collector.GetDep`. `gohai collector get --name <name> --json`
  gives its fields.

## 3. Test it on a fake host

Change the test of the skeleton to your fact. Give a row for a host that has the
fact, a host that does not, and a read that fails. Give the fake host through
`sourcetest`, as the skeleton does. Keep its `TestRules`: it calls
`extensiontest.Check`, which fails with the fix of each rule that the extension
breaks. Then run:

```bash
go test ./...
```

## 4. Build gohai with it, and check it

```bash
gohai xbuild --with <module path>=. -o ./gohai
./gohai extension validate --json
./gohai collect --no-defaults --collector.<vendor>.<name> --pretty | ./gohai validate
```

`extension validate` gives each problem with its fix, and exits 1. Fix each
problem, build again, and run it again until it exits 0. `gohai validate` checks
the fact against the schema of the extension.

## 5. Read the fact in a program

A program imports the package of the extension, and reads the fact with the
extension, typed, with no string key:

```go
info, err := raid.Raid.From(facts)
```

`gohai extension spec get --json` tells what `From` gives back after a JSON
round trip.
