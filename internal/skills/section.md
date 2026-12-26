<!-- gohai:begin -->

## gohai

Run gohai as `go tool gohai`: it is the gohai of `go.mod`, so its rules and
skills agree with the code. `go get -tool github.com/osapi-io/gohai` adds it to
a module. Give `-j` or `--json` to a command to read its output, and an error,
as data. `go tool gohai help <command> --json` gives the flags of a command. The
rules are in the commands and the skills, so do not copy them here.

- Read the facts of a host: the gohai skill, and
  `go tool gohai collector spec get`.
- Write an extension: the write-an-extension skill,
  `go tool gohai extension spec get`, and
  `go tool gohai extension validate --help` for its rules and their fixes.
- Check an extension: `go test ./...`. Its `extensiontest.Check` checks the
  rules of the extension and of its code.
- Run an extension: `go tool gohai xbuild --with <module>=. -o bin/gohai`, then
  `bin/gohai collect --no-defaults --collector.<name>`.

`go tool gohai skill install` writes this section and the skills. Run it again
after an upgrade of gohai. `go tool gohai skill install --check` fails when they
do not agree with the gohai of `go.mod`. Edit the file outside this section.

<!-- gohai:end -->
