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

// The kinds of the terms of CollectorSpec.
const (
	kindContract  = "contract"
	kindBuild     = "build"
	kindExtension = "extension"
)

// CollectorSpec is the parts of a built-in collector, which gohai collector
// spec get prints. Read it before you write a collector, then check the
// result with gohai collector validate.
func CollectorSpec() Spec {
	return Spec{
		Kinds: []Kind{
			{Kind: kindContract, Title: "The parts of a collector"},
			{Kind: kindBuild, Title: "How gohai builds and lists a built-in collector"},
			{Kind: kindExtension, Title: "A collector outside gohai"},
			{Kind: kindNotYet, Title: titleNotYet},
		},
		Terms: []Term{
			{
				Kind: kindContract,
				Name: "var Key = collector.New(name, category, collect, opts...)",
				Does: "Makes the collector and the typed key of its facts, a *collector.Of[Info]. name is the collector and the key of its facts, such as kernel_modules. category puts it in a group, one of the collector.Category constants, that --category enables at once.",
				When: "Always, one time, in the package variable Key of the collector. name is also the JSON name of its field of gohai.Facts.",
			},
			{
				Kind: kindContract,
				Name: "collect func(ctx, src source.Sources, prior collector.FactReader) (*Info, error)",
				Does: "Reads the host of src and returns the collector's facts, or nil when the host does not have them. A built-in gives src to the variant of its family with wire.Wire, which puts each source in the field of its type.",
				When: "Always. Read every file and run every command through src, never through os or os/exec. Return an error only for a failure, not for a fact that the host does not have.",
			},
			{
				Kind: kindContract,
				Name: "Info, the fact",
				Does: "A struct whose exported fields each have a JSON name in a json tag and a doc in a doc tag, such as json:\"name\" doc:\"The short hostname, for example web01.\". gohai collector get lists each field with its doc, and just docs-generate writes the table of fields of the page of the collector from the tags.",
				When: "Always. gohai collector validate refuses a field with no doc. Write the doc as plain text: the binary has no comments, and the table has no Markdown in a doc.",
			},
			{
				Kind: kindContract,
				Name: "collector.OptIn()",
				Does: "Runs the collector only when a caller names it, not with the default set.",
				When: "For a collector that is slow, needs privilege, or returns a lot, such as the full package list.",
			},
			{
				Kind: kindContract,
				Name: "collector.DependsOn(keys...) and Key.From(prior)",
				Does: "Runs the collectors of the keys first, such as collector.DependsOn(dmi.Key): a key, not a name, so the compiler checks it. collect reads the fact of each from prior with the From of the same key, typed, such as dmi.Key.From(prior), a *dmi.Info. From is nil when the dependency gave no fact.",
				When: "When the collector builds on the facts of another, such as a cloud collector on dmi.",
			},
			{
				Kind: kindContract,
				Name: "collector.Privileged(needs, without, status) or collector.Unprivileged()",
				Does: "Says what the collector reads that only root can read, and what a run that is not root gives: the fields that it leaves empty, and its status, ok, partial, failed or absent. collector.Unprivileged() says that it reads nothing that only root can read. gohai collector get prints it.",
				When: "Always, one of the two. gohai collector validate refuses a collector that does not say. Run the collector as a user that is not root to find what it lacks.",
			},
			{
				Kind: kindContract,
				Name: "collector.ContentReads(func(platform string) collector.Reads)",
				Does: "Gives the files and the commands that the collector reads on a host with content of platform, past what it reads on the empty host where gohai collector list measures its reads, such as a program that it runs only after it finds a device. A file that starts with ~/ is in the home of each user. The list adds them to the reads of the platform.",
				When: "Only when the collector reads more on a host with content. A program that builds a policy from the list, such as the agent of osapi, allows only the reads that the list names.",
			},
			{
				Kind: kindContract,
				Name: "collector.Network(what)",
				Does: "Says what the collector reads over the network through src.HTTP, such as the metadata service of a cloud. gohai collector get prints it as the network of the collector.",
				When: "For each collector that sends a request through src.HTTP, such as a cloud collector.",
			},
			{
				Kind: kindBuild,
				Name: "Key.NewWith(src source.Sources)",
				Does: "Builds the collector on a host of the caller's: its files, its commands, its clock, its family, its resolver and, for a cloud collector, the transport of its metadata reads. A zero field of src is the real host's.",
				When: "For each collector. A test, or a program such as osapi, gives it a fake host.",
			},
			{
				Kind: kindBuild,
				Name: "Key.Collect(ctx, src, prior)",
				Does: "Runs the collector on a host of the caller's and gives its fact typed, such as a *docker.Info, with no type assertion. prior holds the facts of its dependencies, or is nil. A zero field of src is the real host's.",
				When: "In a program that reads one collector with no gohai.New, such as osapi reading the containers of a host.",
			},
			{
				Kind: kindBuild,
				Name: "Facts field",
				Does: "A field of gohai.Facts in pkg/gohai/facts.go whose JSON name is the collector's name. just generate writes the collector list, Facts.set, Facts.Fact and the JSON Schema from it.",
				When: "For each collector.",
			},
			{
				Kind: kindBuild,
				Name: "builtinCollectors",
				Does: "Registers the collector, built with Key.NewWith(src), in pkg/gohai/builtins.gen.go, which go generate writes from Facts. Do not edit it by hand.",
				When: "For each built-in collector. gohai collector list then shows it, and gohai collector get shows what it reads on each platform.",
			},
			{
				Kind: kindExtension,
				Name: "extension",
				Does: "A collector that a module outside gohai owns, with a name such as acme.raid. collector.New makes it, as it makes a built-in. It has no Facts field and no line in builtinCollectors.",
				When: "For a fact that only one program needs. gohai extension spec get prints the parts of an extension.",
			},
			{
				Kind: kindNotYet,
				Name: "A collector that changes the host",
				Does: "gohai only reads. A collector that writes a file, a setting or a service of the host is not a collector of gohai.",
				When: stopAndTell + " A change of a host is a behavior of osapi.",
			},
			{
				Kind: kindNotYet,
				Name: "A collector that watches the host",
				Does: "Collect reads the host one time and returns. A collector that streams each change of the host, such as the events of a service, has no part here.",
				When: stopAndTell,
			},
			{
				Kind: kindNotYet,
				Name: "A collector of Windows",
				Does: "A collector has variants for Linux and macOS. On another platform, such as Windows, its stub returns the unsupported result, and gohai collector get lists no reads of it.",
				When: stopAndTell,
			},
		},
	}
}
