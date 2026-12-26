"""Scrub one host's capture and write each collector's share as testdata.

    python3 -I scrub.py <raw> <sources.txt> <collectors-dir>

raw is the directory that remote.sh's tar unpacks to: fs/ holds each file
at its host path, exec/ holds N.line, N.out and N.exit for each command
line (and N.err for a line that failed), link/ holds each symbolic link as
a file that holds its target, and secrets holds the host's private values.
The output for a collector is
<collectors-dir>/<collector>/testdata/<distro>-<version>/, with fs/, exec/
and link/, where a command's output is named for its line, escaped as Go's
url.PathUnescape reads it, and a failed line has a .exit file too, and a
.stderr file when it wrote to stderr.

Each private value, and each address that looks like a real one, becomes a
stable placeholder. Then every written file is searched for each private
value. If one is left, the host's testdata is deleted and the exit status
is 1.
"""

import base64
import fnmatch
import hashlib
import ipaddress
import pathlib
import plistlib
import re
import shutil
import sys
import urllib.parse

# A dot is a part of the address only when a digit is on its other side,
# so the full stop of "peer 192.0.2.9." in prose ends the address.
IPV4 = re.compile(r"(?<!\d)(?<!\d\.)(\d{1,3}(?:\.\d{1,3}){3})(?!\d)(?!\.\d)")
# The sources whose dotted quads are versions, not addresses, by where
# they come from: the version field of a package listing, which
# dpkg-query and rpm -qa write as the second tab-separated field of each
# line, and the version file of a kernel module, such as 1.0.2.0-k. Each
# other dotted quad is an address, also one before "-" or after "version".
PACKAGE_LISTERS = ("dpkg-query ", "rpm -qa ")
MODULE_VERSION = "/sys/module/*/version"
VERSION_FIELD = re.compile(r"[0-9][0-9A-Za-z.+~:_-]*")
MAC = re.compile(r"(?<![0-9A-Fa-f:])((?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2})(?![0-9A-Fa-f:])")
# A VPN's DNS name under ts.net, such as tail0000.ts.net, which a DNS
# search list or a host name holds. It names the owner's network.
TAILNET = re.compile(r"(?<![\w.-])((?:[A-Za-z0-9-]+\.)+ts\.net)(?![\w-])", re.IGNORECASE)
# A FAT or exFAT volume ID, which lsblk gives as the UUID of a vfat
# partition, such as "uuid": "ABCD-1234", and blkid as UUID="ABCD-1234".
# It is the serial of the volume.
VOLUME_ID = re.compile(
    r'((?:"uuid"\s*:\s*|\b(?:PART)?UUID=)")([0-9A-Fa-f]{4}-[0-9A-Fa-f]{4})(")'
)
# A file system or partition label, as lsblk gives it ("label": "data")
# and as blkid gives it (LABEL="data"). A person names it.
LABEL = re.compile(r'((?:"(?:part)?label"\s*:\s*|\b(?:PART)?LABEL=)")([^"]+)(")')
# The name of a macOS volume under the top-level /Volumes, which a person
# names, as mount and df give it: up to the next /, the " (" of mount, a
# quote or the end of the line. /System/Volumes/VM and the like are
# Apple's fixed names, so a /Volumes/ inside a longer path stays. A
# file:// URL of a volume is scrubbed too.
MAC_VOLUME = re.compile(
    r'(?:(?<![\w./-])|(?<=file://))(/Volumes/)([^/\n"(]+?)(?=/|\s+\(|"|[ \t]*$)',
    re.MULTILINE,
)
# What the leak check flags, apart from the rule above: each /Volumes/
# name anywhere, also inside a longer path or a URL, except Apple's
# /System/Volumes and the CoreSimulator runtime volumes of Xcode, when
# that prefix starts its path (see apple_volume).
VOLUME_LEAK = re.compile(r'/Volumes/([^/\n"(]+?)(?=/|\s+\(|"|[ \t]*$)', re.MULTILINE)
APPLE_VOLUME_PREFIXES = ("/System", "/Library/Developer/CoreSimulator")
# What can come before a path: the start of a line, a space, a quote, an
# = or ( of an option, or a file:// URL.
PATH_START = re.compile(r'(?:^|[\s"\'=(]|file://)$')
# A bridge id as `ip -d link` writes it: a priority, a dot, and the
# bridge's MAC with no leading zeros, such as 8000.a:bc:de:1:34:56. MAC
# does not match that form.
BRIDGE_ID = re.compile(
    r"(?<![0-9A-Fa-f])([0-9A-Fa-f]{4}\.)((?:[0-9A-Fa-f]{1,2}:){5}[0-9A-Fa-f]{1,2})(?![0-9A-Fa-f:])"
)
# An IPv6 address with colons, with an optional zone, such as
# 2001:db8::1%eth0. It can follow the field of a line of nmcli -t, as in
# IP6.DNS[1]:2001:db8::1. Only a match that starts at the colon of "]:" is
# refused, so an address right after a "]" is found. ipaddress decides what
# is one.
IPV6 = re.compile(r"(?:(?<=\]:)|(?<![\w:.])(?!(?<=\]):))((?:[0-9A-Fa-f]{0,4}:){2,7}[0-9A-Fa-f]{0,4})(?![\w:])")
# A machine-id: 32 lowercase hex digits.
HEX_ID = re.compile(r"[0-9a-f]{32}")
# An IPv6 address as /proc/net/if_inet6 writes it: 32 hex digits, no colons.
IPV6_HEX = re.compile(r"(?<![0-9A-Fa-f])([0-9A-Fa-f]{32})(?![0-9A-Fa-f])")
DOC_V6 = ipaddress.IPv6Network("2001:db8::/32")
# A separator between the groups of a UUID: "-", or "\\x2d" and "_", as
# systemd writes "-" in an escaped unit name, such as
# systemd-fsck@dev-disk-by\\x2dpartuuid-<uuid>.service.
UUID_SEP = r"(?:-|\\x2[dD]|_)"
UUID = re.compile(
    r"(?<![0-9A-Fa-f])([0-9A-Fa-f]{8}"
    + (UUID_SEP + r"[0-9A-Fa-f]{4}") * 3
    + UUID_SEP
    + r"[0-9A-Fa-f]{12})(?![0-9A-Fa-f])"
)
# A JSON field named for a serial number, such as the
# "_spdisplays_display-serial-number" of a display that system_profiler
# lists. Its value is the serial of the device.
SERIAL_FIELD = re.compile(r'("[^"\n]*serial[-_]?number"\s*:\s*")([^"\n]+)(")', re.IGNORECASE)
# The provisioning UDID of an Apple device, as system_profiler gives it: 8
# hex digits, "-" and 16 hex digits, the chip ID and the ECID. It is a
# serial of the device, and it has no UUID's groups.
UDID = re.compile(r"(?<![0-9A-Fa-f-])([0-9A-Fa-f]{8}-[0-9A-Fa-f]{16})(?![0-9A-Fa-f-])")
# The placeholder of a UDID. A real one starts with its chip ID, not zeros.
UDID_PLACEHOLDER = "00000000-"
# A name of a disk under /dev/disk/by-*: a filesystem or partition UUID or
# label, or a by-id name with a model and serial (wwn-, ata-, nvme-...).
# The path form ends at "/", a quote or a space. The escaped unit name form,
# dev-disk-by\\x2duuid-<id>.device, ends at its unit type.
DISK_ID = re.compile(
    r"(by(?:-|\\x2[dD])(?:uuid|partuuid|label|partlabel|id|diskseq)(?:/|-))"
    r"((?:[^\s\"'/.]|\.(?!(?:device|service|mount|swap|target|automount)\b))+)"
)
# A reverse-DNS name on macOS: a launchd label, a bundle id of an app, a
# kext or a system extension, such as io.example.agent, also with a team id
# in front. Each one not under com.apple names software that the owner
# installed, so it becomes com.example.service.N.
BUNDLE_ID = re.compile(r"(?<![\w.-])([A-Za-z][\w-]*(?:\.[\w-]+){2,})(?![\w.-])")
# Reverse-DNS-shaped names that are Apple's and say nothing of the host.
APPLE = {"www.apple.com", "PropertyList-1.0.dtd"}
# The top names of macOS sysctl keys, such as machdep.cpu.brand_string:
# the same shape as a label, and the kernel's, not installed software.
SYSCTL = {"debug", "hw", "kern", "machdep", "net", "security", "sysctl", "user", "vfs", "vm"}
# A directory of macOS whose entries are installed software, and the entry.
SOFTWARE_DIR = re.compile(
    r"(/(?:Applications|Library/(?:Application Support|Extensions|"
    r"SystemExtensions|PrivilegedHelperTools|LaunchDaemons|LaunchAgents|"
    r"Frameworks|PreferencePanes)))/([^/\"\n\t]+)"
)
# The app that made a network agent, as `ifconfig -v` names it in plain
# words in an interface's agent description: desc:"<label>: <app>", such as
# desc:"VPN: <app>", desc:"App Proxy: <app>" or desc:"Relay: <app>". Any
# label counts, so a new kind of agent is scrubbed too.
APP_DESC = re.compile(r'(\bdesc:"[A-Za-z][A-Za-z ]{0,40}: )([^"\n]+)')
# The leak check of an app's name, apart from APP_DESC so that a form the
# replacement misses still fails the capture: any desc:"...: <name>".
APP_DESC_LEAK = re.compile(r'\bdesc:"[^"\n]*?:\s*([^"\n]+)')
# The vendor domain of a network agent, as `ifconfig -v` gives it:
# agent domain:<vendor>. Apple's own domains are APPLE_AGENT_DOMAINS.
AGENT_DOMAIN = re.compile(r"(\bagent domain:)(\S+)")
APPLE_AGENT_DOMAINS = {"NetworkExtension", "Skywalk", "WiFiManager"}
# A number on a line of launchctl or ioreg output: a pid, a status or a
# mach port.
FIELD_NUMBER = re.compile(r"(?<![\w.-])(0x[0-9a-f]+|\d+)(?![\w.-])")

