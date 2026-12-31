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

// Package cmd implements the gohai CLI.
package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/cli"
)

// Execute runs cmd, the command tree of New, with args, the words after the
// binary's name, and returns the exit code: 0, 1 after it prints the error
// to errOut, or 2 for an error in how the command was run. With --json, the
// error is one JSON document. main.go gives it the command tree, the
// process's arguments and streams, and a ctx that a signal cancels. A
// stream takes color when it is a terminal and NO_COLOR is unset. Each
// command reads ctx from cobra. The caller makes the tree, because
// contextcheck does not follow ctx from ExecuteContextC into the RunE of a
// command.
func Execute(
	ctx context.Context,
	cmd *cobra.Command,
	args []string,
	in io.Reader,
	out io.Writer,
	errOut io.Writer,
) int {
	out = cli.Colored(out, colorFor(out, os.Getenv, terminal))
	errOut = cli.Colored(errOut, colorFor(errOut, os.Getenv, terminal))
	cmd.SetArgs(args)
	cmd.SetIn(in)
	cmd.SetOut(out)
	cmd.SetErr(errOut)
	c, err := cmd.ExecuteContextC(ctx)
	if err != nil {
		cli.PrintError(errOut, c, err, cli.WantsJSON(cmd))
	}

	return cli.ExitCode(err)
}

// The verbs that the command groups share, so that each group names an
// action with the same word.
const (
	verbList     = "list"
	verbGet      = "get"
	verbValidate = "validate"
	verbCreate   = "create"
)

// New is the command tree of gohai, which Execute runs.
func New() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gohai",
		Short: "Collect system facts",
		Long: `gohai reads the facts of a host with collectors, such as cpu or services,
and prints them as JSON. The other commands read the binary that runs them:
its collectors and its extensions, their parts and their rules, and its
skills. Thus what they print agrees with the build that you run.

Each command takes -j or --json. gohai help --json gives how a command
reports an error, and the exit codes.`,
		Example: `  gohai collect --pretty
  gohai collector list --json
  gohai help collector get --json`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			return c.Help()
		},
	}

	cmd.PersistentFlags().BoolP("json", "j", false, "Print JSON")
	cli.ApplyHelp(cmd, buildVersion().GitVersion)
	defaultHelp := cmd.HelpFunc()
	cmd.SetHelpFunc(func(
		c *cobra.Command,
		args []string,
	) {
		if c == cmd && !cli.WantsJSON(c) {
			out := c.OutOrStdout()
			_, _ = fmt.Fprintln(out)
			_, _ = fmt.Fprint(out, cli.Banner(out))
			_, _ = fmt.Fprintln(out)
		}
		defaultHelp(c, args)
	})

	cmd.AddCommand(newCollectCommand())
	cmd.AddCommand(newValidateCommand())
	cmd.AddCommand(NewCollectorCommand("gohai collector"))
	cmd.AddCommand(NewExtensionCommand("gohai extension"))
	cmd.AddCommand(newSkillCommand())
	cmd.AddCommand(newVersionCommand())
	cmd.AddCommand(newXbuildCommand())
	cli.GuardGroups(cmd)

	return cmd
}
