# gohai collector get

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Show a collector: its constructor, its fields, and what it reads on each platform.

```text
The reads are what the collector reads on an empty host of each platform:
the files that it opens or looks at, and the commands that it runs. With
content, it also reads under these paths. A fake host of a test gives each
one, and a fact that no collector reads is a change to gohai first.
```

## Usage

```text
gohai collector get [flags]
```

## Examples

```bash
gohai collector get --name services
gohai collector get --name services --json
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--name` | string |  | The collector, from gohai collector list (required) |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
