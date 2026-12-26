# The parts of an extension

<!-- gohai writes this page from the binary: run just docs-generate. Do not edit it. -->

`gohai extension spec get` prints this spec, and `gohai extension validate` checks its rules. Each part has how it is written, what it does, and when to use it.

## Start an extension

### `gohai extension create --name <vendor>.<name>`

Writes an extension module: a go.mod with gohai as a tool, the extension with collector.New and Register, a test on a fake host, and a README, AGENTS.md, lint config and CI workflow when they are not there. Then it runs go mod tidy and go tool gohai skill install, so go test ./... passes with no change. It prints each file and the steps to run next.

Use: To start an extension, in a new directory or a repository with no go.mod. Then change its read and its fact, and run gohai as go tool gohai in the module.

## Write the extension

### `collector.New(name, category, collect, opts...)`

Makes the extension, a \*collector.Of[T] whose fact is a T. The name is \<vendor>.\<name> in lower case, and the category is one of the collector.Category constants.

Use: Always, one time, in a package variable that callers read the fact with.

### `collect func(ctx, src source.Sources, prior collector.FactReader) (*T, error)`

Reads the fact from the host of src: each file through src.FS, each command through src.Exec, each request through src.HTTP, the clock through src.Now. It returns nil for a host that does not have the fact.

Use: Always. Never read the host through os or os/exec, or a test cannot give a fake host. Return an error only for a failure.

### `T, the fact`

A struct whose exported fields each have a JSON name in a json tag and a doc in a doc tag, such as json:"disks" doc:"The number of disks in the array." on a field Disks. From gives the fact after a JSON round trip. gohai extension get gives the name, the Go type and the doc of each field.

Use: Always. No json:"-" field, and no value that JSON does not keep, such as the monotonic reading of a time.Time. Write the doc in a tag, not only in a comment: the binary has no comments.

### `collector.Unprivileged() or collector.Privileged(needs, without, status)`

Says what the extension reads that only root can read, and what a run that is not root gives: the fields that it leaves empty, and its status, ok, partial, failed or absent. Unprivileged says that it reads nothing that only root can read. gohai extension get prints it.

Use: Always, one of the two. gohai extension validate refuses an extension that gives neither. Run the extension as a user that is not root to find what it lacks.

### `collector.ContentReads(func(platform string) collector.Reads)`

Gives the files and the commands that the extension reads only on a host with content of a platform, debian, rhel or darwin, more than what gohai extension get measures on an empty host. An example is mdadm --detail \<device> for each array that /proc/mdstat lists. A file is a path or the directory that holds the paths, and a policy allows each path below it. A file that starts with ~/ is in the home of each user, and a socket is a file. gohai extension get adds the reads to those of each platform.

Use: When the extension reads more on a host with content than on an empty host. A program that makes a policy from the reads, such as the agent of osapi, refuses a read that gohai extension get does not show. gohai extension validate refuses a file that is not a clean absolute path or that has a pattern or a placeholder, and a command that does not start with the name of its program, such as mdadm.

### `collector.Network(what)`

Says what the extension reads over the network through src.HTTP, such as the API of a RAID controller over HTTPS. gohai extension get prints it as the network of the extension.

Use: Always, for an extension that sends a request through src.HTTP. gohai cannot find it: each extension has the same sources, and an empty host has no content that starts a request.

### `collector.OptIn()`

Runs the extension only when a caller names it, not with the default set.

Use: For a read that is slow, needs privilege, or returns a lot.

### `collector.DependsOn(keys...) and Key.From(prior)`

Runs the collectors of the keys first, such as collector.DependsOn(platform.Key): a key, not a name, so the compiler checks it. collect reads the fact of each from prior with the From of the same key, typed, such as platform.Key.From(prior), a \*platform.Info. Each built-in collector exports its key as Key, and an extension that depends on another extension uses the variable that its collector.New made.

Use: When the fact builds on the fact of a built-in or of another extension.

## Register it and read its fact

### `gohai.Register(ext)`

Adds the extension to each gohai.New of the binary, and to what the gohai CLI lists, collects and validates. gohai.New returns the errors of a registered extension, and names gohai.Register for a nil extension and for two extensions with one name.

Use: In the init of the package of the extension, so that an import, or gohai xbuild, compiles it in.

### `gohai.WithExtension(ext)`

Adds the extension to one gohai.New only.

Use: In a program that wants the extension in one Gohai, and does not register it.

### `ext.From(facts)`

Gives the fact of the extension as a \*T, from the facts of a run or from their JSON, with no string key. It is nil for no fact, and an error for a fact that does not decode.

Use: In each caller that reads the fact.

### `ext.Collect(ctx, src, prior)`

Runs the extension alone on the host of src, with no gohai.New, and gives its fact as a \*T. prior holds the facts of its dependencies, or is nil.

Use: In a test of the collect function on a fake host, and in a program that reads one fact.

### `e.Decode(data)`

Gives the fact of an extension that data holds as JSON, as a \*T in an any, through the same code as From. Each collector.Extension has it, so a program that has only the extensions of gohai.Extensions, and not their types, reads each fact typed.

Use: In a program that reads the facts of the extensions that a build has, such as osapi.

## Test it

### `extensiontest.Check(t, ext)`

Fails the test with one error for each rule that ext breaks, with its fix: the rules that gohai extension validate applies. It also reads the code of the package of the test for a panic and for a read of the host around src, and gives the file and line of each.

Use: In a TestRules of the module, so that go test finds a broken rule before a gohai binary is built, whatever the lint config of the module.

### `sourcetest`

Gives a fake host: sourcetest.FS for files, the Runner of sourcetest.Commands for commands. Give it to gohai.WithSources, or to ext.NewWith.

