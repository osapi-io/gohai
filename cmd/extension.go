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

package cmd

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/osapi-io/gohai/internal/catalog"
	"github.com/osapi-io/gohai/internal/cli"
	"github.com/osapi-io/gohai/internal/skeleton"
	"github.com/osapi-io/gohai/internal/spec"
	"github.com/osapi-io/gohai/pkg/gohai"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/extensiontest"
	"github.com/osapi-io/gohai/pkg/gohai/validate"
)

// errExtensionProblems is the error of validate when an extension or a
// schema file breaks a rule. The output says which, so gohai writes nothing
// more for it.
var errExtensionProblems = cli.Reported("an extension breaks a rule")

// extensionsFn is gohai.Extensions, which a test replaces.
var extensionsFn = gohai.Extensions

// extensionSpecsFn is catalog.ExtensionSpecs, which a test replaces.
var extensionSpecsFn = catalog.ExtensionSpecs

// createSteps are the go commands that gohai extension create runs in the
// new module, after it writes the files.
var createSteps = [][]string{
	{"mod", "tidy"},
	{"tool", "gohai", "skill", "install", "--tool", "claude", "--tool", "codex"},
}

// goVersion is runtime.Version, which a test replaces.
var goVersion = runtime.Version

// NewExtensionCommand returns the gohai extension command, with its list,
// get, spec get, validate and create subcommands, which describe, check and
// start an extension: a collector of a module outside gohai, which its init
// registers with gohai.Register. path is the command path that the command
// is mounted at, such as "gohai extension", and its examples and hints name
// that path. It is exported so that a program that embeds gohai mounts the
// same commands. The root that mounts it declares the persistent bool flag
// json (-j): the commands read it, and declare no json flag of their own,
// so a command that runs with no such root fails with unknown flag --json.
func NewExtensionCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extension",
		Short: "List, describe, validate and start the extensions this binary has",
		Long: `An extension is a collector of a module outside gohai, such as acme.raid. Its
init registers it with gohai.Register, so a binary that gohai xbuild built
with the module has it. These commands read the extensions of the binary, so
what they print always agrees with the build that you run. create writes
the skeleton of a new extension module.`,
	}
	spec := &cobra.Command{
		Use:   "spec",
		Short: "Print the parts of an extension",
		Long: `The spec is each part of an extension: how to start, write, register,
test and check it. Read it before you write an extension, then check the
extension with ` + path + ` validate.`,
	}
	spec.AddCommand(newExtensionSpecGetCommand(path))
	cmd.AddCommand(
		newExtensionListCommand(path),
		newExtensionGetCommand(path),
		spec,
		newExtensionValidateCommand(path),
		newExtensionCreateCommand(path),
	)

	return cmd
}

// noExtension is what the commands print for a binary with no extension.
func noExtension(
	path string,
) string {
	return "This binary has no extension. gohai xbuild --with <package> builds one that has.\n" +
		"Run " + path + " spec get to learn the parts of an extension."
}

func newExtensionListCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verbList,
		Short: "List the extensions: kind, module and module version",
		Long: `Each extension that the binary has, such as one that gohai xbuild built
in: its name, its kind, and the module and the version of the module that
it comes from, from the build information of the binary. A module of a
directory, such as a --with <package>=<dir> of gohai xbuild, has the
version (devel). gohai version lists the same extensions.`,
		Example: "  " + path + " list" + "\n" +
			"  " + path + " list --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			items := extensionItems(extensionsFn())
			if cli.WantsJSON(c) {
				return writeJSON(c.OutOrStdout(), list[extensionItem]{Items: items})
			}
			if len(items) == 0 {
				cli.Print(c.OutOrStdout(), noExtension(path))

				return nil
			}

			return writeExtensionList(c.OutOrStdout(), items)
		},
	}

	return cmd
}

// kindCollector is the kind of each extension of gohai: a collector. osapi
// lists its own kinds, such as a behavior, with the same shape.
const kindCollector = "collector"

// extensionItem is an item of gohai extension list, and of the extensions
// of gohai version: an extension of the binary, its kind, and the module
// and the module version of its package.
type extensionItem struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Module        string `json:"module"`
	ModuleVersion string `json:"module_version"`
}

// extensionItems are the items of exts, with the module of the package of
// each, from the build information of the binary.
func extensionItems(
	exts []collector.Extension,
) []extensionItem {
	info, _ := readBuildInfo()
	out := make([]extensionItem, 0, len(exts))
	for _, e := range exts {
		module, version := moduleOf(info, e.FactType().PkgPath())
		out = append(out, extensionItem{
			Name:          e.Name(),
			Kind:          kindCollector,
			Module:        module,
			ModuleVersion: version,
		})
	}

	return out
}

