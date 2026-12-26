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

In the module, run gohai as `go tool gohai`. `go.mod` has gohai as a tool, so
`go tool gohai` is the gohai that the module requires, and what it prints agrees
with the code. The gohai binary has the parts and the rules of an extension.
Read them from the binary, with `--json`. Do not copy them into a page or a
skill: a copy is not correct after the next release.

| Command                                            | What it gives                                                   |
| -------------------------------------------------- | --------------------------------------------------------------- |
| `go tool gohai extension spec get --json`          | Each part of an extension, what it does and when to use it      |
| `go tool gohai extension validate --help`          | Each rule of an extension and of its code, with its fix         |
| `gohai extension create --help`                    | The files that create writes, and who owns each one             |
| `go tool gohai xbuild --help`                      | How to build a gohai binary with the extension                  |
| `go tool gohai collector list --json`              | The built-in collectors, which an extension can depend on       |
| `go tool gohai collector get --name <name> --json` | The fields of a built-in, which an extension reads with its Key |

The last kind of `extension spec get` is what gohai does not support yet, such
as an extension in osapi. When the task needs one of them, stop, and tell the
person what is missing. Do not build around it.

## 1. Start the module

```bash
gohai extension create --name <vendor>.<name> --module <module path>
cd <vendor>-<name> && go test ./...
```

The name is your organization, a dot, and the fact, such as `acme.raid`. The
test passes with no change. create prints each file that it writes, then the
steps to run next. With `--json`, the same is one object. create also works in a
repository with no `go.mod`, and keeps its `README.md` and `AGENTS.md`.

## 2. Write the read and the fact

Change the read and the fact type of the module to yours. First read the
`collector.New`, `collector.DependsOn` and `collector.Unprivileged` parts in
`go tool gohai extension spec get --json`: they say how a read reads the host,
what it returns for a host that does not have the fact, how it depends on a
built-in and reads its fact typed through the `Key` of its package, such as
`collector.DependsOn(platform.Key)` and `platform.Key.From(prior)`, and how it
says what it needs privilege for.

Give each exported field of the fact a `json` tag and a `doc` tag, such as
`json:"disks" doc:"The number of disks in the array."`.
`go tool gohai extension validate --help` has the `doc` rule, which refuses a
field with no doc. Write the doc in the tag, not only in a comment: the binary
has no comments, and `gohai extension get` gives the doc of each field from its
tag.

Then say what the extension reads on a host with content, more than on an empty
host. `gohai extension get` lists the reads of a run on an empty host. A program
that makes a policy from that list, such as the agent of osapi, refuses each
other read. Give the reads that the extension makes only on a host with content
with `collector.ContentReads`, for each platform. For example, an extension that
runs `mdadm --detail` for each array that `/proc/mdstat` lists gives:

```go
collector.ContentReads(func(platform string) collector.Reads {
    if platform == family.Darwin {
        return collector.Reads{}
    }

    return collector.Reads{
        Files:    []string{"/sys/block"},
        Commands: []string{"mdadm --detail <device>"},
    }
}),
```

An extension that sends a request through `src.HTTP` gives
`collector.Network(what)`. The `collector.ContentReads` and `collector.Network`
parts of `go tool gohai extension spec get --json` tell the form of each read.

## 3. Test it on a fake host

Change the test to your fact, with a row for each host that the read meets. Give
the fake host through `sourcetest`. Keep `TestRules`, which calls
`extensiontest.Check`: it checks the rules of the extension and of its code, and
gives the file, the line and the fix of each problem. Then run:

```bash
go test ./...
```

Fix each problem, and run it again until it passes.

## 4. Build gohai with it, and run it

```bash
go tool gohai xbuild --with <module path>=. -o bin/gohai
bin/gohai extension validate --json
bin/gohai collect --no-defaults --collector.<vendor>.<name> --pretty | bin/gohai validate
```

## 5. Read the fact in a program

A program imports the package of the extension, and reads the fact with the
extension, typed, with no string key:

```go
info, err := raid.Raid.From(facts)
if err != nil {
    log.Fatal(err)
}
```

`go tool gohai extension spec get --json` tells what `From` gives back after a
JSON round trip. A program that runs the extension alone, with no `gohai.New`,
reads its fact typed with `raid.Raid.Collect(ctx, src, nil)`. A program that has
only the extensions of `gohai.Extensions`, and not their types, reads each fact
typed with `Decode`: the `Decode` part of the spec tells how.

## 6. Upgrade gohai

Change the version of gohai in `go.mod`, then write the skills and the gohai
section again:

```bash
go get github.com/osapi-io/gohai@<version>
go tool gohai skill install --tool claude --tool codex
```

CI runs `go tool gohai skill install --tool claude --tool codex --check`, which
fails when they do not agree with the gohai of `go.mod`.

## The pages of the commands

Each command has a page, which the binary writes: its flags, its examples and
its JSON. The page of a spec also has each part and each rule. The pages are of
the latest gohai. When a page and the binary do not agree, the binary is
correct.

- [`gohai extension create`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_extension_create.md)
- [`gohai extension get`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_extension_get.md)
- [`gohai extension spec get`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_extension_spec_get.md)
- [`gohai extension validate`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_extension_validate.md)
- [`gohai xbuild`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_xbuild.md)
- [`gohai collect`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collect.md)
- [`gohai validate`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_validate.md)
- [`gohai collector list`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collector_list.md)
- [`gohai collector get`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collector_get.md)
- [`gohai skill install`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_skill_install.md)
