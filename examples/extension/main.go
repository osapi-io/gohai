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

// A gohai binary of your own, with your extensions. It has each command of
// gohai, and each command has the extension: collect runs it and has its
// --collector.example.motd flag, collector list, get and validate show and
// check it, schema prints the schema of its fact, and validate checks it.
//
//	go run . collect --pretty
//	go run . collect --no-defaults --collector.example.motd
//	go run . collector get --name example.motd
//	go run . collect | go run . validate
package main

import (
	"os"

	"example.com/extension/motd"

	"github.com/osapi-io/gohai/pkg/gohai/cli"
)

func main() {
	os.Exit(cli.Run(os.Args, cli.WithExtension(motd.New())))
}
