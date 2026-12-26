# gohai

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Collect system facts.

```text
gohai reads the facts of a host with collectors, such as cpu or services,
and prints them as JSON. The other commands read the binary that runs them:
its collectors and its extensions, their parts and their rules, and its
skills. Thus what they print agrees with the build that you run.

Each command takes -j or --json. gohai help --json gives how a command
reports an error, and the exit codes.

With --json, a command that fails writes its error to stderr as one JSON
document:

    {"error": "<message>", "reason": "<reason>"}

Match on "reason"; the message can change between releases.

Exit codes, shared by every command:

    0    success
    1    error
    2    usage error: unknown command or flag, or a missing required flag
```

## Usage

```text
gohai
gohai [command]
```

## Examples

```bash
gohai collect --pretty
gohai collector list --json
gohai help collector get --json
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

## Commands

- [gohai collect](gohai_collect.md): Collect system facts.
- [gohai collector](gohai_collector.md): List, describe and validate the collectors this binary has.
- [gohai extension](gohai_extension.md): List, describe, validate and start the extensions this binary has.
- [gohai skill](gohai_skill.md): Show and install the agent skills that this binary has.
- [gohai validate](gohai_validate.md): Validate JSON against the gohai schema.
- [gohai version](gohai_version.md): Display the version of gohai, and the extensions that it has.
- [gohai xbuild](gohai_xbuild.md): Build a gohai binary with extensions compiled in.

[All the commands](README.md)
