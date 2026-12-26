# gohai skill

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Show and install the agent skills that this binary has.

```text
The skills teach an agent to read facts with gohai, and to write an
extension. Each skill sends the agent to the commands of this binary, such as
gohai extension spec get, so what it reads agrees with the gohai that it runs.
```

## Usage

```text
gohai skill [command]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

## Commands

- [gohai skill get](gohai_skill_get.md): Print a skill, or one of its reference files.
- [gohai skill install](gohai_skill_install.md): Install the skills of this binary into a repository.
- [gohai skill list](gohai_skill_list.md): List the skills that this binary has.

[All the commands](README.md)
