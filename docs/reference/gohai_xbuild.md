# gohai xbuild

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Build a gohai binary with extensions compiled in.

```text
An extension is a Go module whose init calls gohai.Register. xbuild writes
a main.go that runs gohai, an extensions.go that imports each extension, and
a go.mod, and runs the go command to build them, so the go command must be
on PATH. The binary that it builds has each extension in collect, validate
and gohai extension list.

Give --with for each package whose init registers an extension:

  <package>            the latest version of its module
  <package>@<version>  that version of its module
  <package>=<dir>      the module in dir, such as one that you change

A replace directive in the go.mod of an extension does nothing here, as Go
reads replace only in the main module: give the replace as its own --with,
such as --with github.com/osapi-io/gohai=<dir>.

The binary builds from the version of this gohai. go get cannot fetch the
version of a development or snapshot build of gohai, such as a go build of
a checkout: give --with github.com/osapi-io/gohai=<dir> for the checkout,
or --with github.com/osapi-io/gohai@<version> for a release.
```

## Usage

```text
gohai xbuild [flags]
```

## Examples

```bash
gohai xbuild --with github.com/acme/gohai-raid@v1.2.0
gohai xbuild --with github.com/acme/gohai-raid=../gohai-raid -o ./gohai
gohai xbuild --with github.com/acme/gohai-raid --dir ./build
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--dir` | string |  | Write the source of the binary in this directory, and keep it (default: a temporary directory) |
| `-o, --output` | string | `gohai` | The path of the binary to write, which xbuild replaces when it is there |
| `--with` | stringSlice |  | A package whose init registers an extension: \<package>, \<package>@\<version> or \<package>=\<dir> (repeatable) (required) |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