# An OpenSSH public key line: its type, its base64 blob, and an optional
# comment, such as user@host. The blob is unique to the host or the user
# and the comment can name a person, so both become placeholders.
SSH_KEY = re.compile(
    r"(?m)(?<![\w@.-])("
    # Any OpenSSH key or certificate type: ssh-rsa, ssh-ed448, ssh-xmss@...,
    # ecdsa-sha2-nistp256, sk-..., and each *-cert-v01@openssh.com.
    r"(?:ssh|sk|ecdsa)-[A-Za-z0-9.@-]+"
    r")([ \t]+)(AAAA[A-Za-z0-9+/]+={0,3})(?:([ \t]+)([^\n\r]*[^\s]))?[ \t]*(?=\r?$)"
)
# Any base64 blob that a key or certificate starts with. The leak check
# flags each one that is not a placeholder, also where SSH_KEY does not
# match its line, such as a key in a JSON field.
KEY_BLOB = re.compile(r"(?<![A-Za-z0-9+/])(AAAA[A-Za-z0-9+/]{40,}={0,3})")
# The options of an authorized_keys line that can hold private text.
ENV_OPTION = re.compile(r'environment="([A-Za-z_][A-Za-z0-9_]*)=((?:[^"\\]|\\.)*)"')
COMMAND_OPTION = re.compile(r'command="((?:[^"\\]|\\.)*)"')

