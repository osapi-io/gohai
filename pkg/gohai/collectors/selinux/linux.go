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

package selinux

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// linux collects SELinux status on Linux hosts. FS provides file
// access (production: real OS FS; tests: avfs memfs). Exec runs
// sestatus (production: real executor; tests: gomock mock).
type linux struct {
	base

	FS   avfs.VFS
	Exec source.Runner
}

// ContentReads are what l reads on a host with content, past what it reads
// on the empty host: the modules of the policy in /var/lib/selinux, and
// sestatus.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{
		Files: []string{
			"/var/lib/selinux",
		},
		Commands: []string{
			"sestatus",
		},
	}
}

// newLinux returns a Linux variant wired to the real OS filesystem and
// the production Executor.
func newLinux() *linux {
	return &linux{
		FS:   osfs.NewWithNoIdm(),
		Exec: source.Commands(),
	}
}

// enforcePath is selinuxfs's enforcing switch: present when the running
// kernel has SELinux on, with "1" for enforcing and "0" for permissive.
const enforcePath = "/sys/fs/selinux/enforce"

// Collect gathers SELinux status. The running kernel decides Status and
// CurrentMode: SELinux is enabled when selinuxfs has its enforce file,
// whatever /etc/selinux/config says, and disabled when it has none.
// /etc/selinux/config gives the configured mode and the policy, and
// sestatus, when it is installed, gives the rest. A sestatus that is
// installed and fails is an error.
func (l *linux) Collect(
	ctx context.Context,
	_ collector.PriorResults,
) (any, error) {
	info := &Info{Status: "disabled"}
	info.ConfigMode, info.LoadedPolicyName = parseConfigFile(l.FS)

	enforce, err := l.FS.ReadFile(enforcePath)
	switch {
	case err == nil:
		info.Status = "enabled"
		info.CurrentMode = "permissive"
		if strings.TrimSpace(string(enforce)) == "1" {
			info.CurrentMode = "enforcing"
		}
	case collector.Absent(err):
		return info, nil
	default:
		return nil, fmt.Errorf("read %s: %w", enforcePath, err)
	}

	out, err := l.Exec.Execute(ctx, "sestatus")
	switch {
	case err == nil:
		parseSestatus(out, info)
	case !collector.Absent(err):
		return info, fmt.Errorf("sestatus: %w", err)
	}
	info.Modules, err = l.modules(info.LoadedPolicyName)

	return info, err
}

// moduleStore is the store of the modules of a policy: a directory for
// each priority, such as 100 and 400, with a directory for each module. The
// store also has a directory "disabled", which is not a priority.
const moduleStore = "/var/lib/selinux/%s/active/modules"

// modules are the names of the modules in the store of policy, sorted, each
// once. A policy with no name is the targeted policy. A store that is not
// there, or that the run cannot read, has none, and a priority that is not a
// directory is skipped.
func (l *linux) modules(
	policy string,
) ([]string, error) {
	if policy == "" {
		policy = "targeted"
	}
	store := fmt.Sprintf(moduleStore, policy)
	prios, err := l.FS.ReadDir(store)
	switch {
	case collector.Absent(err) || errors.Is(err, fs.ErrPermission):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", store, err)
	}
	var names []string
	for _, p := range prios {
		if strings.Trim(p.Name(), "0123456789") != "" {
			continue
		}
		mods, err := l.FS.ReadDir(store + "/" + p.Name())
		if err != nil {
			continue
		}
		for _, m := range mods {
			if !slices.Contains(names, m.Name()) {
				names = append(names, m.Name())
			}
		}
	}
	slices.Sort(names)

	return names, nil
}
