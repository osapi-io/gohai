# gohai extension

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

List, describe, validate and start the extensions this binary has.

```text
An extension is a collector of a module outside gohai, such as acme.raid. Its
init registers it with gohai.Register, so a binary that gohai xbuild built
with the module has it. These commands read the extensions of the binary, so
what they print always agrees with the build that you run. create writes
the skeleton of a new extension module.
```

## Usage

```text
gohai extension [command]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

## Commands

- [gohai extension create](gohai_extension_create.md): Write an extension module: the extension, its test, and what an agent needs to work on it.
- [gohai extension get](gohai_extension_get.md): Show an extension: its fact type, its fields, and what it reads on each platform.
- [gohai extension list](gohai_extension_list.md): List the extensions: kind, module and module version.
- [gohai extension spec](gohai_extension_spec.md): Print the parts of an extension.
- [gohai extension validate](gohai_extension_validate.md): Check every extension, and each schema file, against the rules, and print the fix of each problem.

[All the commands](README.md)
