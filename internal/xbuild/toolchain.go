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

package xbuild

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// toolchain runs the go command for a build. It is not source.Commands:
// that runner stops a command after source.CommandTimeout, for the reads of
// a collector, and a build takes longer.
type toolchain struct{}

// Toolchain is the source.Runner that Build runs the go command with. A
// command has no timeout but ctx, and runs with GOWORK=off and an empty
// GOFLAGS, so that a go.work or a GOFLAGS of the user, such as
// -mod=vendor, does not change the build of the new module.
func Toolchain() source.Runner {
	return toolchain{}
}

// Execute runs name with args, and returns its stdout. On a failure the
// error has its stderr, which tells what the go command could not do.
func (toolchain) Execute(
	ctx context.Context,
	name string,
	args ...string,
) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return stdout.Bytes(), fmt.Errorf("exec %s: %w: %s", name, err, msg)
		}

		return stdout.Bytes(), fmt.Errorf("exec %s: %w", name, err)
	}

	return stdout.Bytes(), nil
}
