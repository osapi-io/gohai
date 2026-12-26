# gohai collector list

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

List the collectors: category, whether it runs by default, dependencies.

```text
Each collector of the binary: its category, whether it runs with no
--collector flag, and the collectors that run before it. gohai collector get
--name <name> shows one in full.
```

## Usage

```text
gohai collector list
```

## Examples

```bash
gohai collector list
gohai collector list --json
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
