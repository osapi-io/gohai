# The parts of a collector

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

`gohai collector spec get` prints this spec, and `gohai collector validate` checks its rules. Each part has how it is written, what it does, and when to use it.

## The parts of a collector

### `var Key = collector.New(name, category, collect, opts...)`

Makes the collector and the typed key of its facts, a \*collector.Of[Info]. name is the collector and the key of its facts, such as kernel_modules. category puts it in a group, one of the collector.Category constants, that --category enables at once.

Use: Always, one time, in the package variable Key of the collector. name is also the JSON name of its field of gohai.Facts.

### `collect func(ctx, src source.Sources, prior collector.FactReader) (*Info, error)`

Reads the host of src and returns the collector's facts, or nil when the host does not have them. A built-in gives src to the variant of its family with wire.Wire, which puts each source in the field of its type.

Use: Always. Read every file and run every command through src, never through os or os/exec. Return an error only for a failure, not for a fact that the host does not have.

### `Info, the fact`

A struct whose exported fields each have a JSON name in a json tag and a doc in a doc tag, such as json:"name" doc:"The short hostname, for example web01.". gohai collector get lists each field with its doc, and just docs-generate writes the table of fields of the page of the collector from the tags.

Use: Always. gohai collector validate refuses a field with no doc. Write the doc as plain text: the binary has no comments, and the table has no Markdown in a doc.

### `collector.OptIn()`

Runs the collector only when a caller names it, not with the default set.

Use: For a collector that is slow, needs privilege, or returns a lot, such as the full package list.

### `collector.DependsOn(keys...) and Key.From(prior)`

Runs the collectors of the keys first, such as collector.DependsOn(dmi.Key): a key, not a name, so the compiler checks it. collect reads the fact of each from prior with the From of the same key, typed, such as dmi.Key.From(prior), a \*dmi.Info. From is nil when the dependency gave no fact.

Use: When the collector builds on the facts of another, such as a cloud collector on dmi.

### `collector.Privileged(needs, without, status) or collector.Unprivileged()`

Says what the collector reads that only root can read, and what a run that is not root gives: the fields that it leaves empty, and its status, ok, partial, failed or absent. collector.Unprivileged() says that it reads nothing that only root can read. gohai collector get prints it.

Use: Always, one of the two. gohai collector validate refuses a collector that does not say. Run the collector as a user that is not root to find what it lacks.

### `collector.ContentReads(func(platform string) collector.Reads)`

Gives the files and the commands that the collector reads on a host with content of platform, past what it reads on the empty host where gohai collector list measures its reads, such as a program that it runs only after it finds a device. A file that starts with ~/ is in the home of each user. The list adds them to the reads of the platform.

Use: Only when the collector reads more on a host with content. A program that builds a policy from the list, such as the agent of osapi, allows only the reads that the list names.

### `collector.Network(what)`

Says what the collector reads over the network through src.HTTP, such as the metadata service of a cloud. gohai collector get prints it as the network of the collector.

Use: For each collector that sends a request through src.HTTP, such as a cloud collector.

## How gohai builds and lists a built-in collector

### `Key.NewWith(src source.Sources)`

Builds the collector on a host of the caller's: its files, its commands, its clock, its family, its resolver and, for a cloud collector, the transport of its metadata reads. A zero field of src is the real host's.

Use: For each collector. A test, or a program such as osapi, gives it a fake host.

### `Key.Collect(ctx, src, prior)`

Runs the collector on a host of the caller's and gives its fact typed, such as a \*docker.Info, with no type assertion. prior holds the facts of its dependencies, or is nil. A zero field of src is the real host's.

Use: In a program that reads one collector with no gohai.New, such as osapi reading the containers of a host.

### `Facts field`

A field of gohai.Facts in pkg/gohai/facts.go whose JSON name is the collector's name. just generate writes the collector list, Facts.set, Facts.Fact and the JSON Schema from it.

Use: For each collector.

### `builtinCollectors`

Registers the collector, built with Key.NewWith(src), in pkg/gohai/builtins.gen.go, which go generate writes from Facts. Do not edit it by hand.

Use: For each built-in collector. gohai collector list then shows it, and gohai collector get shows what it reads on each platform.

## A collector outside gohai

### `extension`

A collector that a module outside gohai owns, with a name such as acme.raid. collector.New makes it, as it makes a built-in. It has no Facts field and no line in builtinCollectors.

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
| `name` | Each collector has a name of lowercase letters, digits and underscores, and no two collectors have one name. | Name the collector for the facts it returns, such as kernel_modules, in the name of its collector.New. |
| `category` | Each collector's category is one of the categories of pkg/gohai/collector. | Give one of the collector.Category constants to its collector.New, or add the category there and to docs/collectors/README.md. |
| `facts` | Each collector has a field of gohai.Facts whose JSON name is its name, so the schema and the docs have its facts. | Add the field to Facts in pkg/gohai/facts.go, then run just generate, which writes the collector list, Facts.set, Facts.Fact and the schema. |
| `dependency` | Each dependency of a collector is another registered collector. | Name a collector that gohai collector list shows, or remove the dependency. |
| `privilege` | Each collector says what it reads that only root can read, and what a run that is not root gives, or that it reads nothing that only root can read. | Give collector.Unprivileged() or collector.Privileged(needs, without, status) to its collector.New. Run the collector as a user that is not root to find what it lacks. |
| `doc` | Each field that gohai collector get lists has a doc tag that says what it holds, as the field of an extension has. | Give the field a doc tag, such as doc:"The short hostname.", then run just docs-generate, which writes the table of fields of its page in docs/collectors from the tags. |

[All the commands](README.md)
