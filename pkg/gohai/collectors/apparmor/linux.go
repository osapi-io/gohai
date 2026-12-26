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

package apparmor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/avfs/avfs"
	"github.com/avfs/avfs/vfs/osfs"

	"github.com/osapi-io/gohai/pkg/gohai/collector"
)

// linux collects AppArmor status on Linux hosts. FS provides file access
// (production: real OS FS; tests: avfs memfs).
type linux struct {
	base
	FS avfs.VFS
}

// newLinux returns a Linux variant wired to the real OS filesystem.
func newLinux() *linux {
	return &linux{FS: osfs.NewWithNoIdm()}
}

// ContentReads are what l reads on a host with content, past what it reads
// on the empty host: the loaded profiles, when AppArmor is on.
func (l *linux) ContentReads(
	string,
) collector.Reads {
	return collector.Reads{Files: []string{profilesPath}}
}

// The files of AppArmor. The module has its enabled switch when AppArmor
// is built in, "Y" when it is on. securityfs lists each loaded profile on
// a line, as "name (mode)".
const (
	enabledPath  = "/sys/module/apparmor/parameters/enabled"
	profilesPath = "/sys/kernel/security/apparmor/profiles"
)

// Collect gathers the status of AppArmor and its loaded profiles. A run
// that is not root cannot read the profiles, and a host with no securityfs
// mounted, such as a container, has no list of them: both have none.
func (l *linux) Collect(
	_ context.Context,
	_ collector.PriorResults,
) (any, error) {
	info := &Info{Status: "disabled"}
	enabled, err := l.FS.ReadFile(enabledPath)
	switch {
	case collector.Absent(err):
		return info, nil
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", enabledPath, err)
	case strings.TrimSpace(string(enabled)) != "Y":
		return info, nil
	}
	info.Status = "enabled"
	data, err := l.FS.ReadFile(profilesPath)
	switch {
	case collector.Absent(err) || errors.Is(err, fs.ErrPermission):
		return info, nil
	case err != nil:
		return info, fmt.Errorf("read %s: %w", profilesPath, err)
	}
	info.Profiles = parseProfiles(string(data))

	return info, nil
}

// parseProfiles are the profiles of the list of securityfs. A line with
// no mode, which no kernel writes, has an empty mode.
func parseProfiles(
	data string,
) []Profile {
	var profiles []Profile
	for line := range strings.Lines(data) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		p := Profile{Name: line}
		if i := strings.LastIndex(line, " ("); i > 0 && strings.HasSuffix(line, ")") {
			p = Profile{Name: line[:i], Mode: line[i+2 : len(line)-1]}
		}
		profiles = append(profiles, p)
	}

	return profiles
}
