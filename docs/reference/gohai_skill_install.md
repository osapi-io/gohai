# gohai skill install

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Install the skills of this binary into a repository.

```text
It writes the skills of this binary for each --tool, and the gohai section
of AGENTS.md, which names the commands and the skills. For claude, it also
writes a section in CLAUDE.md that imports AGENTS.md, unless CLAUDE.md
already imports it. It does not change the text outside the gohai sections.

Run it again after you upgrade gohai. It writes the skills again to agree with
the binary. In the directory of each skill that it writes, it removes the files
that this binary does not have. A skill that an older gohai installed with a
different name stays: remove its directory by hand. In a module that has gohai
as a tool, run it as go tool gohai skill install, so the skills agree with the
gohai of go.mod.

With --check, it changes no file. It lists each file that is not current, and
exits 1 when there is one: run it in CI after a change of the version of gohai.

It prints each file and its status, then the steps to run next. --json has
the same as one object.
```

## Usage

```text
gohai skill install [flags]
```

## Examples

```bash
gohai skill install
gohai skill install --tool claude --tool codex
gohai skill install --path ./repo --json
go tool gohai skill install --tool claude --tool codex --check
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--check` | bool |  | Change no file: list each file that is not current, and exit 1 when there is one |
| `--path` | string | `.` | The repository to install into |
| `--tool` | stringSlice |  | The agent tool to install for: claude, codex (repeatable; default claude) |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
