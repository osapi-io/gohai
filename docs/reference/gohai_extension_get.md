# gohai extension get

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Show an extension: its fact type, its fields, and what it reads on each platform.

```text
Each field of the fact has its JSON name, its Go type and its doc, from
the doc tag of the field.

The reads are what the extension reads on an empty host of each platform:
the files that it opens or looks at, and the commands that it runs. With
them are the reads that collector.ContentReads gives for a host with
content. A fake host of its test gives each one. The network is what
collector.Network says that the extension reads over the network.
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