# On macOS, a hash of 64 hex digits or more, such as the boot-object hash
# in kern.bootobjectspath. It names one install, so it becomes a
# placeholder of the same length: zeros, then a counter. ioreg's data
# after "<", such as a CPU's voltage table, is not a hash. On Linux the
# long hex runs, such as a binfmt magic and mask, are the distro's.
HASH = re.compile(r"(?<![0-9A-Fa-f<])([0-9A-Fa-f]{64,})(?![0-9A-Fa-f])")
HASH_PLACEHOLDER = re.compile(r"0+[0-9a-f]{1,8}", re.IGNORECASE)

# Values too common to be private, which a host's secrets can include.
COMMON = {"root", "localhost", "/root", "/", "none", "default", "user"}


class Scrubber:
    """Replaces private values with placeholders, the same one each time."""

    def __init__(self, secrets, darwin=False):
        self.darwin = darwin
        self.seen = {}
        self.count = {}
        self.secrets = sorted(
            (
                s
                for s in secrets
                if len(s) >= 3 and s.lower() not in COMMON and not public_address(s)
            ),
            key=len,
            reverse=True,
        )
        # Each key blob that scrub wrote, and each one that it replaced.
        self.key_blobs = set()
        self.real_blobs = set()

    def placeholder(self, value, kind=None):
        """The placeholder of value, made the first time it is seen."""
        if value in self.seen:
            return self.seen[value]
        kind = kind or classify(value)
        n = self.count.get(kind, 0) + 1
        self.count[kind] = n
        self.seen[value] = {
            "ipv4": f"192.0.2.{n}",
            "ipv6": f"2001:db8::{n:x}",
            "mac": f"02:00:00:00:{n >> 8:02x}:{n & 0xFF:02x}",
            "uuid": f"00000000-0000-4000-8000-{n:012x}",
            "udid": f"{UDID_PLACEHOLDER}{n:016X}",
            "path": f"/home/user{n}",
            "word": f"redacted{n}",
            "bundle": f"com.example.service.{n}",
            "software": f"Software {n}",
            # One word, as an agent domain is.
            "vendor": f"Vendor{n}",
            "number": str(90000 + n),
            "port": f"0x{0xE0000 + n:x}",
            "disk": f"disk{n}",
            # 32 hex digits, as a machine-id has, so a collector still reads
            # it as an ID. It is 2001:db8::/32 in the 32-hex form of
            # /proc/net/if_inet6, which the IPv6 rule keeps.
            "hexid": f"20010db8{n:024x}",
            "keycomment": f"user{n}@host.example",
            "command": f"/usr/local/bin/command{n}",
            "volume": f"0000-{n:04X}",
            "domain": f"vpn{n}.example",
            "label": f"label{n}",
            "macvolume": f"Volume {n}",
        }[kind]
        return self.seen[value]

    def scrub(self, text):
        """text with each private value and each real address replaced."""
        text = "".join(
            self.key_options(line) for line in text.splitlines(keepends=True)
        )
        text = SSH_KEY.sub(self.ssh_key, text)
        for s in self.secrets:
            if classify(s) == "word":
                pattern = r"(?<![\w-])" + re.escape(s) + r"(?![\w-])"
            elif classify(s) in ("ipv4", "ipv6", "mac"):
                # An address only on its own: ::1 is not a part of fe80::1a.
                pattern = r"(?<![0-9A-Fa-f:.])" + re.escape(s) + r"(?![0-9A-Fa-f:.])"
            else:
                pattern = re.escape(s)
            text = re.sub(
                pattern,
                lambda _m, s=s: self.placeholder(s),
                text,
                flags=re.IGNORECASE,
            )
        text = TAILNET.sub(lambda m: self.placeholder(m.group(1).lower(), "domain"), text)
        text = LABEL.sub(
            lambda m: m.group(1) + self.placeholder(m.group(2), "label") + m.group(3), text
        )
        text = MAC_VOLUME.sub(lambda m: m.group(1) + self.placeholder(m.group(2), "macvolume"), text)
        text = VOLUME_ID.sub(
            lambda m: m.group(1) + self.placeholder(m.group(2), "volume") + m.group(3), text
        )
        text = IPV4.sub(lambda m: self.ipv4(m.group(1)), text)
        text = MAC.sub(lambda m: self.mac(m.group(1)), text)
        text = BRIDGE_ID.sub(lambda m: m.group(1) + self.bridge_mac(m.group(2)), text)
        text = IPV6.sub(lambda m: self.ipv6(m.group(1)), text)
        text = IPV6_HEX.sub(lambda m: self.ipv6_hex(m.group(1)), text)
        text = UUID.sub(lambda m: self.uuid(m.group(1)), text)
        text = UDID.sub(lambda m: self.udid(m.group(1)), text)
        text = SERIAL_FIELD.sub(
            lambda m: m.group(1) + self.serial(m.group(2)) + m.group(3), text
        )
        text = DISK_ID.sub(lambda m: m.group(1) + self.disk(m.group(2)), text)
        if self.darwin:
            text = HASH.sub(lambda m: self.hash(m.group(1)), text)
            text = self.software(text)
        return text

    def software(self, text):
        """text with each name of software outside Apple replaced, and the
        pid, status or port on the line of each one."""
        lines = []
        for line in text.split("\n"):
            replaced = False

            def bundle(m):
                nonlocal replaced
                if third_party(m.group(1)):
                    replaced = True
                    return self.placeholder(m.group(1), "bundle")
                return m.group(1)

            def entry(m):
                nonlocal replaced
                if m.group(2).startswith(("com.apple", "Apple")):
                    return m.group(0)
                replaced = True
                return m.group(1) + "/" + self.placeholder(m.group(2), "software")

            line = BUNDLE_ID.sub(bundle, line)
            line = SOFTWARE_DIR.sub(entry, line)
            # The app's name only: the flags on that line are not its own.
            line = APP_DESC.sub(
                lambda m: m.group(1)
                + (m.group(2) if apple_name(m.group(2)) else self.placeholder(m.group(2), "software")),
                line,
            )
            line = AGENT_DOMAIN.sub(
                lambda m: m.group(1)
                + (m.group(2) if apple_agent(m.group(2)) else self.placeholder(m.group(2), "vendor")),
                line,
            )
            if replaced:
                line = FIELD_NUMBER.sub(self.number, line)
            lines.append(line)
        return "\n".join(lines)

    def ssh_key(self, m):
        """An OpenSSH key line with a placeholder blob and comment."""
        line = m.group(1) + m.group(2) + self.ssh_blob(m.group(3))
        comment = m.group(5)
        if comment:
            if not re.fullmatch(r"user\d+@host\.example", comment):
                comment = self.placeholder("comment:" + comment, "keycomment")
            line += m.group(4) + comment
        return line

    def key_options(self, line):
        """line with placeholders in the options before its key, if it is
        an authorized_keys line: each environment value and each command.
        A from= address goes through the address rules."""
        m = SSH_KEY.search(line)
        if not m or m.start() == 0:
            return line

        def env(o):
            if re.fullmatch(r"redacted\d+", o.group(2)):
                return o.group(0)
            value = self.placeholder("env:" + o.group(2), "word")
            return f'environment="{o.group(1)}={value}"'

        def command(o):
            if re.fullmatch(r"/usr/local/bin/command\d+", o.group(1)):
                return o.group(0)
            return f'command="{self.placeholder("command:" + o.group(1), "command")}"'

        options = ENV_OPTION.sub(env, line[: m.start()])
        options = COMMAND_OPTION.sub(command, options)
        return options + line[m.start() :]

    def ssh_blob(self, blob):
        """The placeholder of a key blob. It has the same wire fields as the
        key, with the same lengths, so the type and the key length that a
        collector reads from it stay the same. The key's own bytes are
        replaced by bytes that come from a counter."""
        if blob in self.key_blobs:
            return blob
        if blob in self.seen:
            return self.seen[blob]
        n = len(self.real_blobs) + 1
        self.real_blobs.add(blob)
        try:
            raw = base64.b64decode(blob, validate=True)
            fields = wire_fields(raw)
        except ValueError:
            fields = None
        if not fields or fields[0].decode(errors="replace").endswith("-cert-v01@openssh.com"):
            # A certificate, or a blob whose fields do not parse: keep only
            # the type string in front, and fill the rest.
            raw = base64.b64decode(blob + "===")
            head = b""
            if len(raw) >= 4 and len(raw) >= 4 + int.from_bytes(raw[:4], "big"):
                head = raw[: 4 + int.from_bytes(raw[:4], "big")]
            new = head + filler(n, 0, len(raw) - len(head))
        else:
            kind = fields[0].decode(errors="replace")
            # The type, and the curve of an ecdsa key or the exponent of an
            # rsa key, are the same for many hosts. The rest is the key.
            keep = 2 if kind.startswith(("ecdsa-", "sk-ecdsa-", "ssh-rsa")) else 1
            out = []
            for i, f in enumerate(fields):
                if i < keep:
                    out.append(f)
                    continue
                g = bytearray(filler(n, i, len(f)))
                if g and f[0] == 0:
                    # An mpint with a high bit: keep the 0 and the high bit,
                    # so the length of an rsa modulus stays the same.
                    g[0] = 0
                    if len(g) > 1:
                        g[1] |= 0x80
                elif g and f[0] == 4 and kind.startswith(("ecdsa-", "sk-ecdsa-")):
                    g[0] = 4
                elif g:
                    g[0] &= 0x7F
                out.append(bytes(g))
            new = b"".join(len(f).to_bytes(4, "big") + f for f in out)
        placeholder = base64.b64encode(new).decode()
        self.seen[blob] = placeholder
        self.key_blobs.add(placeholder)
        return placeholder

    def number(self, m):
        """The placeholder of a pid, status or port of third-party software.
        0 stays 0, as launchctl's "not running"."""
        value = m.group(1)
        if value in ("0", "0x0"):
            return value
        kind = "port" if value.startswith("0x") else "number"
        return self.placeholder(kind + ":" + value, kind)

    def version_file(self, text):
        """scrub for a file that holds only a version, such as a kernel
        module's: a version is kept as it is, and anything else is
        scrubbed."""
        if VERSION_FIELD.fullmatch(text.strip()):
            return text
        return self.scrub(text)

    def packages(self, text):
        """scrub for a package listing: the version field of each line,
        the second field, is kept as it is, and the other fields are
        scrubbed."""
        out = []
        for line in text.splitlines(keepends=True):
            body = line.rstrip("\r\n")
            fields = body.split("\t")
            for i, field in enumerate(fields):
                if i == 1 and VERSION_FIELD.fullmatch(field):
                    continue
                fields[i] = self.scrub(field)
            out.append("\t".join(fields) + line[len(body) :])
        return "".join(out)

    def ipv4(self, value):
        try:
            ip = ipaddress.IPv4Address(value)
        except ValueError:
            return value
        keep = (
            ip.is_loopback
            or ip.is_unspecified
            or ip in ipaddress.IPv4Network("192.0.2.0/24")
            or ip in ipaddress.IPv4Network("255.0.0.0/8")
        )
        return value if keep else self.placeholder(value)

    def ipv6(self, value):
        """The placeholder of an IPv6 address, or value if it is not one,
        or it is loopback, unspecified or a documentation address."""
        ip = real_ipv6(value)
        if ip is None:
            return value
        return self.placeholder(str(ip), "ipv6")

    def ipv6_hex(self, value):
        """ipv6 for the no-colon form of /proc/net/if_inet6."""
        ip = real_ipv6(":".join(value[i : i + 4] for i in range(0, 32, 4)))
        if ip is None:
            return value
        return ipaddress.IPv6Address(self.placeholder(str(ip), "ipv6")).exploded.replace(":", "")

    def mac(self, value):
        if value.lower() in ("00:00:00:00:00:00", "ff:ff:ff:ff:ff:ff"):
            return value
        if value.lower().startswith("02:00:00:00:"):
            return value
        return self.placeholder(value.lower())

    def bridge_mac(self, value):
        """mac for a MAC with no leading zeros, in the same form."""
        padded = ":".join(g.zfill(2) for g in value.split(":"))
        return ":".join(g.lstrip("0") or "0" for g in self.mac(padded).split(":"))

    def uuid(self, value):
        """The placeholder of a UUID, in the separator form it came in."""
        sep = re.search(UUID_SEP, value).group(0)
        canonical = re.sub(UUID_SEP, "-", value).lower()
        if canonical.startswith("00000000-0000-4000-8000-"):
            return value
        return self.placeholder(canonical, "uuid").replace("-", sep)

    def udid(self, value):
        """The placeholder of an Apple provisioning UDID, in its form."""
        if value.startswith(UDID_PLACEHOLDER):
            return value
        return self.placeholder(value.upper(), "udid")

    def serial(self, value):
        """The placeholder of the serial in a serial-number field."""
        if re.fullmatch(r"redacted\d+", value):
            return value
        return self.placeholder(value, "word")

    def hash(self, value):
        """The placeholder of a long hash, with its length and its case."""
        if HASH_PLACEHOLDER.fullmatch(value):
            return value
        if value.lower() in self.seen:
            return self.seen[value.lower()]
        n = self.count.get("hash", 0) + 1
        self.count["hash"] = n
        new = format(n, "x").rjust(len(value), "0")
        if value.isupper():
            new = new.upper()
        self.seen[value.lower()] = new
        return new

    def disk(self, value):
        """The placeholder of a disk's UUID, label or by-id name. It has no
        "-", which an escaped unit name reads as "/"."""
        if re.fullmatch(r"disk\d+", value):
            return value
        return self.placeholder("disk:" + value, "disk")


