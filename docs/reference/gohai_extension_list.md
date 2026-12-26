# gohai extension list

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

List the extensions: kind, module and module version.

```text
Each extension that the binary has, such as one that gohai xbuild built
in: its name, its kind, and the module and the version of the module that
it comes from, from the build information of the binary. A module of a
directory, such as a --with <package>=<dir> of gohai xbuild, has the
version (devel). gohai version lists the same extensions.
```

## Usage

```text
gohai extension list
```

## Examples

```bash
gohai extension list
gohai extension list --json
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
