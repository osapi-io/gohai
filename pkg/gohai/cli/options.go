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

package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/osapi-io/gohai/pkg/gohai"
)

// Option changes the CLI that Run or Execute builds.
type Option func(*config)

// config is what the options set.
type config struct {
	// gohai are the gohai options that each command gives to gohai: one
	// WithExtension for each extension.
	gohai []gohai.Option
}

// WithExtension adds the extension c to each command, as
// gohai.WithExtension adds it to gohai. collect has its --collector and
// --no-collector flags and its --category, collector list, get and validate
// show it and check it, and validate checks its fact against the schema of
// its type. A program that builds its own gohai binary gives one for each
// extension:
//
//	os.Exit(cli.Run(os.Args, cli.WithExtension(raid.New())))
func WithExtension(
	c gohai.ExtensionCollector,
) Option {
	return func(cfg *config) {
		cfg.gohai = append(cfg.gohai, gohai.WithExtension(c))
	}
}

// newConfig is the config that opts set.
func newConfig(
	opts []Option,
) config {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}

	return cfg
}

// Run runs the gohai CLI on the process's streams with args, the process's
// arguments with the binary's name first, as os.Args has them, and returns
// the exit code. An interrupt or SIGTERM cancels the context of the command.
func Run(
	args []string,
	opts ...Option,
) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(args) > 0 {
		args = args[1:]
	}

	return Execute(ctx, args, os.Stdin, os.Stdout, os.Stderr, opts...)
}