def wire_fields(raw):
    """The length-prefixed strings of an OpenSSH key blob, or None."""
    fields = []
    while raw:
        if len(raw) < 4:
            return None
        n = int.from_bytes(raw[:4], "big")
        if len(raw) < 4 + n:
            return None
        fields.append(raw[4 : 4 + n])
        raw = raw[4 + n :]
    return fields


def filler(n, i, size):
    """size bytes that come from the counters n and i, not from a host."""
    out = b""
    block = 0
    while len(out) < size:
        out += hashlib.sha256(f"gohai fixture key {n} {i} {block}".encode()).digest()
        block += 1
    return out[:size]


def classify(value):
    """The kind of placeholder that value gets."""
    try:
        ip = ipaddress.ip_address(value)
        return "ipv4" if ip.version == 4 else "ipv6"
    except ValueError:
        pass
    if MAC.fullmatch(value):
        return "mac"
    if UUID.fullmatch(value):
        return "uuid"
    if HEX_ID.fullmatch(value):
        return "hexid"
    if value.startswith("/"):
        return "path"
    return "word"


def apple_volume(text, start):
    """Whether the /Volumes/ at start in text is one of Apple's: its path
    starts with /System or /Library/Developer/CoreSimulator, so that
    /Users/example/System/Volumes/x is not."""
    for prefix in APPLE_VOLUME_PREFIXES:
        if text.endswith(prefix, 0, start):
            before = text[: start - len(prefix)].rsplit("\n", 1)[-1]
            if PATH_START.search(before):
                return True
    return False


