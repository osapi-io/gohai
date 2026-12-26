// Copyright (c) 2026 John Dewey

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package spec

// The kinds of the terms of ExtensionSpec.
const (
	kindWrite    = "write"
	kindRegister = "register"
	kindTest     = "test"
	kindCheck    = "check"
)

// ExtensionSpec is the parts of an extension, which gohai extension spec
// get prints. Read it before you write an extension, then check it with
// gohai extension validate.
func ExtensionSpec() Spec {
	return Spec{
		Kinds: []Kind{
			{Kind: "start", Title: "Start an extension"},
			{Kind: kindWrite, Title: "Write the extension"},
			{Kind: kindRegister, Title: "Register it and read its fact"},
			{Kind: kindTest, Title: "Test it"},
			{Kind: kindCheck, Title: "Build gohai with it and check it"},
			{Kind: kindNotYet, Title: titleNotYet},
		},
		Terms: []Term{
			{
				Kind: "start",
				Name: "gohai extension create --name <vendor>.<name>",
				Does: "Writes an extension module: a go.mod with gohai as a tool, the extension with collector.New and Register, a test on a fake host, and a README, AGENTS.md, lint config and CI workflow when they are not there. Then it runs go mod tidy and go tool gohai skill install, so go test ./... passes with no change. It prints each file and the steps to run next.",
				When: "To start an extension, in a new directory or a repository with no go.mod. Then change its read and its fact, and run gohai as go tool gohai in the module.",
			},
			{
				Kind: kindWrite,
				Name: "collector.New(name, category, collect, opts...)",
				Does: "Makes the extension, a *collector.Of[T] whose fact is a T. The name is <vendor>.<name> in lower case, and the category is one of the collector.Category constants.",
				When: "Always, one time, in a package variable that callers read the fact with.",
			},
			{
				Kind: kindWrite,
				Name: "collect func(ctx, src source.Sources, prior collector.FactReader) (*T, error)",
				Does: "Reads the fact from the host of src: each file through src.FS, each command through src.Exec, each request through src.HTTP, the clock through src.Now. It returns nil for a host that does not have the fact.",
				When: "Always. Never read the host through os or os/exec, or a test cannot give a fake host. Return an error only for a failure.",
			},
			{
				Kind: kindWrite,
				Name: "T, the fact",
				Does: "A struct whose exported fields each have a JSON name in a json tag and a doc in a doc tag, such as json:\"disks\" doc:\"The number of disks in the array.\" on a field Disks. From gives the fact after a JSON round trip. gohai extension get gives the name, the Go type and the doc of each field.",
				When: "Always. No json:\"-\" field, and no value that JSON does not keep, such as the monotonic reading of a time.Time. Write the doc in a tag, not only in a comment: the binary has no comments.",
			},
			{
				Kind: kindWrite,
				Name: "collector.Unprivileged() or collector.Privileged(needs, without, status)",
				Does: "Says what the extension reads that only root can read, and what a run that is not root gives: the fields that it leaves empty, and its status, ok, partial, failed or absent. Unprivileged says that it reads nothing that only root can read. gohai extension get prints it.",
				When: "Always, one of the two. gohai extension validate refuses an extension that gives neither. Run the extension as a user that is not root to find what it lacks.",
			},
			{
				Kind: kindWrite,
				Name: "collector.ContentReads(func(platform string) collector.Reads)",
				Does: "Gives the files and the commands that the extension reads only on a host with content of a platform, debian, rhel or darwin, more than what gohai extension get measures on an empty host. An example is mdadm --detail <device> for each array that /proc/mdstat lists. A file is a path or the directory that holds the paths, and a policy allows each path below it. A file that starts with ~/ is in the home of each user, and a socket is a file. gohai extension get adds the reads to those of each platform.",
				When: "When the extension reads more on a host with content than on an empty host. A program that makes a policy from the reads, such as the agent of osapi, refuses a read that gohai extension get does not show. gohai extension validate refuses a file that is not a clean absolute path or that has a pattern or a placeholder, and a command that does not start with the name of its program, such as mdadm.",
			},
			{
				Kind: kindWrite,
				Name: "collector.Network(what)",
				Does: "Says what the extension reads over the network through src.HTTP, such as the API of a RAID controller over HTTPS. gohai extension get prints it as the network of the extension.",
				When: "Always, for an extension that sends a request through src.HTTP. gohai cannot find it: each extension has the same sources, and an empty host has no content that starts a request.",
			},
			{
				Kind: kindWrite,
				Name: "collector.OptIn()",
				Does: "Runs the extension only when a caller names it, not with the default set.",
				When: "For a read that is slow, needs privilege, or returns a lot.",
			},
			{
				Kind: kindWrite,
				Name: "collector.DependsOn(keys...) and Key.From(prior)",
				Does: "Runs the collectors of the keys first, such as collector.DependsOn(platform.Key): a key, not a name, so the compiler checks it. collect reads the fact of each from prior with the From of the same key, typed, such as platform.Key.From(prior), a *platform.Info. Each built-in collector exports its key as Key, and an extension that depends on another extension uses the variable that its collector.New made.",
				When: "When the fact builds on the fact of a built-in or of another extension.",
			},
			{
				Kind: kindRegister,
				Name: "gohai.Register(ext)",
				Does: "Adds the extension to each gohai.New of the binary, and to what the gohai CLI lists, collects and validates. gohai.New returns the errors of a registered extension, and names gohai.Register for a nil extension and for two extensions with one name.",
				When: "In the init of the package of the extension, so that an import, or gohai xbuild, compiles it in.",
			},
			{
				Kind: kindRegister,
				Name: "gohai.WithExtension(ext)",
				Does: "Adds the extension to one gohai.New only.",
				When: "In a program that wants the extension in one Gohai, and does not register it.",
			},
			{
				Kind: kindRegister,
				Name: "ext.From(facts)",
				Does: "Gives the fact of the extension as a *T, from the facts of a run or from their JSON, with no string key. It is nil for no fact, and an error for a fact that does not decode.",
				When: "In each caller that reads the fact.",
			},
			{
				Kind: kindRegister,
				Name: "ext.Collect(ctx, src, prior)",
				Does: "Runs the extension alone on the host of src, with no gohai.New, and gives its fact as a *T. prior holds the facts of its dependencies, or is nil.",
				When: "In a test of the collect function on a fake host, and in a program that reads one fact.",
			},
			{
				Kind: kindRegister,
				Name: "e.Decode(data)",
				Does: "Gives the fact of an extension that data holds as JSON, as a *T in an any, through the same code as From. Each collector.Extension has it, so a program that has only the extensions of gohai.Extensions, and not their types, reads each fact typed.",
				When: "In a program that reads the facts of the extensions that a build has, such as osapi.",
			},
			{
				Kind: kindTest,
				Name: "extensiontest.Check(t, ext)",
				Does: "Fails the test with one error for each rule that ext breaks, with its fix: the rules that gohai extension validate applies. It also reads the code of the package of the test for a panic and for a read of the host around src, and gives the file and line of each.",
				When: "In a TestRules of the module, so that go test finds a broken rule before a gohai binary is built, whatever the lint config of the module.",
			},
			{
				Kind: kindTest,
				Name: "sourcetest",
				Does: "Gives a fake host: sourcetest.FS for files, the Runner of sourcetest.Commands for commands. Give it to gohai.WithSources, or to ext.NewWith.",
				When: "In the test of the extension, with a row for a host that has the fact, one that does not, and a failure.",
			},
			{
				Kind: kindCheck,
				Name: "validate.ExtensionSchema and validate.WriteExtensionSchema",
				Does: "Give the JSON Schema of T, and write it to <name>.schema.json, for gohai validate --schema.",
				When: "When a binary that does not have the extension compiled in validates its facts.",
			},
			{
				Kind: kindCheck,
				Name: "gohai xbuild --with <package>[@version|=<dir>]",
				Does: "Builds a gohai binary with the extensions compiled in. Its collect, validate and extension commands have them.",
				When: "To run the extension from the gohai CLI, or to check it with gohai extension validate.",
			},
			{
				Kind: kindCheck,
				Name: "gohai extension list and gohai version",
				Does: "Name each extension of the binary with four fields: name, its <vendor>.<name>; kind, collector for each extension of gohai; module, the Go module of its package; and module_version, the version of that module in the build information of the binary, or (devel) for a module of a directory, such as a --with <package>=<dir>. gohai version --json has them as its extensions.",
				When: "To see which extensions, at which versions, a binary has, such as before a fleet runs it.",
			},
			{
				Kind: kindCheck,
				Name: "gohai extension validate",
				Does: "Checks each extension of the binary against the rules, and each schema file of --schema against the extension of its name. It prints the fix of each problem, and exits 1.",
				When: "After each change, in a binary that gohai xbuild built with the extension.",
			},
			{
				Kind: kindNotYet,
				Name: "An extension in osapi",
				Does: "osapi does not use the extensions of gohai yet: the agent of osapi has only the built-in collectors, and osapi xbuild does not exist. osapi-io/osapi#1930 tracks it.",
				When: stopAndTell,
			},
			{
				Kind: kindNotYet,
				Name: "An extension that loads at run time",
				Does: "Go cannot load a module into a binary that runs, so gohai has no plugin. A program imports the module of the extension, or gohai xbuild compiles it in.",
				When: stopAndTell + " Build the binary with gohai xbuild.",
			},
			{
				Kind: kindNotYet,
				Name: "An extension that is not a collector",
				Does: "An extension of gohai is a collector, and gives one fact. gohai has no other kind of extension, such as an output format or a command.",
				When: stopAndTell,
			},
		},
	}
}
