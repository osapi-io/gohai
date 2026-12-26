set allow-duplicate-variables

# Optional modules: mod? allows `just fetch` to work before .just/remote/ exists.
import? '.just/remote/go.just'
import? '.just/remote/md.just'
import? '.just/remote/just.just'

# No documentation site, so md formats every markdown file in the repository,
# but the reference pages that the binary writes, as gofumpt skips generated
# Go. just docs-gen-check keeps them as the binary writes them.
md_site_dir := ""
md_extra_excludes := "--exclude 'docs/reference/**'"

# --- Fetch ---

# List the recipes
default:
    @just --list

# Fetch shared justfiles from osapi-justfiles
#
# It clones the latest commit of main from github.com. The raw URL of a branch
# is cached for five minutes, so a run just after a merge got the old modules
# and said nothing (osapi-io/osapi-justfiles#108). raw.githubusercontent.com
# also answered 503 for more than a minute on 25 December 2026. A clone has
# neither problem. The commit goes to .just/remote/VERSION, so a build records
# what it used.
fetch:
    #!/usr/bin/env bash
    set -euo pipefail
    src=$(mktemp -d)
    trap 'rm -rf "$src"' EXIT
    for try in 1 2 3; do
        git clone -q --depth 1 https://github.com/osapi-io/osapi-justfiles "$src" && break
        [ "$try" = 3 ] && exit 1
        sleep 10
    done
    sha=$(git -C "$src" rev-parse HEAD)
    mkdir -p .just/remote
    for module in go md just; do
        cp "$src/$module/$module.just" .just/remote/
    done
    echo "$sha" > .just/remote/VERSION
    echo "osapi-justfiles $sha"

# The checks of this repository, after the shared checks of the go module.
# `just test` runs them, and CI reads them (`just go-ci-checks`): a check added
# here runs on a laptop and in CI, with no change to the workflow. A shared
# check that the go module adds later runs here too.
go_extra_slow_checks := "go-generate-check go-fips-check fixtures-test docs-gen-check"

# The test files that go-test-name-check skips. unmapped_public_test.go of a
# collector checks that each key of its source is mapped or dropped, a
# concern that no production file of the collector owns (#882).
go_test_name_skip := replace(trim("""
    pkg/gohai/collectors/alibaba/unmapped_public_test.go
    pkg/gohai/collectors/apparmor/unmapped_public_test.go
    pkg/gohai/collectors/azure/unmapped_public_test.go
    pkg/gohai/collectors/digitalocean/unmapped_public_test.go
    pkg/gohai/collectors/docker/unmapped_public_test.go
    pkg/gohai/collectors/ec2/unmapped_public_test.go
    pkg/gohai/collectors/gce/unmapped_public_test.go
    pkg/gohai/collectors/gpu/unmapped_public_test.go
    pkg/gohai/collectors/hardware/unmapped_public_test.go
    pkg/gohai/collectors/libvirt/unmapped_public_test.go
    pkg/gohai/collectors/linode/unmapped_public_test.go
    pkg/gohai/collectors/oci/unmapped_public_test.go
    pkg/gohai/collectors/openstack/unmapped_public_test.go
    pkg/gohai/collectors/scsi/unmapped_public_test.go
    pkg/gohai/collectors/shard/unmapped_public_test.go
    pkg/gohai/collectors/virtualbox/unmapped_public_test.go
    pkg/gohai/collectors/zpools/unmapped_public_test.go
"""), "\n", " ")

# Fail when a test reaches an algorithm that FIPS 140-3 does not approve
#
# osapi's agent embeds gohai and works toward FIPS 140-3 mode
# (osapi-io/osapi#1382). With fips140=only, Go panics on the use of a
# non-approved algorithm, such as the MD5 that the ssh and shard collectors
# used (osapi-io/gohai#364).
go-fips-check:
    GODEBUG=fips140=only go test ./...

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

# Write the reference pages of the CLI under docs/reference from the binary
#
# A page for each command, from the command tree, and a page for each spec,
# from the declarations that spec get and validate read. It also writes the
# table of fields of each page under docs/collectors, from the doc tags, between
# its markers. go generate runs the same generator, cmd/docgen.
docs-generate:
    go generate ./cmd/docgen

# Fail when a reference page of the CLI, or a table of fields of a collector,
# is not what the binary writes
#
# A command without a page, a page without a command, or a flag or a spec
# that changed fails here, as cli-docs-gen-check does in osapi. So does a doc
# tag that changed without its table.
docs-gen-check:
    #!/usr/bin/env bash
    set -euo pipefail
    pages() {
        find docs/reference docs/collectors -type f -print | sort | xargs shasum
    }
    before=$(pages)
    just docs-generate
    if [ "$before" != "$(pages)" ]; then
        diff <(echo "$before") <(pages) || true
        echo "generated pages are stale: run just docs-generate and commit the result" >&2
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
