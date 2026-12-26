# gohai extension get

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Show an extension: its fact type, its fields, and what it reads on each platform.

```text
The reads are what the extension reads on an empty host of each platform:
the files that it opens or looks at, and the commands that it runs. A fake
host of its test gives each one.
```

## Usage

```text
gohai extension get [flags]
```

## Examples

```bash
gohai extension get --name acme.raid
gohai extension get --name acme.raid --json
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--name` | string |  | The extension, from gohai extension list (required) |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
