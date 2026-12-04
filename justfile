set allow-duplicate-variables

# Optional modules: mod? allows `just fetch` to work before .just/remote/ exists.
import? '.just/remote/go.just'
import? '.just/remote/md.just'
import? '.just/remote/just.just'

# No documentation site, so md formats every markdown file in the repository.
md_site_dir := ""

# --- Fetch ---

# List the recipes
default:
    @just --list

# Fetch shared justfiles from osapi-justfiles
#
# It fetches the commit that main is at, not refs/heads/main: the raw URL of a
# branch is cached for five minutes, so a run just after a merge got the old
# modules and said nothing (osapi-io/osapi-justfiles#108). git ls-remote asks
# the server and has no cache, and the URL of a commit never changes. The
# commit goes to .just/remote/VERSION, so a build records what it used.
fetch:
    #!/usr/bin/env bash
    set -euo pipefail
    sha=$(git ls-remote https://github.com/osapi-io/osapi-justfiles refs/heads/main | cut -f1)
    base="https://raw.githubusercontent.com/osapi-io/osapi-justfiles/$sha"
    mkdir -p .just/remote
    for module in go md just; do
        curl -sSfL "$base/$module/$module.just" -o ".just/remote/$module.just"
    done
    echo "$sha" > .just/remote/VERSION
    echo "osapi-justfiles $sha"

# The checks of this repository, after the shared checks of the go module.
# `just test` runs them, and CI reads them (`just go-ci-checks`): a check added
# here runs on a laptop and in CI, with no change to the workflow. A shared
# check that the go module adds later runs here too.
go_extra_slow_checks := "go-generate-check go-fips-check fixtures-test go-mod-zip-check"

# Fail when a test reaches an algorithm that FIPS 140-3 does not approve
#
# osapi's agent embeds gohai and works toward FIPS 140-3 mode
# (osapi-io/osapi#1382). With fips140=only, Go panics on the use of a
# non-approved algorithm, such as the MD5 that the ssh and shard collectors
# used (osapi-io/gohai#364).
go-fips-check:
    GODEBUG=fips140=only go test ./...

# Fail when a tracked file cannot go in the module zip
#
# The module proxy makes a zip of each tag, and refuses the whole version for
# one path that a zip cannot hold. Testdata named for a PCI address had ":",
# so go get could not fetch the version. go test and go build do not see it.
go-mod-zip-check:
    go run scripts/modzip/main.go

# Fail when what go generate writes is not what is committed
#
# The mocks and pkg/gohai/validate/gohai.schema.json are generated. The schema went stale
# on main without a failure (osapi-io/gohai#290): a collector's type changed,
# and nobody ran go generate. Each generated file is compared, before and after
# regenerating, so uncommitted work elsewhere does not trip it.
go-generate-check:
    #!/usr/bin/env bash
    set -euo pipefail
    generated() {
        find . \( -path ./.worktrees -o -path ./.git \) -prune -o \
            -type f \( -name '*.gen.go' -o -path ./pkg/gohai/validate/gohai.schema.json \) -print | sort | xargs shasum
    }
    before=$(generated)
    go generate ./...
    if [ "$before" != "$(generated)" ]; then
        diff <(echo "$before") <(generated) || true
        echo "generated code is stale: run go generate ./... and commit the result" >&2
        exit 1
    fi

# --- Top-level orchestration ---

# Install all dependencies
deps:
    just go-deps

# Run all tests
#
# md-fmt-check runs here, not in go_slow_checks: CI checks markdown in its own
# workflow, and the Go check jobs have no uv. Without it, a page that is not
# formatted passed the local gate (osapi-io/gohai#790).
test:
    just go-test
    just md-fmt-check

# Generate code
generate:
    just go-generate

# Format, lint, and generate before committing
ready:
    just generate
    just md-fmt
    just go-fmt
    just go-vet
    just just-fmt

# --- Real-host fixtures ---

# Capture the collectors' sources from real hosts into their testdata
#
# Each host is a host of the lab's ssh config, or local for this machine.
# scripts/fixtures/sources.txt names what each collector reads. The capture
# replaces a distro's testdata, scrubs each private value, and fails with
# nothing written if one is left (osapi-io/gohai#774). Then run `just test`:
# a row that fails now is a parser bug or a change of the host's output.
fixtures-capture *hosts="ubuntu-1 debian-1 fedora-1 opensuse-1 local":
    #!/usr/bin/env bash
    set -euo pipefail
    for host in {{ hosts }}; do
        scripts/fixtures/capture.sh "$host"
    done

# Test the scrubber of the capture
#
# A rule of scrub.py that misses a private value publishes it with the
# testdata. This is one of the checks of `just test`, so CI runs it too.
fixtures-test:
    python3 -I scripts/fixtures/scrub_test.py
