# remote.sh runs on the host that capture.sh reads, with the lines of
# sources.txt in MANIFEST. It writes the sources of the host's os, and the
# host's private values for scrub.py, to a tar on stdout. It keeps nothing
# on the host.
set -u
os=linux
sudo=(sudo -n)
if [ "$(uname -s)" = Darwin ]; then
	os=darwin
	# env runs the command as it is. An empty array is unbound under set -u
	# in bash 3.2, the bash of macOS, so the capture of a remote Mac stopped.
	sudo=(env)
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/fs" "$tmp/exec" "$tmp/link"

copy() {
	local p=$1
	mkdir -p "$tmp/fs$(dirname "$p")"
	if ! "${sudo[@]}" cat "$p" >"$tmp/fs$p" 2>/dev/null; then
		rm -f "$tmp/fs$p"
	fi
}

n=0
while read -r _ want kind arg; do
	[ "$want" = "$os" ] || continue
	case $kind in
	# The tests run as root, as a collector does, so that a file under
	# /root or a home with mode 700 counts, and a glob expands there.
	file) "${sudo[@]}" test -f "$arg" && copy "$arg" ;;
	glob)
		while IFS= read -r p; do
			copy "$p"
		done < <("${sudo[@]}" sh -c 'for p in '"$arg"'; do [ -f "$p" ] && printf "%s\n" "$p"; done')
		;;
	dir) "${sudo[@]}" test -d "$arg" && mkdir -p "$tmp/fs$arg" ;;
	exists)
		for p in $arg; do
			"${sudo[@]}" test -e "$p" || continue
			if "${sudo[@]}" test -d "$p"; then
				mkdir -p "$tmp/fs$p"
			else
				mkdir -p "$tmp/fs$(dirname "$p")"
				: >"$tmp/fs$p"
			fi
		done
		;;
	link)
		# Each symbolic link that the glob matches, as a file that holds
		# its target, such as a sysfs device's driver link.
		while IFS= read -r p; do
			mkdir -p "$tmp/link$(dirname "$p")"
			"${sudo[@]}" readlink "$p" >"$tmp/link$p"
		done < <("${sudo[@]}" sh -c 'for p in '"$arg"'; do [ -L "$p" ] && printf "%s\n" "$p"; done')
		;;
	exec | execgrep | execv)
		keep=.
		[ "$kind" = execgrep ] && read -r keep arg <<<"$arg"
		if [ "$kind" = execv ]; then
			IFS="${arg:0:1}" read -r -a line <<<"${arg:1}"
		else
			read -r -a line <<<"$arg"
		fi
		# Under sudo, so that a command in /usr/sbin, such as sshd, counts.
		"${sudo[@]}" sh -c 'command -v "$1"' _ "${line[0]}" >/dev/null 2>&1 || continue
		n=$((n + 1))
		printf '%s' "${line[*]}" >"$tmp/exec/$n.line"
		"${sudo[@]}" "${line[@]}" 2>"$tmp/exec/$n.err" >"$tmp/exec/$n.all"
		code=$?
		grep -E -- "$keep" "$tmp/exec/$n.all" >"$tmp/exec/$n.out"
		rm -f "$tmp/exec/$n.all"
		# A collector reads stderr only in the error of a line that
		# failed, as the runner gives it, so only a failure keeps it.
		if [ "$code" = 0 ]; then
			rm -f "$tmp/exec/$n.err"
		else
			printf '%s' "$code" >"$tmp/exec/$n.exit"
		fi
		;;
	esac
done < <(printf '%s\n' "$MANIFEST" | grep -v '^#' | grep -v '^$')

# The private values of the host. scrub.py replaces each one, and then
# fails if any is left. They never go into testdata.
{
	hostname
	hostname -s 2>/dev/null
	hostname -f 2>/dev/null
	# The DNS domains of the host: the domain of its full name, and each
	# search or domain of resolv.conf or of a device of NetworkManager. One
	# with no dot, such as local or lan, names no network, and is a word
	# that other output uses.
	{
		hostname -f 2>/dev/null | sed -n 's/^[^.]*\.//p'
		awk '$1 == "search" || $1 == "domain" { for (i = 2; i <= NF; i++) print $i }' /etc/resolv.conf 2>/dev/null
		nmcli -t -f IP4.DOMAIN,IP6.DOMAIN device show 2>/dev/null | sed -n 's/^[^:]*:~*//p'
	} | sed 's/\.$//' | grep '\.'
	id -un
	echo "$HOME"
	if [ "$os" = linux ]; then
		cat /etc/machine-id /var/lib/dbus/machine-id 2>/dev/null
		for f in product_uuid product_serial board_serial chassis_serial board_asset_tag chassis_asset_tag; do
			"${sudo[@]}" cat "/sys/class/dmi/id/$f" 2>/dev/null
		done
		awk -F: '$3 >= 1000 && $3 < 65534 { print $1; print $6; split($5, g, ","); print g[1] }' /etc/passwd
		ip -o addr show 2>/dev/null | awk '{ split($4, a, "/"); print a[1] }'
		cat /sys/class/net/*/address 2>/dev/null
	else
		scutil --get ComputerName 2>/dev/null
		scutil --get LocalHostName 2>/dev/null
		scutil --get HostName 2>/dev/null
		ioreg -rd1 -c IOPlatformExpertDevice |
			awk -F'"' '/IOPlatformSerialNumber|IOPlatformUUID/ { print $4 }'
		for u in $(dscl . -list /Users UniqueID | awk '$2 >= 500 { print $1 }'); do
			echo "$u"
			dscl . -read "/Users/$u" RealName | sed -n 's/^ *//; 2p'
		done
		ifconfig -a | awk '/inet6? / { split($2, a, "%"); print a[1] } /ether / { print $2 }'
	fi
} 2>/dev/null | sed '/^[[:space:]]*$/d' | sort -u >"$tmp/secrets"

tar -C "$tmp" -czf - .
