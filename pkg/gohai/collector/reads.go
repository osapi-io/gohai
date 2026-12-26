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

// Reads is what a collector reads on a host of one platform: files and
// directories, and commands with their arguments. A file that starts with
// ~/ is a path in the home of each user that the host lists, such as with
// getent passwd on Linux or dscl on macOS, wherever the home is: the home
// of a service user is not under /home.
type Reads struct {
	// Files are the files and the directories.
	Files []string
	// Commands are the commands, each with its arguments.
	Commands []string
}

// ContentReader is a collector that reads more on a host with content than
// on the empty host where gohai collector list measures its reads, such as
// a program that it runs only after it finds the CPUs. The list adds the
// ContentReads of each platform to the reads that it measures. A program
// that builds a policy from the list, such as the agent of osapi, then
// allows each read. The collector of an extension gets them from the
// option ContentReads.
type ContentReader interface {
	// ContentReads are the reads past those of the empty host, on a host
	// of platform, as family.Detect names it: debian, rhel or darwin.
	ContentReads(platform string) Reads
}
