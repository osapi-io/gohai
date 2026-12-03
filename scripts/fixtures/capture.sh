#!/usr/bin/env bash
# capture.sh reads the sources in sources.txt from one real host, scrubs
# its private values, and writes each collector's share to
# pkg/gohai/collectors/<collector>/testdata/<distro>-<version>.
#
#   scripts/fixtures/capture.sh <host>
#
# host is a host of the lab's ssh config, or "local" for this machine.
# LAB_SSH_CONFIG names the ssh config. The default is the one that
# osapi-lab writes.
set -euo pipefail

host=${1:?usage: capture.sh <host>}
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
ssh_config=${LAB_SSH_CONFIG:-$HOME/git/osapi-io/osapi-lab/.lab/ssh/config}

raw=$(mktemp -d)
trap 'rm -rf "$raw"' EXIT

script() {
	printf 'MANIFEST=%q\n' "$(cat "$here/sources.txt")"
	cat "$here/remote.sh"
}

if [ "$host" = local ]; then
	script | bash -s | tar -C "$raw" -xzf -
else
	script | ssh -F "$ssh_config" "$host" 'bash -s' | tar -C "$raw" -xzf -
fi

python3 -I "$here/scrub.py" "$raw" "$here/sources.txt" "$root/pkg/gohai/collectors"