def public_address(value):
    """Whether value is an address that names no host, such as ::1,
    127.0.0.1 or the all-zero MAC of lo, which a host lists as its own
    but is the same on each."""
    if value.lower() in ("00:00:00:00:00:00", "ff:ff:ff:ff:ff:ff"):
        return True
    try:
        ip = ipaddress.ip_address(value)
    except ValueError:
        return False
    return ip.is_loopback or ip.is_unspecified


def real_ipv6(value):
    """The address of value, if it is an IPv6 address that names a host:
    not loopback, not unspecified and not in 2001:db8::/32."""
    try:
        ip = ipaddress.IPv6Address(value)
    except ValueError:
        return None
    if ip.is_loopback or ip.is_unspecified or ip in DOC_V6:
        return None
    return ip


def apple_name(name):
    """Whether a plain name of software is Apple's own."""
    return name.startswith(("Apple", "com.apple"))


def apple_agent(domain):
    """Whether a network agent's domain is Apple's own, such as
    NetworkExtension or ids501."""
    return domain in APPLE_AGENT_DOMAINS or apple_name(domain) or re.fullmatch(r"ids\d+", domain)


def third_party(name):
    """Whether a reverse-DNS name is software that is not Apple's."""
    return not (
        name in APPLE
        # A version, such as the xnu-12377.121.10 of the kernel's version
        # string: each name after the first is a number.
        or all(part.isdigit() for part in name.split(".")[1:])
        or name.split(".", 1)[0] in SYSCTL
        or "com.apple." in name
        or name.startswith("com.example.service.")
    )