// moduleOf is the module of the build info that has pkg, the one with the
// longest path, and its version. A module that a replace directive points
// to a directory has the version (devel), as go version -m prints it. It
// is "" and "" when no module has pkg, or there is no build info.
func moduleOf(
	info *debug.BuildInfo,
	pkg string,
) (string, string) {
	if info == nil {
		return "", ""
	}
	var best *debug.Module
	for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
		if m.Path == "" || (pkg != m.Path && !strings.HasPrefix(pkg, m.Path+"/")) {
			continue
		}
		if best == nil || len(m.Path) > len(best.Path) {
			best = m
		}
	}
	if best == nil {
		return "", ""
	}
	version := best.Version
	if best.Replace != nil {
		version = best.Replace.Version
	}
	if version == "" {
		version = "(devel)"
	}

	return best.Path, version
}

// writeExtensionList writes items as a table, a row for each extension.
func writeExtensionList(
	out io.Writer,
	items []extensionItem,
) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tKIND\tMODULE\tMODULE VERSION")
	for _, e := range items {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
			e.Name, e.Kind, cmp.Or(e.Module, "none"), cmp.Or(e.ModuleVersion, "none"))
	}

	return w.Flush()
}

func newExtensionGetCommand(
	path string,
) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   verbGet,
		Short: "Show an extension: its fact type, its fields, and what it reads on each platform",
		Long: `Each field of the fact has its JSON name, its Go type and its doc, from
the doc tag of the field.

The reads are what the extension reads on an empty host of each platform:
the files that it opens or looks at, and the commands that it runs. With
them are the reads that collector.ContentReads gives for a host with
content. A fake host of its test gives each one. The network is what
collector.Network says that the extension reads over the network.`,
		Example: "  " + path + " get --name acme.raid" + "\n" +
			"  " + path + " get --name acme.raid --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			specs, err := extensionSpecsFn(extensionsFn())
			if err != nil {
				return fmt.Errorf("get the extension: %w", err)
			}
			i := slices.IndexFunc(specs, func(c catalog.Spec) bool {
				return c.Name == name
			})
			if i < 0 {
				return fmt.Errorf("no extension named %q: %s list shows them", name, path)
			}

			return writeCollector(c.OutOrStdout(), specs[i], cli.WantsJSON(c))
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "The extension, from "+path+" list")
	//nolint:errcheck // the flag is declared above
	_ = cmd.MarkFlagRequired("name")

	return cmd
}

func newExtensionSpecGetCommand(
	path string,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verbGet,
		Short: "Print each part of an extension, what it does and when to use it",
		Long: `Each part, by kind: how it is written, what it does, and when to use it.
The last kind is what gohai does not support yet: stop there, and tell the
person. --json has the kinds, each with its terms.`,
		Example: "  " + path + " spec get" + "\n" +
			"  " + path + " spec get --json",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			return writeSpec(c.OutOrStdout(), spec.ExtensionSpec(), cli.WantsJSON(c))
		},
	}

	return cmd
}

func newExtensionValidateCommand(
	path string,
) *cobra.Command {
	var schemas []string
	cmd := &cobra.Command{
		Use:   verbValidate,
		Short: "Check every extension, and each schema file, against the rules, and print the fix of each problem",
		Long: "It checks the extensions of the binary, such as one that gohai xbuild built.\n" +
			"It exits 1 when an extension or a schema file breaks a rule.\n\nThe rules:\n\n" +
			spec.ExtensionChecks().Help(),
		Example: "  " + path + " validate" + "\n" +
			"  " + path + " validate --schema ./schemas/ --json",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			asJSON := cli.WantsJSON(c)
			exts := extensionsFn()
			problems := extensiontest.Problems(exts...)
			if len(schemas) > 0 {
				files, err := validate.LoadExtensionSchemas(hostFS, schemas...)
				if err != nil {
					return err
				}
				problems = append(problems, schemaProblems(files, exts)...)
			}
			if len(exts) == 0 && len(schemas) == 0 && !asJSON {
				cli.Print(c.OutOrStdout(), noExtension(path))

				return nil
			}

			return writeExtensionProblems(c.OutOrStdout(), len(exts), problems, asJSON)
		},
	}
	cmd.Flags().StringSliceVar(
		&schemas,
		"schema",
		nil,
		"A <vendor>.<name>.schema.json file, or a directory of them, to check (repeatable)",
	)

	return cmd
}