Use: In the test of the extension, with a row for a host that has the fact, one that does not, and a failure.

## Build gohai with it and check it

### `validate.ExtensionSchema and validate.WriteExtensionSchema`

Give the JSON Schema of T, and write it to \<name>.schema.json, for gohai validate --schema.

Use: When a binary that does not have the extension compiled in validates its facts.

### `gohai xbuild --with <package>[@version|=<dir>]`

Builds a gohai binary with the extensions compiled in. Its collect, validate and extension commands have them.

Use: To run the extension from the gohai CLI, or to check it with gohai extension validate.

### `gohai extension list and gohai version`

Name each extension of the binary with four fields: name, its \<vendor>.\<name>; kind, collector for each extension of gohai; module, the Go module of its package; and module_version, the version of that module in the build information of the binary, or (devel) for a module of a directory, such as a --with \<package>=\<dir>. gohai version --json has them as its extensions.

Use: To see which extensions, at which versions, a binary has, such as before a fleet runs it.

### `gohai extension validate`

Checks each extension of the binary against the rules, and each schema file of --schema against the extension of its name. It prints the fix of each problem, and exits 1.

Use: After each change, in a binary that gohai xbuild built with the extension.

## Not supported yet

### `An extension in osapi`

osapi does not use the extensions of gohai yet: the agent of osapi has only the built-in collectors, and osapi xbuild does not exist. osapi-io/osapi#1930 tracks it.

Use: Stop, and tell the person what is missing. Do not build around it.

### `An extension that loads at run time`

Go cannot load a module into a binary that runs, so gohai has no plugin. A program imports the module of the extension, or gohai xbuild compiles it in.

Use: Stop, and tell the person what is missing. Do not build around it. Build the binary with gohai xbuild.

### `An extension that is not a collector`

An extension of gohai is a collector, and gives one fact. gohai has no other kind of extension, such as an output format or a command.

Use: Stop, and tell the person what is missing. Do not build around it.

## The rules

| Rule | Requires | Fix |
| --- | --- | --- |
| `name` | The name is \<vendor>.\<name> in lower case, such as acme.raid, and no two extensions have one name. | Give collector.New a name of your organization, a dot and the fact, such as acme.raid. |
| `category` | The category is one of the collector.Category constants. | Give collector.New one of the collector.Category constants, such as collector.CategoryHardware. |
| `collect` | The extension has a collect function. | Give collector.New the function that reads the fact. |
| `dependency` | Each dependency is a built-in collector or another extension, not the extension itself, and the dependencies make no cycle. | Name a collector that gohai collector list or gohai extension list shows in collector.DependsOn, or remove the dependency. |
| `privilege` | The extension says what it reads that only root can read, and what a run that is not root gives, or that it reads nothing that only root can read. | Give collector.New the option collector.Unprivileged() or collector.Privileged(needs, without, status). Run the extension as a user that is not root to find what it lacks. |
| `reads` | Each read that collector.ContentReads gives for debian, rhel and darwin is one that a policy can allow. A file is a clean absolute path below /, or a path in the home of each user that starts with ~/. It has no white space and none of the characters "\*?[]{}\<>^,!\, thus no pattern such as \* and no placeholder such as \<device>: a policy allows the file and each path below it. A command starts with the name of its program, such as mdadm, with no / and none of those characters: a policy allows the program by its name. An argument can be a placeholder, such as mdadm --detail \<device>. A read that gohai extension get shows already can be in the list too. | Give collector.ContentReads a function that returns, for each platform, the directory that holds the files, such as /sys/block, and each command as the name of its program and its arguments, such as mdadm --detail \<device>. |
| `panic` | The code of the extension that is not a test calls no panic and no helper that panics, such as regexp.MustCompile. go test checks the code with extensiontest.Check. | Return an error from collect. Handle the error of a Compile or a Parse, or compile a pattern in a test. |
| `host` | The code of the extension that is not a test reads the host only through src, so that a test can give it a fake host. go test checks the code with extensiontest.Check, which finds these: io/ioutil (ReadDir, ReadFile); net (Dial, DialIP, DialTCP, DialTimeout, DialUDP, DialUnix, InterfaceAddrs, InterfaceByIndex, InterfaceByName, Interfaces, Listen, ListenPacket, LookupAddr, LookupCNAME, LookupHost, LookupIP, LookupMX, LookupNS, LookupPort, LookupSRV, LookupTXT, Dialer.\*, Resolver.\*); net/http (DefaultClient, DefaultTransport, Get, Head, Post, PostForm, Client.\*, Transport.\*); os (DirFS, Lstat, Open, OpenFile, ReadDir, ReadFile, Readlink, Stat); os/exec (all of it); path/filepath (EvalSymlinks, Glob, Walk, WalkDir); time (Now, Since, Until). | Read a file through src.FS, run a command through src.Exec, send a request through src.HTTP, look a name up through src.Resolver, and read the clock through src.Now. |
| `fact` | The fact is a struct that has a JSON Schema, and each exported field, also in a nested struct, has a json tag that is not json:"-": From gives the fact after a JSON round trip. | Give each exported field of the fact a tag such as json:"disks", and keep a value that JSON cannot hold out of the fact. |
| `doc` | Each field of the fact that gohai extension get lists, each key of the JSON of the fact, has a doc tag that tells what it holds. gohai extension get gives the doc of each field, for a program that shows the fields. A field of an embedded struct with no JSON name is a field of the fact. The doc is a tag, not a comment, because the binary has no comments. | Give each exported field of the fact a tag such as doc:"The number of disks in the array.", after its json tag. |
| `schema` | Each --schema file is a JSON Schema, and is the schema of the extension of its name when the binary has it. | Write the file again with validate.WriteExtensionSchema, from go generate in the module of the extension. |

[All the commands](README.md)
