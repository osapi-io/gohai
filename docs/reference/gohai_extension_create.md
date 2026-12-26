# gohai extension create

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Write an extension module: the extension, its test, and what an agent needs to work on it.

```text
create writes three kinds of file, and says which each one is:

  author   go.mod and the Go files: the extension, which reads a file and
           gives its lines as the fact, and its test. Change them to your
           fact. create refuses when one of them is there.
  seeded   README.md, AGENTS.md, .golangci.yml, .gitignore and a CI workflow.
           create writes each one that is not there, and keeps one that is.
  managed  the skills, and the gohai section of AGENTS.md and CLAUDE.md.
           go tool gohai skill install writes them; run it again after an
           upgrade of gohai.

gohai is a tool of the module (the tool directive of go.mod), so
go tool gohai runs the gohai that the module requires. create runs go mod
tidy and go tool gohai skill install in the module, so the go command must
be on PATH. Then go test ./... passes with no change. It prints each file,
then the steps to run next.

The module requires the version of this gohai. go get cannot fetch the
version of a development or snapshot build of gohai: give --gohai-path for a
checkout of gohai, or --gohai-version for a release, such as v1.21.0.
```

## Usage

```text
gohai extension create [flags]
```

## Examples

```bash
gohai extension create --name acme.raid
gohai extension create --name acme.raid --module github.com/acme/gohai-raid --dir ./gohai-raid
gohai extension create --name acme.raid --json
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--dir` | string |  | The directory to write, new or a repository with no go.mod (default: \<vendor>-\<name>) |
| `--gohai-path` | string |  | A checkout of gohai, which the module uses with a replace directive |
| `--gohai-version` | string |  | The version of gohai that the module requires (default: the version of this gohai) |
| `--module` | string |  | The module path of the extension (default: example.com/\<vendor>/gohai-\<name>) |
| `--name` | string |  | The name of the extension, \<vendor>.\<name>, such as acme.raid (required) |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