// schemaProblems are the problems of the schema files, by name: a file that
// is not a JSON Schema, and a file that is not the schema of the extension
// of its name in exts.
func schemaProblems(
	files map[string][]byte,
	exts []collector.Extension,
) []extensiontest.Problem {
	byName := map[string]collector.Extension{}
	for _, e := range exts {
		byName[e.Name()] = e
	}
	var out []extensiontest.Problem
	for _, name := range slices.Sorted(maps.Keys(files)) {
		problem := func(message string) {
			out = append(out, extensiontest.Problem{
				Extension: name,
				Rule:      spec.RuleSchema,
				Message:   message,
				Fix:       spec.ExtensionChecks().Fix(spec.RuleSchema),
			})
		}
		if err := validate.CheckExtensionSchema(name, files[name]); err != nil {
			problem(err.Error() + ".")

			continue
		}
		e, ok := byName[name]
		if !ok {
			continue
		}
		want, err := validate.ExtensionSchema(e)
		if err != nil || !bytes.Equal(want, files[name]) {
			problem(
				"the schema file is not the schema of the extension " + name + " of this binary.",
			)
		}
	}

	return out
}

// extensionValidation is what gohai extension validate prints with --json:
// the number of extensions that it checked, whether each passes, each
// problem, and the fix of each rule that one breaks.
type extensionValidation struct {
	Extensions int                     `json:"extensions"`
	Valid      bool                    `json:"valid"`
	Problems   []extensiontest.Problem `json:"problems,omitempty"`
	Fixes      map[string]string       `json:"fixes,omitempty"`
}

func writeExtensionProblems(
	out io.Writer,
	extensions int,
	problems []extensiontest.Problem,
	asJSON bool,
) error {
	if asJSON {
		if err := writeJSON(out, extensionValidation{
			Extensions: extensions,
			Valid:      len(problems) == 0,
			Problems:   problems,
			Fixes: fixes(problems, func(p extensiontest.Problem) (string, string) {
				return p.Rule, p.Fix
			}),
		}); err != nil {
			return err
		}
	} else {
		if len(problems) == 0 {
			_, _ = fmt.Fprintln(out, "Each extension passes each rule.")

			return nil
		}
		for _, p := range problems {
			_, _ = fmt.Fprintf(out, "%s [%s]: %s Fix: %s\n", p.Extension, p.Rule, p.Message, p.Fix)
		}
	}
	if len(problems) > 0 {
		return errExtensionProblems
	}

	return nil
}

// goDirective is the version of the go directive of a new module: the Go
// that built gohai, such as 1.27.3, or "" for a Go of another form, such as
// a development toolchain.
func goDirective() string {
	v, ok := strings.CutPrefix(goVersion(), "go")
	if !ok || v == "" || strings.Trim(v, "0123456789.") != "" {
		return ""
	}

	return v
}

// created is what gohai extension create prints with --json: the name of
// the extension, the directory of its module, each file that create wrote
// or kept, and the steps after it.
type created struct {
	Name  string          `json:"name"`
	Dir   string          `json:"dir"`
	Files []skeleton.File `json:"files"`
	Next  []step          `json:"next"`
}

// step is a step after create.
type step struct {
	Step string `json:"step"`
}

