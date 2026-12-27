# gohai version

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Display the version of gohai, and the extensions that it has.

```text
The build of this binary: its version, the commit and the tree that it was
built from, and the Go that built it. Then each extension that the binary
has, such as one that gohai xbuild built in: its name, its kind, and the
module and the version of the module that it comes from.

The version is the version of a release, or the version of the module
github.com/osapi-io/gohai in the build information of the binary, such as
a binary of gohai xbuild. It is devel for a development build. gohai
collect writes the same version and extensions under _gohai.
```

## Usage

```text
gohai version
```

## Examples

```bash
gohai version
gohai version --json
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