def leaked(secret, text):
    """Whether text still holds secret, in any case. A word counts only on
    its own, as scrub replaces it: "admin" in "administrators" is not it.
    """
    if classify(secret) == "word":
        pattern = r"(?<![\w-])" + re.escape(secret) + r"(?![\w-])"
        return re.search(pattern, text, re.IGNORECASE) is not None
    return secret.lower() in text.lower()


def distro(raw):
    """The host's <id>-<version>, from its os-release or SystemVersion.plist."""
    for rel in ("etc/os-release", "usr/lib/os-release"):
        f = raw / "fs" / rel
        if f.is_file():
            fields = {}
            for line in f.read_text().splitlines():
                key, _, val = line.partition("=")
                fields[key] = val.strip().strip('"')
            return f"{fields['ID']}-{fields['VERSION_ID']}"
    plist = raw / "fs/System/Library/CoreServices/SystemVersion.plist"
    version = plistlib.loads(plist.read_bytes())["ProductVersion"]
    return "macos-" + ".".join(version.split(".")[:2])


def manifest(path):
    """Each line of sources.txt as (collectors, os, kind, argument)."""
    lines = []
    for line in path.read_text().splitlines():
        if not line.strip() or line.startswith("#"):
            continue
        names, os_name, kind, arg = line.split(None, 3)
        lines.append((names.split(","), os_name, kind, arg))
    return lines


