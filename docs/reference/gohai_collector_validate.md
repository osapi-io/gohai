# gohai collector validate

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

Check every collector against the rules, and print the fix of each problem.

```text
It exits 1 when a collector breaks a rule.

The rules:

- `name`: Each collector has a name of lowercase letters, digits and underscores, and no two collectors have one name. Fix: Name the collector for the facts it returns, such as kernel_modules, in the name of its collector.New.
- `category`: Each collector's category is one of the categories of pkg/gohai/collector. Fix: Give one of the collector.Category constants to its collector.New, or add the category there and to docs/collectors/README.md.
- `facts`: Each collector has a field of gohai.Facts whose JSON name is its name, so the schema and the docs have its facts. Fix: Add the field to Facts in pkg/gohai/facts.go, then run just generate, which writes the collector list, Facts.set, Facts.Fact and the schema.
- `dependency`: Each dependency of a collector is another registered collector. Fix: Name a collector that gohai collector list shows, or remove the dependency.
- `privilege`: Each collector says what it reads that only root can read, and what a run that is not root gives, or that it reads nothing that only root can read. Fix: Give collector.Unprivileged() or collector.Privileged(needs, without, status) to its collector.New. Run the collector as a user that is not root to find what it lacks.
```

## Usage

```text
gohai collector validate
```

## Examples

```bash
gohai collector validate
gohai collector validate --json
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-j, --json` | bool |  | Print JSON |

[All the commands](README.md)
