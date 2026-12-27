# gohai validate

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Validate JSON against the gohai schema.

```text
It checks a document of facts against the JSON Schema that this gohai
embeds. It reads from --file or stdin. Exits 0 if valid, 1 if invalid. With --json,
it prints the number of facts, whether each is valid, each problem with
the JSON pointer of its value, and the fix of each rule.

The facts of an extension (a key such as acme.raid) pass with any value,
unless the binary has an extension, such as one that gohai xbuild built, or
--schema gives the schema of an extension. Then each extension
fact is checked against its schema, and an extension fact with no schema
fails. The error names the file that it needs, <vendor>.<name>.schema.json,
and the module and the module version of the extension that _gohai of the
document lists. A --schema file replaces the schema of the extension of
its name in the binary. A program writes the schema of its extension with
validate.WriteExtensionSchema.

The rules:

- `schema`: Each fact agrees with the JSON Schema of this gohai, and each extension fact with the schema of its extension. Fix: Validate with the gohai of the version that _gohai.version names, or collect the facts again with this gohai. For an extension fact, give the schema of the module version that _gohai.extensions names.
- `extension_schema`: When the binary has an extension, or --schema gives a schema, each extension fact has a schema. Fix: Give the <vendor>.<name>.schema.json of the extension, of the module version that _gohai.extensions names, with --schema. Or validate with a gohai that gohai xbuild built with the extension.
```

## Usage

```text
gohai validate [flags]
```

## Examples

```bash
gohai collect --pretty | gohai validate
gohai validate --file facts.json
gohai validate --file facts.json --schema ./schemas/ --json
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--file` | string |  | The JSON file to read (default: stdin) |
| `--schema` | stringSlice |  | A \<vendor>.\<name>.schema.json file, or a directory of them (repeatable) |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
