# The parts of a collector

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

`gohai collector spec get` prints this spec, and `gohai collector validate` checks its rules. Each part has how it is written, what it does, and when to use it.

## The methods of a collector

### `Name() string`

Names the collector and the key of its facts, such as kernel_modules.

Use: Always. It is also the JSON name of its field of gohai.Facts.

### `Category() collector.Category`

Puts the collector in a group, one of the collector.Category constants, that --category enables at once.

Use: Always.

### `DefaultEnabled() bool`

Runs the collector with no --collector flag when true.

Use: False for a collector that is slow, needs privilege, or returns a lot, such as the full package list.

### `Dependencies() []string`

Runs the named collectors first. Collect reads their facts with collector.GetDep.

Use: When the collector builds on the facts of another, such as a cloud collector on dmi.

### `Privilege() collector.Privilege`

Says what the collector reads that only root can read, and what a run that is not root gives: collector.NeedsPrivilege(needs, without, status), with the fields that it leaves empty and its status, ok, partial, failed or absent. collector.NoPrivilege() says that it reads nothing that only root can read. gohai collector get prints it.

Use: Always. gohai collector validate refuses a collector that does not say. Run the collector as a user that is not root to find what it lacks.

### `ContentReads(platform) collector.Reads`

Gives the files and the commands that the collector reads on a host with content of platform, past what it reads on the empty host where gohai collector list measures its reads, such as a program that it runs only after it finds a device. A file that starts with ~/ is in the home of each user. The list adds them to the reads of the platform.

Use: Only when the collector reads more on a host with content. It is the optional collector.ContentReader. A program that builds a policy from the list, such as the agent of osapi, allows only the reads that the list names.

### `Collect(ctx, prior) (any, error)`

Reads the host and returns the collector's typed facts, or nil when the host does not have them.

Use: Always. Return an error only for a failure, not for a fact that the host does not have.

## How gohai builds and lists a built-in collector

### `NewWith(src source.Sources)`

Builds the collector on a host of the caller's: its files, its commands, its clock, its family, its resolver and, for a cloud collector, the transport of its metadata reads. wire.Wire puts each source in the field of its type.

Use: For each collector. A test, or a program such as osapi, gives it a fake host. Read every file and run every command through src, never through os or os/exec.

### `New()`

Builds the collector on the real host.

Use: For each collector.

### `Facts field`

A field of gohai.Facts in pkg/gohai/facts.go whose JSON name is the collector's name. just generate writes the collector list, Facts.set and the JSON Schema from it.

Use: For each collector.

### `builtinCollectors`

Registers the collector, built with NewWith(src), in pkg/gohai/builtins.gen.go, which go generate writes from Facts. Do not edit it by hand.

Use: For each built-in collector. gohai collector list then shows it, and gohai collector get shows what it reads on each platform.

## A collector outside gohai

### `extension`

A collector that a module outside gohai owns, with a name such as acme.raid. It has no Facts field and no line in builtinCollectors.

Use: For a fact that only one program needs. gohai extension spec get prints the parts of an extension.

## Not supported yet

### `A collector that changes the host`

gohai only reads. A collector that writes a file, a setting or a service of the host is not a collector of gohai.

Use: Stop, and tell the person what is missing. Do not build around it. A change of a host is a behavior of osapi.

### `A collector that watches the host`

Collect reads the host one time and returns. A collector that streams each change of the host, such as the events of a service, has no part here.

Use: Stop, and tell the person what is missing. Do not build around it.

### `A collector of Windows`

A collector has variants for Linux and macOS. On another platform, such as Windows, its stub returns the unsupported result, and gohai collector get lists no reads of it.

Use: Stop, and tell the person what is missing. Do not build around it.

## The rules

| Rule | Requires | Fix |
| --- | --- | --- |
| `name` | Each collector has a name of lowercase letters, digits and underscores, and no two collectors have one name. | Name the collector for the facts it returns, such as kernel_modules, in its Name method. |
| `category` | Each collector's category is one of the categories of pkg/gohai/collector. | Return one of the collector.Category constants from Category, or add the category there and to docs/collectors/README.md. |
| `facts` | Each collector has a field of gohai.Facts whose JSON name is its name, so the schema and the docs have its facts. | Add the field to Facts in pkg/gohai/facts.go, then run just generate, which writes the collector list, Facts.set and the schema. |
| `dependency` | Each dependency of a collector is another registered collector. | Name a collector that gohai collector list shows, or remove the dependency. |
| `privilege` | Each collector says what it reads that only root can read, and what a run that is not root gives, or that it reads nothing that only root can read. | Return collector.NoPrivilege() or collector.NeedsPrivilege(needs, without, status) from Privilege. Run the collector as a user that is not root to find what it lacks. |

[All the commands](README.md)
