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

package catalog

// Term is one part of writing a collector: its name, what it does, and when
// to use it.
type Term struct {
	Name string `json:"name"`
	Does string `json:"does"`
	When string `json:"when"`
}

// Terms are the parts of a collector, which gohai collector spec get
// prints. Read them before you write a collector, then check the
// result with gohai collector validate.
func Terms() []Term {
	return []Term{
		{
			Name: "Name() string",
			Does: "Names the collector and the key of its facts, such as kernel_modules.",
			When: "Always. It is also the JSON name of its field of gohai.Facts.",
		},
		{
			Name: "Category() collector.Category",
			Does: "Puts the collector in a group, one of the collector.Category constants, that --category enables at once.",
			When: "Always.",
		},
		{
			Name: "DefaultEnabled() bool",
			Does: "Runs the collector with no --collector flag when true.",
			When: "False for a collector that is slow, needs privilege, or returns a lot, such as the full package list.",
		},
		{
			Name: "Dependencies() []string",
			Does: "Runs the named collectors first. Collect reads their facts with collector.GetDep.",
			When: "When the collector builds on the facts of another, such as a cloud collector on dmi.",
		},
		{
			Name: "Collect(ctx, prior) (any, error)",
			Does: "Reads the host and returns the collector's typed facts, or nil when the host does not have them.",
			When: "Always. Return an error only for a failure, not for a fact that the host does not have.",
		},
		{
			Name: "NewWith(src source.Sources)",
			Does: "Builds the collector on a host of the caller's: its files, its commands, its clock, its family, its resolver and, for a cloud collector, the transport of its metadata reads. wire.Wire puts each source in the field of its type.",
			When: "For each collector. A test, or a program such as osapi, gives it a fake host. Read every file and run every command through src, never through os or os/exec.",
		},
		{
			Name: "New()",
			Does: "Builds the collector on the real host.",
			When: "For each collector.",
		},
		{
			Name: "Facts field",
			Does: "A field of gohai.Facts in pkg/gohai/facts.go whose JSON name is the collector's name. just generate writes the collector list, Facts.set and the JSON Schema from it.",
			When: "For each collector.",
		},
		{
			Name: "builtinCollectors",
			Does: "Registers the collector, built with NewWith(src), in pkg/gohai/builtins.gen.go, which go generate writes from Facts. Do not edit it by hand.",
			When: "For each built-in collector. gohai collector list then shows it, and gohai collector get shows what it reads on each platform.",
		},
		{
			Name: "collector.New(name, category, collect, opts...)",
			Does: "Makes an extension, a collector of a program that uses gohai, whose fact is a T. collect is a func(ctx, src source.Sources, prior) (*T, error), which reads the host only through src. collector.OptIn and collector.DependsOn change its default and its dependencies. Its From reads the fact back as a *T from the facts of a run or from their JSON.",
			When: "For a collector that is not built in to gohai, such as one that a program ships with no source. The name is <vendor>.<name> in lower case. It has no Facts field and no line in builtinCollectors.",
		},
		{
			Name: "gohai.WithExtension(e)",
			Does: "Registers the extension e next to the built-ins, for gohai.New. Its fact is in the JSON of the facts under its name.",
			When: "In the program that uses the extension. Check its facts with validate.JSON and validate.WithExtensionSchemas, and write its schema with validate.WriteExtensionSchema for gohai validate --extension-schemas.",
		},
	}
}
