---
name: gohai
description: Read the facts of a host with gohai, the collectors of a Go program or the gohai CLI, and check the facts against their schema. Use when asked what gohai can read from a host, which collector has a fact, what a collector reads on each platform, to collect facts, to select collectors, or to validate facts.
license: MIT
metadata:
  author: osapi-io
  source: https://github.com/osapi-io/gohai
---

# Read the facts of a host with gohai

gohai reads the facts of a host with collectors, such as `cpu` or `services`. A
Go program uses its SDK, `github.com/osapi-io/gohai/pkg/gohai`. A person or a
script uses the `gohai` CLI.

The gohai binary describes its collectors. Read them from the binary, with
`--json`. Do not copy them into a page or a skill: a copy is not correct after
the next release. In a Go module that has gohai as a tool, run each command as
`go tool gohai`: it is the gohai that `go.mod` requires.

| Command                                    | What it gives                                                              |
| ------------------------------------------ | -------------------------------------------------------------------------- |
| `gohai collector list --json`              | Each collector: its category, whether it runs by default, its dependencies |
| `gohai collector get --name <name> --json` | Its fields, its constructor, and what it reads on each platform            |
| `gohai collector spec get --json`          | Each part of a collector                                                   |
| `gohai extension list --json`              | Each extension of this binary: its kind, module and module version         |
| `gohai version --json`                     | The build of this binary, and its extensions                               |
| `gohai collect --help`                     | How to select collectors and the output format                             |
| `gohai validate --help`                    | How to check facts against the schema                                      |
| `gohai help <command> --json`              | The flags of a command, which are required, and its subcommands            |
| `gohai help --json`                        | How a command reports an error, and the exit codes                         |

`-j` and `--json` are one flag of the root, so each command takes it. With it, a
command that fails writes one JSON document to stderr, with `error` and
`reason`. Match on `reason`. The exit code is 0, 1 for an error, or 2 for an
error in how the command ran, such as a missing required flag.

The JSON has one shape for each verb. A `list` is `{"items": [...]}`, and a
`spec get` is `{"kinds": [...]}`, each kind with its terms. A `validate` is the
number of what it checked, such as `collectors`, then `valid`, `problems` and
`fixes`. Each problem has its subject, its `rule`, its `message` and its `fix`.
`gohai validate --json` checks a document of facts, and the subject of a problem
is the JSON pointer of its value, such as `/cpu/cores`.

The last kind of each `spec get` is what gohai does not support yet, such as a
collector that changes the host. When the task needs one of them, stop, and tell
the person what is missing. Do not build around it.

## Collect the facts

```bash
gohai collect --pretty
gohai collect --no-defaults --collector.cpu --collector.memory --pretty
gohai collect --pretty | gohai validate
```

In Go, `gohai.New` takes options, and `Collect` gives the facts:

```go
g, err := gohai.New(gohai.WithDefaults())
if err != nil {
    log.Fatal(err)
}

facts, err := g.Collect(context.Background())
if err != nil {
    log.Fatal(err)
}
```

The facts have `_gohai`: the version of the gohai that collected them, and each
extension of that gohai, with its module and module version. A fact under a
`<vendor>.<name>` key is the fact of an extension. To check it, give
`gohai validate --schema` the `<vendor>.<name>.schema.json` of the module
version that `_gohai` lists. With no such file, the error names the file.

`gohai collector get --name <name> --json` gives the constructor of a collector.
A program can read one fact on a host of its own, such as a fake host in a test.
It reads the fact with the key of its collector, for example
`dns.Key.Collect(ctx, src, nil)`. That call gives a `*dns.Info`.

## A fact that gohai does not have

A fact that each host has is a new built-in collector in gohai. A fact that only
one program needs is an extension: use the write-an-extension skill.

## The pages of the commands

Each command has a page, which the binary writes: its flags, its examples and
its JSON. The page of a spec also has each part and each rule. The pages are of
the latest gohai. When a page and the binary do not agree, the binary is
correct.

- [`gohai`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai.md)
- [`gohai collect`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collect.md)
- [`gohai validate`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_validate.md)
- [`gohai collector list`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collector_list.md)
- [`gohai collector get`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collector_get.md)
- [`gohai collector spec get`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_collector_spec_get.md)
- [`gohai extension list`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_extension_list.md)
- [`gohai version`](https://github.com/osapi-io/gohai/blob/main/docs/reference/gohai_version.md)
