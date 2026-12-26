# gohai skill get

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Print a skill, or one of its reference files.

```text
It prints the file as it is. --json has the name, the reference and the content.
```

## Usage

```text
gohai skill get [flags]
```

## Examples

```bash
gohai skill get --name write-an-extension
gohai skill get --name write-an-extension --json
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--name` | string |  | The skill, from gohai skill list (required) |
| `--reference` | string |  | A reference file of the skill, relative to its directory |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