func newExtensionCreateCommand(
	path string,
) *cobra.Command {
	var (
		name         string
		dir          string
		module       string
		gohaiVersion string
		gohaiPath    string
	)
	cmd := &cobra.Command{
		Use:   verbCreate,
		Short: "Write an extension module: the extension, its test, and what an agent needs to work on it",
		Long: `create writes three kinds of file, and says which each one is:

  author   go.mod and the Go files: the extension, which reads a file and
           gives its lines as the fact, and its test. Change them to your
           fact. create refuses when one of them is there.
  seeded   README.md, AGENTS.md, .golangci.yml, .gitignore and a CI workflow.
           create writes each one that is not there, and keeps one that is.
  managed  the skills, and the gohai section of AGENTS.md and CLAUDE.md.
           go tool gohai skill install writes them; run it again after an
           upgrade of gohai.

gohai is a tool of the module (the tool directive of go.mod), so
go tool gohai runs the gohai that the module requires. create runs go mod
tidy and go tool gohai skill install in the module, so the go command must
be on PATH. Then go test ./... passes with no change. It prints each file,
then the steps to run next.

The module requires the version of this gohai. go get cannot fetch the
version of a development or snapshot build of gohai: give --gohai-path for a
checkout of gohai, or --gohai-version for a release, such as v1.21.0.`,
		Example: "  " + path + " create --name acme.raid" + "\n" +
			"  " + path + " create --name acme.raid --module github.com/acme/gohai-raid --dir ./gohai-raid" + "\n" +
			"  " + path + " create --name acme.raid --json",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(
			c *cobra.Command,
			_ []string,
		) error {
			vendor, last, _ := strings.Cut(name, ".")
			if dir == "" {
				dir = vendor + "-" + last
			}
			if module == "" {
				module = "example.com/" + vendor + "/gohai-" + last
			}
			if gohaiVersion == "" && gohaiPath == "" {
				gohaiVersion = gohaiVersionFn()
			}
			files, err := skeleton.Write(hostFS, dir, skeleton.Options{
				Name:         name,
				Module:       module,
				GoVersion:    goDirective(),
				GohaiVersion: gohaiVersion,
				GohaiPath:    gohaiPath,
			})
			var bad *skeleton.OptionError
			if errors.As(err, &bad) {
				return cli.Usage(fmt.Errorf("create: %w", err))
			}
			if err != nil {
				return fmt.Errorf("create: %w", err)
			}
			asJSON := cli.WantsJSON(c)
			out := c.OutOrStdout()
			if !asJSON {
				writeCreatedFiles(out, files)
			}
			// gohai is a tool of the module, so the gohai of go.mod writes the
			// files that it manages: the skills, and its section of AGENTS.md
			// and CLAUDE.md. go mod tidy first gives go.sum for it.
			for i, st := range createSteps {
				args := append([]string{"-C", dir}, st...)
				if _, err := xbuildRunner.Execute(c.Context(), "go", args...); err != nil {
					rest := make([]string, 0, len(createSteps)-i)
					for _, r := range createSteps[i:] {
						rest = append(rest, "go "+strings.Join(r, " "))
					}

					return fmt.Errorf(
						"create wrote the files, but go %s failed: in %s, run %s: %w",
						strings.Join(st, " "),
						dir,
						strings.Join(rest, ", then "),
						err,
					)
				}
				if !asJSON {
					cli.Print(out, cli.Success(out, "ran go "+strings.Join(st, " ")))
				}
			}
			// A module that uses a checkout of gohai needs the same checkout
			// for xbuild, which cannot fetch a development build.
			with := ""
			if gohaiPath != "" {
				with = "--with github.com/osapi-io/gohai=" + gohaiPath + " "
			}
			next := []step{
				{Step: "cd " + dir + " && go test ./..."},
				{Step: "go tool gohai xbuild " + with + "--with " + module + "=. -o bin/gohai"},
			}
			if asJSON {
				return writeJSON(out, created{Name: name, Dir: dir, Files: files, Next: next})
			}
			cli.Print(out, "")
			cli.Print(out, "Next:")
			for _, st := range next {
				cli.Print(out, "  "+st.Step)
			}

			return nil
		},
	}
	cmd.Flags().
		StringVar(&name, "name", "", "The name of the extension, <vendor>.<name>, such as acme.raid")
	//nolint:errcheck // the flag is declared above
	_ = cmd.MarkFlagRequired("name")
	cmd.Flags().
		StringVar(&dir, "dir", "", "The directory to write, new or a repository with no go.mod (default: <vendor>-<name>)")
	cmd.Flags().StringVar(
		&module,
		"module",
		"",
		"The module path of the extension (default: example.com/<vendor>/gohai-<name>)",
	)
	cmd.Flags().StringVar(
		&gohaiVersion,
		"gohai-version",
		"",
		"The version of gohai that the module requires (default: the version of this gohai)",
	)
	cmd.Flags().StringVar(
		&gohaiPath,
		"gohai-path",
		"",
		"A checkout of gohai, which the module uses with a replace directive",
	)

	return cmd
}

// writeCreatedFiles writes a line for each file that create wrote or kept,
// with its owner.
func writeCreatedFiles(
	out io.Writer,
	files []skeleton.File,
) {
	for _, f := range files {
		line := fmt.Sprintf("%s %s (%s)", f.Status, f.Path, f.Owner)
		if f.Status == skeleton.Kept {
			cli.Print(out, line)

			continue
		}
		cli.Print(out, cli.Success(out, line))
	}
}
