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

import (
	"fmt"
	"strings"
)

// The kind of the last section of each Spec: what gohai does not support
// yet, and that an agent stops at.
const (
	kindNotYet  = "not-yet"
	titleNotYet = "Not supported yet"
	// stopAndTell is the When of each term of kindNotYet.
	stopAndTell = "Stop, and tell the person what is missing. Do not build around it."
)

// Term is one part of what a group describes: how it is written, what it
// does, and when to use it.
type Term struct {
	// Kind groups the term, as one of the Spec's Kinds names it.
	Kind string `json:"kind"`
	// Name is how the term is written, such as collector.OptIn().
	Name string `json:"name"`
	// Does is what the term does.
	Does string `json:"does"`
	// When is when to use it.
	When string `json:"when"`
}

// Kind is a group of terms, with the title that spec get prints above it.
type Kind struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

// Spec is every term of a group, in kinds.
type Spec struct {
	Kinds []Kind `json:"kinds"`
	Terms []Term `json:"terms"`
}

// Section is one kind of a Spec and its terms, as spec get prints them.
type Section struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Terms []Term `json:"terms"`
}

// Of are the terms of kind, in order.
func (s Spec) Of(
	kind string,
) []Term {
	var out []Term
	for _, t := range s.Terms {
		if t.Kind == kind {
			out = append(out, t)
		}
	}

	return out
}

// Sections are the kinds of s in order, each with its terms.
func (s Spec) Sections() []Section {
	out := make([]Section, 0, len(s.Kinds))
	for _, k := range s.Kinds {
		out = append(out, Section{Kind: k.Kind, Title: k.Title, Terms: s.Of(k.Kind)})
	}

	return out
}

// Check is one rule that a validate command applies: what is required, and
// how to fix what breaks it.
type Check struct {
	// Rule is the name that a problem reports.
	Rule string `json:"rule"`
	// Requires is what must be true.
	Requires string `json:"requires"`
	// Fix is how to fix what breaks the rule.
	Fix string `json:"fix"`
}

// Checks are the rules of a validate command, in order.
type Checks []Check

// Requires is what rule requires, or "" for a rule that has no check.
func (c Checks) Requires(
	rule string,
) string {
	for _, k := range c {
		if k.Rule == rule {
			return k.Requires
		}
	}

	return ""
}

// Fix is the fix of rule, or "" for a rule that has no check.
func (c Checks) Fix(
	rule string,
) string {
	for _, k := range c {
		if k.Rule == rule {
			return k.Fix
		}
	}

	return ""
}

// Help is the list of the checks for the help of a validate command, one
// item for each rule.
func (c Checks) Help() string {
	var sb strings.Builder
	for _, k := range c {
		fmt.Fprintf(&sb, "- `%s`: %s Fix: %s\n", k.Rule, k.Requires, k.Fix)
	}

	return sb.String()
}
