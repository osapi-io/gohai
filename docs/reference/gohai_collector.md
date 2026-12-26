# gohai collector

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

List, describe and validate the collectors this binary has.

```text
A collector reads one kind of fact from a host, such as its services.
These commands read the collectors in the binary, so what they print
always agrees with the build that you run.
```

## Usage

```text
gohai collector [command]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

## Commands

- [gohai collector get](gohai_collector_get.md): Show a collector: its constructor, its fields, and what it reads on each platform.
- [gohai collector list](gohai_collector_list.md): List the collectors: category, whether it runs by default, dependencies.
- [gohai collector spec](gohai_collector_spec.md): Print the parts of a collector.
- [gohai collector validate](gohai_collector_validate.md): Check every collector against the rules, and print the fix of each problem.

[All the commands](README.md)
