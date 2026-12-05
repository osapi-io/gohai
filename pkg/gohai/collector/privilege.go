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

package collector

import "slices"

// Privilege is what a collector reads that only root can read, and what
// it gives in a run that is not root. Each collector declares one, and
// gohai collector validate and gohai extension validate refuse a collector
// that does not. A program that runs gohai as a user that is not root,
// such as the agent of osapi, reads it to tell which facts that run cannot
// have.
type Privilege struct {
	// None is true for a collector that reads nothing that only root can
	// read.
	None bool `json:"none,omitempty"`
	// Needs is what the collector reads that only root can read, such as
	// /etc/shadow.
	Needs string `json:"needs,omitempty"`
	// Without is what the facts of a run that is not root lack, such as
	// the locked state of each account.
	Without string `json:"without,omitempty"`
	// Status is the status of a run that is not root: StatusOK when the
	// collector leaves the fields of Without empty, StatusPartial,
	// StatusFailed, or StatusAbsent when it gives no fact.
	Status Status `json:"status,omitempty"`
}

// NoPrivilege is the Privilege of a collector that reads nothing that
// only root can read.
func NoPrivilege() Privilege {
	return Privilege{None: true}
}

// NeedsPrivilege is the Privilege of a collector that reads what only
// root can read: needs is what it reads, without is what a run that is not
// root lacks, and status is the status of that run.
func NeedsPrivilege(
	needs string,
	without string,
	status Status,
) Privilege {
	return Privilege{Needs: needs, Without: without, Status: status}
}

// Problem is what is wrong with p, or "" when p is complete: a Privilege
// is either NoPrivilege, or has Needs, Without and one of the statuses.
func (p Privilege) Problem() string {
	if p.None {
		if p.Needs != "" || p.Without != "" || p.Status != "" {
			return "it says that it needs no privilege, and also what it needs."
		}

		return ""
	}
	switch {
	case p.Needs == "" && p.Without == "" && p.Status == "":
		return "it does not say what it needs privilege for."
	case p.Needs == "":
		return "it does not say what it reads that only root can read."
	case p.Without == "":
		return "it does not say what a run that is not root lacks."
	case !slices.Contains(
		[]Status{StatusOK, StatusPartial, StatusFailed, StatusAbsent},
		p.Status,
	):
		return "the status of a run that is not root is not ok, partial, failed or absent."
	}

	return ""
}
