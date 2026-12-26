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

package extensiontest

import (
	"encoding"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/osapi-io/gohai/internal/jsonfields"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/internal/factschema"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// gohaiExtensions is gohai.Extensions.
var gohaiExtensions = gohai.Extensions

// registeredFn is gohai.Extensions, which a test replaces.
var registeredFn = gohaiExtensions

// The rules of an extension that Problems checks, by the name that a
// problem reports.
const (
	RuleName       = "name"
	RuleCategory   = "category"
	RuleCollect    = "collect"
	RuleDependency = "dependency"
	RuleFact       = "fact"
	RuleDoc        = "doc"
	RulePrivilege  = "privilege"
	RuleReads      = "reads"
)

// Rule is one rule of an extension: what it requires, and how to
// fix an extension that breaks it.
type Rule struct {
	Rule     string `json:"rule"`
	Requires string `json:"requires"`
	Fix      string `json:"fix"`
}

// Rules are the rules that Problems checks, which
// gohai extension validate prints.
func Rules() []Rule {
	return []Rule{
		{
			Rule:     RuleName,
			Requires: "The name is <vendor>.<name> in lower case, such as acme.raid, and no two extensions have one name.",
			Fix:      "Give collector.New a name of your organization, a dot and the fact, such as acme.raid.",
		},
		{
			Rule:     RuleCategory,
			Requires: "The category is one of the collector.Category constants.",
			Fix:      "Give collector.New one of the collector.Category constants, such as collector.CategoryHardware.",
		},
		{
			Rule:     RuleCollect,
			Requires: "The extension has a collect function.",
			Fix:      "Give collector.New the function that reads the fact.",
		},
		{
			Rule:     RuleDependency,
			Requires: "Each dependency is a built-in collector or another extension, not the extension itself, and the dependencies make no cycle.",
			Fix:      "Name a collector that gohai collector list or gohai extension list shows in collector.DependsOn, or remove the dependency.",
		},
		{
			Rule:     RulePrivilege,
			Requires: "The extension says what it reads that only root can read, and what a run that is not root gives, or that it reads nothing that only root can read.",
			Fix:      "Give collector.New the option collector.Unprivileged() or collector.Privileged(needs, without, status). Run the extension as a user that is not root to find what it lacks.",
		},
		{
			Rule:     RuleReads,
			Requires: "Each read that collector.ContentReads gives for debian, rhel and darwin is one that a policy can allow. A file is a clean absolute path below /, or a path in the home of each user that starts with ~/. It has no white space and none of the characters " + policyRefused + ", thus no pattern such as * and no placeholder such as <device>: a policy allows the file and each path below it. A command starts with the name of its program, such as mdadm, with no / and none of those characters: a policy allows the program by its name. An argument can be a placeholder, such as mdadm --detail <device>. A read that gohai extension get shows already can be in the list too.",
			Fix:      "Give collector.ContentReads a function that returns, for each platform, the directory that holds the files, such as /sys/block, and each command as the name of its program and its arguments, such as mdadm --detail <device>.",
		},
		{
			Rule:     RulePanic,
			Requires: "The code of the extension that is not a test calls no panic and no helper that panics, such as regexp.MustCompile. go test checks the code with extensiontest.Check.",
			Fix:      "Return an error from collect. Handle the error of a Compile or a Parse, or compile a pattern in a test.",
		},
		{
			Rule:     RuleHost,
			Requires: "The code of the extension that is not a test reads the host only through src, so that a test can give it a fake host. go test checks the code with extensiontest.Check, which finds these: " + HostReads() + ".",
			Fix:      "Read a file through src.FS, run a command through src.Exec, send a request through src.HTTP, look a name up through src.Resolver, and read the clock through src.Now.",
		},
		{
			Rule:     RuleFact,
			Requires: "The fact is a struct that has a JSON Schema, and each exported field, also in a nested struct, has a json tag that is not json:\"-\": From gives the fact after a JSON round trip.",
			Fix:      "Give each exported field of the fact a tag such as json:\"disks\", and keep a value that JSON cannot hold out of the fact.",
		},
		{
			Rule:     RuleDoc,
			Requires: "Each field of the fact that gohai extension get lists, each key of the JSON of the fact, has a doc tag that tells what it holds. gohai extension get gives the doc of each field, for a program that shows the fields. A field of an embedded struct with no JSON name is a field of the fact. The doc is a tag, not a comment, because the binary has no comments.",
			Fix:      "Give each exported field of the fact a tag such as doc:\"The number of disks in the array.\", after its json tag.",
		},
	}
}

// Problem is a rule that an extension breaks.
type Problem struct {
	// Extension is the name of the extension, for a rule of an extension.
	Extension string `json:"extension"`
	// Position is the file, line and column of the code, for a rule of the
	// code, such as raid.go:12:2.
	Position string `json:"position,omitempty"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	Fix      string `json:"fix"`
}

// Problems are the rules of Rules that exts break, in the
// order of exts and of the rules, or nil. A dependency can be a built-in
// collector, one of exts, or an extension that Register got. gohai.New
// refuses an extension that breaks the name, category, collect or
// dependency rule. The fact rule finds a fact that From would not give back
// as it was, and the doc rule a field of the fact with no doc tag.
func Problems(
	exts ...collector.Extension,
) []Problem {
	fix := map[string]string{}
	for _, r := range Rules() {
		fix[r.Rule] = r.Fix
	}
	var out []Problem
	add := func(
		name string,
		rule string,
		format string,
		args ...any,
	) {
		out = append(out, Problem{
			Extension: name,
			Rule:      rule,
			Message:   fmt.Sprintf(format, args...),
			Fix:       fix[rule],
		})
	}

	// Each collector reads the empty source of one family, so the check
	// reads nothing from the host.
	src := source.Sources{Family: family.Debian}
	known := map[string]bool{}
	for _, n := range gohai.BuiltinNames() {
		known[n] = true
	}
	deps := map[string][]string{}
	count := map[string]int{}
	var valid []collector.Extension
	for _, e := range append(registeredFn(), exts...) {
		if e == nil || reflect.ValueOf(e).IsNil() {
			continue
		}
		known[e.Name()] = true
		deps[e.Name()] = e.NewWith(src).Dependencies()
	}
	for _, e := range exts {
		if e == nil || reflect.ValueOf(e).IsNil() {
			add("", RuleCollect, "an extension is nil, not the result of collector.New.")

			continue
		}
		count[e.Name()]++
		valid = append(valid, e)
	}

	for _, e := range valid {
		name := e.Name()
		c := e.NewWith(src)
		if !collector.IsExtensionName(name) {
			add(name, RuleName, "the name %q is not <vendor>.<name> in lower case.", name)
		}
		if count[name] > 1 {
			add(name, RuleName, "%d extensions have the name %s.", count[name], name)
			count[name] = 0
		}
		if !slices.Contains(collector.Categories(), c.Category()) {
			add(
				name,
				RuleCategory,
				"the category %q is not one of the collector.Category constants.",
				c.Category(),
			)
		}
		if msg := c.Privilege().Problem(); msg != "" {
			add(name, RulePrivilege, "%s", msg)
		}
		if cr, ok := c.(collector.ContentReader); ok {
			for _, m := range readProblems(cr) {
				add(name, RuleReads, "%s", m)
			}
		}
		if v, ok := c.(interface{ Validate() error }); ok && v.Validate() != nil {
			add(name, RuleCollect, "the extension has no collect function.")
		}
		for _, d := range c.Dependencies() {
			switch {
			case d == name:
				add(name, RuleDependency, "the extension depends on itself.")
			case !known[d]:
				add(
					name,
					RuleDependency,
					"the dependency %q is not a collector or an extension.",
					d,
				)
			}
		}
		if cycle := cycleFrom(name, deps); cycle != nil {
			add(
				name,
				RuleDependency,
				"the dependencies make a cycle: %s.",
				strings.Join(cycle, " -> "),
			)
		}
		for _, m := range factProblems(e.FactType()) {
			add(name, RuleFact, "%s", m)
		}
		for _, m := range docProblems(e.FactType()) {
			add(name, RuleDoc, "%s", m)
		}
		// gohai validate builds this schema in a binary with the extension.
		if _, err := factschema.Extension(name, e.FactType()); err != nil {
			add(name, RuleFact, "%v.", err)
		}
	}

	return out
}

// readProblems are the problems of the reads that c declares for a host
// with content of each platform: a file that a policy cannot allow, a
// command that does not start with the name of its program, and a panic of
// the function of the author.
func readProblems(
	c collector.ContentReader,
) []string {
	var out []string
	for _, platform := range family.Listed() {
		r, err := contentReads(c, platform)
		if err != nil {
			out = append(
				out,
				fmt.Sprintf("collector.ContentReads panicked on %s: %v.", platform, err),
			)

			continue
		}
		for _, f := range r.Files {
			if !isPolicyPath(f) {
				out = append(out, fmt.Sprintf(
					"the file %q of %s is not a clean absolute path below /, or a path that starts with ~/, with no white space and none of the characters "+policyRefused+".",
					f,
					platform,
				))
			}
		}
		for _, cmd := range r.Commands {
			if !isProgramCommand(cmd) {
				out = append(out, fmt.Sprintf(
					"the command %q of %s does not start with the name of its program, with no / and none of the characters "+policyRefused+".",
					cmd,
					platform,
				))
			}
		}
	}

	return out
}

// contentReads are the ContentReads of c for platform, or the panic of the
// function of the author as an error.
func contentReads(
	c collector.ContentReader,
	platform string,
) (r collector.Reads, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%v", v)
		}
	}()

	return c.ContentReads(platform), nil
}

// policyRefused are the characters that a read of a policy cannot have: a
// pattern, a placeholder, and the characters that the AppArmor profile of
// osapi refuses, which stop the whole profile: ", ^, ",", ! and \, its
// escape character.
const policyRefused = `"*?[]{}<>^,!\`

// isPolicyPath reports whether f is a file that a policy can allow: a clean
// absolute path below /, or such a path in the home of each user after ~,
// with no white space and no character of policyRefused. osapi allows the path
// and each path below it, and takes the path as it is, not as a pattern.
func isPolicyPath(
	f string,
) bool {
	p := f
	if rest, ok := strings.CutPrefix(f, "~/"); ok {
		p = "/" + rest
	}

	return p != "/" && path.IsAbs(p) && path.Clean(p) == p && isPolicyWord(p)
}

// isProgramCommand reports whether cmd starts with the name of a program,
// with no space before it or at the end: osapi allows its first word as a
// program that it runs by name, from the directories of the programs of
// the host. Thus a path, a pattern such as * and a placeholder are not a
// name. An argument can be a placeholder, such as <device>.
func isProgramCommand(
	cmd string,
) bool {
	fields := strings.Fields(cmd)

	return len(fields) > 0 && strings.TrimSpace(cmd) == cmd &&
		!strings.Contains(fields[0], "/") && isPolicyWord(fields[0])
}

// isPolicyWord reports whether s has no white space and no character of
// policyRefused.
func isPolicyWord(
	s string,
) bool {
	return !strings.ContainsFunc(s, unicode.IsSpace) && !strings.ContainsAny(s, policyRefused)
}

// cycleFrom is a path of dependencies from name back to name, through
// other extensions, or nil. A dependency on itself is not a cycle here: the
// dependency rule reports it alone.
func cycleFrom(
	name string,
	deps map[string][]string,
) []string {
	seen := map[string]bool{}
	var walk func(string, []string) []string
	walk = func(at string, path []string) []string {
		for _, d := range deps[at] {
			if d == name && at != name {
				return append(path, d)
			}
			if d == at || seen[d] {
				continue
			}
			seen[d] = true
			if found := walk(d, append(path, d)); found != nil {
				return found
			}
		}

		return nil
	}

	return walk(name, []string{name})
}

// factProblems are the problems of t, the type of a fact: a type that is
// not a struct, and each exported field, also in a nested type, that From
// would not give back as it was.
func factProblems(
	t reflect.Type,
) []string {
	if t.Kind() != reflect.Struct {
		return []string{fmt.Sprintf("the fact %s is a %s, not a struct.", t, t.Kind())}
	}

	return fieldProblems(t, map[reflect.Type]bool{})
}

// docProblems are the fields of t, the type of a fact, that have no doc tag:
// each field that gohai extension get lists, the fields of the JSON of t as
// encoding/json encodes them. A fact that is not a struct has no fields to
// list.
func docProblems(
	t reflect.Type,
) []string {
	if t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for _, f := range jsonfields.Of(t) {
		if strings.TrimSpace(f.Field.Tag.Get("doc")) == "" {
			out = append(
				out,
				fmt.Sprintf("the field %s of %s has no doc tag.", f.Field.Name, f.Struct),
			)
		}
	}

	return out
}

// marshaler and textMarshaler are the interfaces of a type that makes its
// own JSON, whose fields the rule does not read.
var (
	marshaler     = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

// fieldProblems are the problems of the exported fields of t, a struct, and
// of the structs that its fields hold: in a pointer, a slice, an array or a
// map. seen stops a type that holds itself.
func fieldProblems(
	t reflect.Type,
	seen map[reflect.Type]bool,
) []string {
	if seen[t] {
		return nil
	}
	seen[t] = true
	var out []string
	for i := range t.NumField() {
		f := t.Field(i)
		tag, hasTag := f.Tag.Lookup("json")
		name, _, _ := strings.Cut(tag, ",")
		// encoding/json puts the fields of an embedded struct with no JSON
		// name in the fact itself, so the rule reads them as fields of t.
		if f.Anonymous && name == "" {
			if inner := structOf(f.Type); inner != nil {
				out = append(out, fieldProblems(inner, seen)...)

				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		switch {
		case name == "-" && !strings.Contains(tag, ","):
			out = append(
				out,
				fmt.Sprintf(
					"the field %s of %s has the tag json:\"-\", so From gives it empty.",
					f.Name,
					t,
				),
			)

			continue
		case !hasTag:
			out = append(
				out,
				fmt.Sprintf(
					"the field %s of %s has no json tag, so its JSON name is the Go name %s.",
					f.Name,
					t,
					f.Name,
				),
			)
		}
		if inner := structOf(f.Type); inner != nil {
			out = append(out, fieldProblems(inner, seen)...)
		}
	}

	return out
}

// structOf is the struct that t holds, through pointers, slices, arrays
// and the values of maps, or nil: for a type that is not a struct, and for
// a struct that makes its own JSON, such as time.Time.
func structOf(
	t reflect.Type,
) reflect.Type {
	for {
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
			t = t.Elem()

			continue
		case reflect.Struct:
			if t.Implements(marshaler) || reflect.PointerTo(t).Implements(marshaler) ||
				t.Implements(textMarshaler) || reflect.PointerTo(t).Implements(textMarshaler) {
				return nil
			}

			return t
		default:
			return nil
		}
	}
}
