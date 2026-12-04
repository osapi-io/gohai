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

package gohai

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/family"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// The rules of an extension that CheckExtensions checks, by the name that a
// problem reports.
const (
	RuleExtensionName       = "name"
	RuleExtensionCategory   = "category"
	RuleExtensionCollect    = "collect"
	RuleExtensionDependency = "dependency"
	RuleExtensionFact       = "fact"
)

// ExtensionRule is one rule of an extension: what it requires, and how to
// fix an extension that breaks it.
type ExtensionRule struct {
	Rule     string `json:"rule"`
	Requires string `json:"requires"`
	Fix      string `json:"fix"`
}

// ExtensionRules are the rules that CheckExtensions checks, which
// gohai extension validate prints.
func ExtensionRules() []ExtensionRule {
	return []ExtensionRule{
		{
			Rule:     RuleExtensionName,
			Requires: "The name is <vendor>.<name> in lower case, such as acme.raid, and no two extensions have one name.",
			Fix:      "Give collector.New a name of your organization, a dot and the fact, such as acme.raid.",
		},
		{
			Rule:     RuleExtensionCategory,
			Requires: "The category is one of the collector.Category constants.",
			Fix:      "Give collector.New one of the collector.Category constants, such as collector.CategoryHardware.",
		},
		{
			Rule:     RuleExtensionCollect,
			Requires: "The extension has a collect function.",
			Fix:      "Give collector.New the function that reads the fact.",
		},
		{
			Rule:     RuleExtensionDependency,
			Requires: "Each dependency is a built-in collector or another extension, not the extension itself, and the dependencies make no cycle.",
			Fix:      "Name a collector that gohai collector list or gohai extension list shows in collector.DependsOn, or remove the dependency.",
		},
		{
			Rule:     RuleExtensionFact,
			Requires: "The fact is a struct, and each exported field has a JSON name in its json tag, not -: From gives the fact after a JSON round trip.",
			Fix:      "Give each exported field of the fact a tag such as json:\"disks\", and keep a value that JSON cannot hold out of the fact.",
		},
	}
}

// ExtensionProblem is a rule that an extension breaks.
type ExtensionProblem struct {
	Extension string `json:"extension"`
	Rule      string `json:"rule"`
	Message   string `json:"message"`
	Fix       string `json:"fix"`
}

// CheckExtensions are the rules of ExtensionRules that exts break, in the
// order of exts and of the rules, or nil. A dependency can be a built-in
// collector, one of exts, or an extension that Register got. gohai.New
// refuses an extension that breaks one of the rules but the fact rule, and
// the fact rule finds a fact that From would not give back as it was.
func CheckExtensions(
	exts ...collector.Extension,
) []ExtensionProblem {
	fix := map[string]string{}
	for _, r := range ExtensionRules() {
		fix[r.Rule] = r.Fix
	}
	var out []ExtensionProblem
	add := func(
		name string,
		rule string,
		format string,
		args ...any,
	) {
		out = append(out, ExtensionProblem{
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
	for _, c := range builtinCollectors(src) {
		known[c.Name()] = true
	}
	deps := map[string][]string{}
	count := map[string]int{}
	var valid []collector.Extension
	for _, e := range append(Extensions(), exts...) {
		if e == nil || reflect.ValueOf(e).IsNil() {
			continue
		}
		known[e.Name()] = true
		deps[e.Name()] = e.NewWith(src).Dependencies()
	}
	for _, e := range exts {
		if e == nil || reflect.ValueOf(e).IsNil() {
			add("", RuleExtensionCollect, "an extension is nil, not the result of collector.New.")

			continue
		}
		count[e.Name()]++
		valid = append(valid, e)
	}

	for _, e := range valid {
		name := e.Name()
		c := e.NewWith(src)
		if !collector.IsExtensionName(name) {
			add(name, RuleExtensionName, "the name %q is not <vendor>.<name> in lower case.", name)
		}
		if count[name] > 1 {
			add(name, RuleExtensionName, "%d extensions have the name %s.", count[name], name)
			count[name] = 0
		}
		if !slices.Contains(collector.Categories(), c.Category()) {
			add(
				name,
				RuleExtensionCategory,
				"the category %q is not one of the collector.Category constants.",
				c.Category(),
			)
		}
		if v, ok := c.(interface{ Validate() error }); ok && v.Validate() != nil {
			add(name, RuleExtensionCollect, "the extension has no collect function.")
		}
		for _, d := range c.Dependencies() {
			switch {
			case d == name:
				add(name, RuleExtensionDependency, "the extension depends on itself.")
			case !known[d]:
				add(
					name,
					RuleExtensionDependency,
					"the dependency %q is not a collector or an extension.",
					d,
				)
			}
		}
		if cycle := cycleFrom(name, deps); cycle != nil {
			add(
				name,
				RuleExtensionDependency,
				"the dependencies make a cycle: %s.",
				strings.Join(cycle, " -> "),
			)
		}
		for _, m := range factProblems(e.FactType()) {
			add(name, RuleExtensionFact, "%s", m)
		}
	}

	return out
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
// not a struct, and each exported field with no JSON name.
func factProblems(
	t reflect.Type,
) []string {
	if t.Kind() != reflect.Struct {
		return []string{fmt.Sprintf("the fact %s is a %s, not a struct.", t, t.Kind())}
	}
	var out []string
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch name {
		case "":
			out = append(
				out,
				fmt.Sprintf("the field %s of %s has no JSON name in its json tag.", f.Name, t),
			)
		case "-":
			out = append(
				out,
				fmt.Sprintf(
					"the field %s of %s has the tag json:\"-\", so From gives it empty.",
					f.Name,
					t,
				),
			)
		}
	}

	return out
}