def main(raw, sources, collectors_dir):
    raw = pathlib.Path(raw)
    collectors_dir = pathlib.Path(collectors_dir)
    lines = manifest(pathlib.Path(sources))
    named = sorted({n for names, *_ in lines for n in names if n != "*"})
    name = distro(raw)
    # A user named for the distro, such as ubuntu, is not private, and
    # replacing it would break the os-release that gives the family.
    public = set(re.split(r"[-.]", name.lower()))
    secrets = [
        s
        for s in (raw / "secrets").read_text().splitlines()
        if s.lower() not in public
    ]
    host_os = "darwin" if name.startswith("macos-") else "linux"
    scrubber = Scrubber(secrets, darwin=host_os == "darwin")
    files = [p for p in (raw / "fs").rglob("*") if p.is_file() or p.is_dir()]
    links = [p for p in (raw / "link").rglob("*") if p.is_file()]
    commands = {}
    for p in (raw / "exec").glob("*.line"):
        commands[p.read_text()] = p.with_suffix("")

    out_dirs = {c: collectors_dir / c / "testdata" / name for c in named}
    for d in out_dirs.values():
        shutil.rmtree(d, ignore_errors=True)

    def write(collector, rel, data):
        # A path or a command line can hold a private value too, such as
        # /var/log/<host>.log or ping <host>.
        dest = out_dirs[collector] / scrubber.scrub(rel)
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_text(scrubber.scrub(data), errors="surrogateescape")

    for names, os_name, kind, arg in lines:
        if os_name != host_os:
            continue
        targets = named if names == ["*"] else names
        for c in targets:
            if kind in ("file", "glob", "dir", "exists"):
                for p in files:
                    host_path = "/" + str(p.relative_to(raw / "fs"))
                    match = (
                        fnmatch.fnmatchcase(host_path, arg)
                        if kind in ("glob", "exists")
                        else host_path == arg
                    )
                    if not match:
                        continue
                    if kind == "dir" or (kind == "exists" and p.is_dir()):
                        write(c, "fs" + host_path + "/.keep", "")
                    elif kind == "exists":
                        # Only that the path is there: a socket or a
                        # device has no content to keep.
                        write(c, "fs" + host_path, "")
                    elif p.is_file():
                        data = p.read_bytes().decode(errors="surrogateescape")
                        if fnmatch.fnmatchcase(host_path, MODULE_VERSION):
                            # The version stays, so a row reads the real one.
                            dest = out_dirs[c] / ("fs" + host_path)
                            dest.parent.mkdir(parents=True, exist_ok=True)
                            dest.write_text(scrubber.version_file(data), errors="surrogateescape")
                        else:
                            write(c, "fs" + host_path, data)
            elif kind == "link":
                # Each link is a file under link/ that holds its target.
                for p in links:
                    host_path = "/" + str(p.relative_to(raw / "link"))
                    if fnmatch.fnmatchcase(host_path, arg):
                        write(c, "link" + host_path, p.read_text().strip())
            elif kind in ("exec", "execgrep", "execv"):
                line = {
                    "exec": lambda: arg,
                    "execgrep": lambda: arg.split(None, 1)[1],
                    # The first character separates the arguments.
                    "execv": lambda: " ".join(arg[1:].split(arg[0])),
                }[kind]()
                if line not in commands:
                    continue
                base = commands[line]
                escaped = urllib.parse.quote(scrubber.scrub(line), safe="-._~=:,@+")
                data = base.with_suffix(".out").read_bytes().decode(errors="surrogateescape")
                if line.startswith(PACKAGE_LISTERS):
                    # Each line's version stays, so a row reads the real one.
                    dest = out_dirs[c] / ("exec/" + escaped)
                    dest.parent.mkdir(parents=True, exist_ok=True)
                    dest.write_text(scrubber.packages(data), errors="surrogateescape")
                else:
                    write(c, "exec/" + escaped, data)
                if base.with_suffix(".exit").is_file():
                    write(c, "exec/" + escaped + ".exit", base.with_suffix(".exit").read_text())
                    stderr = base.with_suffix(".err")
                    if stderr.is_file() and stderr.read_text().strip():
                        write(c, "exec/" + escaped + ".stderr", stderr.read_text())

    leaks = []
    for d in out_dirs.values():
        for f in d.rglob("*"):
            if not f.is_file():
                continue
            rel = str(f.relative_to(d))
            # A command line is in its file name, escaped.
            text = urllib.parse.unquote(rel) + "\n" + f.read_text(errors="surrogateescape")
            for s in scrubber.secrets:
                if leaked(s, text):
                    leaks.append((f, classify(s), len(s)))
            for m in IPV6.finditer(text):
                if real_ipv6(m.group(1)) is not None:
                    leaks.append((f, "ipv6", len(m.group(1))))
            for m in IPV6_HEX.finditer(text):
                v = m.group(1)
                if real_ipv6(":".join(v[i : i + 4] for i in range(0, 32, 4))):
                    leaks.append((f, "ipv6", len(v)))
            for m in BRIDGE_ID.finditer(text):
                padded = ":".join(g.zfill(2) for g in m.group(2).lower().split(":"))
                if not (padded.startswith("02:00:00:00:") or public_address(padded)):
                    leaks.append((f, "mac", len(m.group(2))))
            for m in UUID.finditer(text):
                canonical = re.sub(UUID_SEP, "-", m.group(1))
                if not canonical.startswith("00000000-0000-4000-8000-"):
                    leaks.append((f, "uuid", len(m.group(1))))
            for m in UDID.finditer(text):
                if not m.group(1).startswith(UDID_PLACEHOLDER):
                    leaks.append((f, "udid", len(m.group(1))))
            for m in SERIAL_FIELD.finditer(text):
                if not re.fullmatch(r"redacted\d+", m.group(2)):
                    leaks.append((f, "serial", len(m.group(2))))
            for m in KEY_BLOB.finditer(text):
                if m.group(1) not in scrubber.key_blobs:
                    leaks.append((f, "ssh key", len(m.group(1))))
            for blob in scrubber.real_blobs:
                if blob in text:
                    leaks.append((f, "ssh key", len(blob)))
            for m in TAILNET.finditer(text):
                leaks.append((f, "vpn domain", len(m.group(1))))
            for m in LABEL.finditer(text):
                if not re.fullmatch(r"label\d+", m.group(2)):
                    leaks.append((f, "label", len(m.group(2))))
            for m in VOLUME_LEAK.finditer(text):
                if not re.fullmatch(r"Volume \d+", m.group(1)) and not apple_volume(
                    text, m.start()
                ):
                    leaks.append((f, "volume name", len(m.group(1))))
            for m in VOLUME_ID.finditer(text):
                if not re.fullmatch(r"0000-[0-9A-F]{4}", m.group(2)):
                    leaks.append((f, "volume id", len(m.group(2))))
            for m in DISK_ID.finditer(text):
                if not re.fullmatch(r"disk\d+", m.group(2)):
                    leaks.append((f, "disk id", len(m.group(2))))
            if host_os == "darwin":
                for m in HASH.finditer(text):
                    if not HASH_PLACEHOLDER.fullmatch(m.group(1)):
                        leaks.append((f, "hash", len(m.group(1))))
                for m in BUNDLE_ID.finditer(text):
                    if third_party(m.group(1)):
                        leaks.append((f, "bundle", len(m.group(1))))
                for m in APP_DESC_LEAK.finditer(text):
                    if not (apple_name(m.group(1)) or re.fullmatch(r"Software \d+", m.group(1))):
                        leaks.append((f, "software", len(m.group(1))))
                for m in AGENT_DOMAIN.finditer(text):
                    if not (apple_agent(m.group(2)) or re.fullmatch(r"Vendor\d+", m.group(2))):
                        leaks.append((f, "vendor", len(m.group(2))))
    if leaks:
        for d in out_dirs.values():
            shutil.rmtree(d, ignore_errors=True)
        for f, kind, size in leaks:
            print(
                f"leak: {f}: a private {kind} of {size} characters is left",
                file=sys.stderr,
            )
        return 1
    print(f"{name}: wrote testdata for {len(named)} collectors")
    return 0


if __name__ == "__main__":
    sys.exit(main(*sys.argv[1:]))
