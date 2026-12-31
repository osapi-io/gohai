"""Tests of scrub.py. Run: python3 -I scripts/fixtures/scrub_test.py"""

import base64
import contextlib
import importlib.util
import io
import pathlib
import tempfile
import unittest
import unittest.mock
import urllib.parse

# python3 -I does not put the directory of the test on the path, so the
# test loads scrub.py from that directory by its path.
_SPEC = importlib.util.spec_from_file_location(
    "scrub", pathlib.Path(__file__).resolve().parent / "scrub.py"
)
scrub = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(scrub)


class SoftwareTest(unittest.TestCase):
    """The macOS rule for names of software that is not Apple's."""

    def test_names(self):
        tests = [
            ("a third-party label", "io.example.agent", False),
            ("a digit-led app id", "com.0example.app.launcher", False),
            ("a digit-led vendor", "com.1example.agent.x", False),
            ("a vendor with a digit and a dash", "org.2-example.helper.x", False),
            ("an Apple label", "com.apple.kec.corecrypto", True),
            ("the kernel version", "root:xnu-12377.121.10~1/RELEASE_ARM64_T6000", True),
        ]
        for name, text, kept in tests:
            with self.subTest(name):
                got = scrub.Scrubber([], darwin=True).scrub(text)
                if kept:
                    self.assertEqual(text, got)
                else:
                    self.assertNotIn(text, got)
                    self.assertIn("com.example.service.1", got)


class KindTest(unittest.TestCase):
    """The exists and execv kinds of sources.txt, written to testdata."""

    def test_kinds(self):
        quoted = urllib.parse.quote(
            'sh -c command -v "$1" sh example-tool', safe="-._~=:,@+"
        )
        tests = [
            (
                "exists: a socket is an empty file",
                "exists /run/example.sock",
                {"fs/run/example.sock": ""},
                {"fs/run/example.sock": ""},
            ),
            (
                "exists: a directory keeps a .keep",
                "exists /opt/example",
                {"fs/opt/example/": None},
                {"fs/opt/example/.keep": ""},
            ),
            (
                "exists: a glob matches each path",
                "exists /run/user/*/example.sock",
                {"fs/run/user/4242/example.sock": ""},
                {"fs/run/user/4242/example.sock": ""},
            ),
            (
                "exists: a file's content is not kept",
                "exists /run/example.pid",
                {"fs/run/example.pid": "4242\n"},
                {"fs/run/example.pid": ""},
            ),
            (
                "execv: a line split at its first character",
                'execv |sh|-c|command -v "$1"|sh|example-tool',
                {
                    "exec/1.line": 'sh -c command -v "$1" sh example-tool',
                    "exec/1.out": "/usr/bin/example-tool\n",
                },
                {"exec/" + quoted: "/usr/bin/example-tool\n"},
            ),
            (
                "execv: a failed line keeps its exit status",
                'execv |sh|-c|command -v "$1"|sh|example-tool',
                {
                    "exec/1.line": 'sh -c command -v "$1" sh example-tool',
                    "exec/1.out": "",
                    "exec/1.exit": "1",
                },
                {"exec/" + quoted: "", "exec/" + quoted + ".exit": "1"},
            ),
            (
                "a kernel module's version file keeps its version",
                "glob /sys/module/*/version",
                {"fs/sys/module/example/version": "1.0.2.0-k\n"},
                {"fs/sys/module/example/version": "1.0.2.0-k\n"},
            ),
            (
                "a package listing keeps each version",
                "exec dpkg-query -W",
                {
                    "exec/1.line": "dpkg-query -W",
                    "exec/1.out": "example\t1.0.2.0-1\tamd64\n",
                },
                {"exec/dpkg-query%20-W": "example\t1.0.2.0-1\tamd64\n"},
            ),
        ]
        for name, source, raw_files, want in tests:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                tmp = pathlib.Path(tmp)
                raw = tmp / "raw"
                files = {
                    "fs/etc/os-release": 'ID=example\nVERSION_ID="1.0"\n',
                    "secrets": "",
                    **raw_files,
                }
                (raw / "exec").mkdir(parents=True)
                for rel, data in files.items():
                    path = raw / rel
                    if data is None:
                        path.mkdir(parents=True, exist_ok=True)
                        continue
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(data)
                sources = tmp / "sources.txt"
                sources.write_text(f"widget linux {source}\n")
                out = tmp / "collectors"
                with contextlib.redirect_stdout(io.StringIO()):
                    code = scrub.main(raw, sources, out)
                self.assertEqual(0, code)
                got_dir = out / "widget" / "testdata" / "example-1.0"
                got = {
                    str(f.relative_to(got_dir)): f.read_text()
                    for f in got_dir.rglob("*")
                    if f.is_file()
                }
                self.assertEqual(want, got)


class SSHKeyTest(unittest.TestCase):
    """An OpenSSH key line becomes a placeholder of the same shape."""

    def test_key(self):
        # A made-up ed25519 blob and comment, used nowhere else.
        line = (
            "ssh-ed25519 "
            "AAAAC3NzaC1lZDI1NTE5AAAAIK0Q6ZJ7nQm6fE2sC0n9i1JvYv4w7Yq9Qm8lM2p3xQyZ "
            "alice@example-box"
        )
        tests = [
            ("a key and its comment", line, "user1@host.example"),
            ("a key with no comment", " ".join(line.split()[:2]), None),
        ]
        for name, text, comment in tests:
            with self.subTest(name):
                sc = scrub.Scrubber([])
                got = sc.scrub(text)
                fields = got.split()
                self.assertEqual("ssh-ed25519", fields[0])
                self.assertNotIn(text.split()[1], got)
                self.assertEqual(comment, fields[2] if len(fields) > 2 else None)
                old = scrub.wire_fields(base64.b64decode(text.split()[1]))
                new = scrub.wire_fields(base64.b64decode(fields[1]))
                self.assertEqual([len(f) for f in old], [len(f) for f in new])
                self.assertEqual(old[0], new[0])
                self.assertEqual(got, sc.scrub(got))


def invented_blob(kind, *fields):
    """A key or certificate blob of invented bytes: the type, then each
    field as a length-prefixed string."""
    parts = [kind.encode()] + list(fields)
    return base64.b64encode(
        b"".join(len(p).to_bytes(4, "big") + p for p in parts)
    ).decode()


class KeyLineTest(unittest.TestCase):
    """Key lines that the first key rule missed."""

    def test_lines(self):
        ed448 = invented_blob("ssh-ed448", bytes(range(57)))
        xmss = invented_blob("ssh-xmss@openssh.com", b"XMSS-EXAMPLE", bytes(range(64)))
        cert = invented_blob(
            "ssh-ed25519-cert-v01@openssh.com",
            bytes(range(32)),
            bytes(range(32, 64)),
            b"\x00" * 12,
            b"example-key-id",
        )
        tests = [
            # (name, line, type, what must be gone, what must stay)
            ("a CRLF line keeps its CR", "ssh-ed448 " + ed448 + " carol@example-box\r\n",
             "ssh-ed448", [ed448, "carol"], ["user1@host.example\r\n"]),
            ("a certificate", "ssh-ed25519-cert-v01@openssh.com " + cert + " dave@example-box",
             "ssh-ed25519-cert-v01@openssh.com", [cert, "dave"], []),
            ("an xmss key", "ssh-xmss@openssh.com " + xmss,
             "ssh-xmss@openssh.com", [xmss], []),
        ]
        for name, line, kind, gone, kept in tests:
            with self.subTest(name):
                sc = scrub.Scrubber([])
                got = sc.scrub(line)
                self.assertTrue(got.startswith(kind + " "))
                for text in gone:
                    self.assertNotIn(text, got)
                for text in kept:
                    self.assertIn(text, got)
                blob = got.split()[1]
                self.assertEqual(
                    len(base64.b64decode(line.split()[1])), len(base64.b64decode(blob))
                )
                # The type string in the blob stays, so the key's type does.
                self.assertTrue(base64.b64decode(blob)[4:].startswith(kind.encode()))
                self.assertEqual(got, sc.scrub(got))

    def test_options(self):
        key = invented_blob("ssh-ed25519", bytes(range(32)))
        line = (
            'environment="EXAMPLE_TOKEN=invented-secret",'
            'command="/opt/example/bin/run --user erin",'
            'from="198.51.100.7" ssh-ed25519 ' + key + " erin@example-box"
        )
        sc = scrub.Scrubber([])
        got = sc.scrub(line)
        for text in ("invented-secret", "/opt/example", "erin", key):
            with self.subTest(text):
                self.assertNotIn(text, got)
        self.assertIn('environment="EXAMPLE_TOKEN=redacted1"', got)
        self.assertIn('command="/usr/local/bin/command1"', got)
        self.assertEqual(got, sc.scrub(got))


class KeyLeakTest(unittest.TestCase):
    """The leak check flags a key blob that no key rule scrubbed."""

    def test_leak(self):
        key = invented_blob("ssh-ed25519", bytes(range(32)))
        tests = [
            ("a key in a JSON field is a leak", '{"key": "' + key + '"}\n', 1),
            ("a scrubbed key line is not", "ssh-ed25519 " + key + " x@example-box\n", 0),
        ]
        for name, data, want in tests:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                tmp = pathlib.Path(tmp)
                raw = tmp / "raw"
                (raw / "exec").mkdir(parents=True)
                (raw / "fs/etc").mkdir(parents=True)
                (raw / "fs/etc/os-release").write_text('ID=example\nVERSION_ID="1.0"\n')
                (raw / "fs/etc/example.conf").write_text(data)
                (raw / "secrets").write_text("")
                sources = tmp / "sources.txt"
                sources.write_text("widget linux file /etc/example.conf\n")
                with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                    code = scrub.main(raw, sources, tmp / "collectors")
                self.assertEqual(want, code)


class HashTest(unittest.TestCase):
    """A long hash on macOS becomes zeros and a counter."""

    def test_hash(self):
        digest = "ABCDEF0123456789" * 4
        tests = [
            ("a macOS boot-object hash", True,
             "kern.bootobjectspath: /boot/" + digest,
             "kern.bootobjectspath: /boot/" + "1".rjust(64, "0")),
            ("ioreg data after < is not a hash", True,
             "<" + digest.lower() + ">", "<" + digest.lower() + ">"),
            ("a Linux binfmt magic is the distro's", False,
             "magic " + digest, "magic " + digest),
        ]
        for name, darwin, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([], darwin=darwin).scrub(text))


class UDIDTest(unittest.TestCase):
    """An Apple provisioning UDID becomes zeros and a counter, and the leak
    check finds one that is left."""

    def test_scrub(self):
        tests = [
            ("system_profiler's provisioning UDID",
             '"provisioning_UDID" : "00008103-000A1B2C3D4E5F60"',
             '"provisioning_UDID" : "00000000-0000000000000001"'),
            ("a placeholder stays", "00000000-0000000000000001", "00000000-0000000000000001"),
            ("a UUID is not a UDID", "00000000-0000-4000-8000-000000000001",
             "00000000-0000-4000-8000-000000000001"),
        ]
        for name, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([], darwin=True).scrub(text))

    def test_leak(self):
        tests = [
            ("a UDID that no rule scrubbed is a leak", "00008103-000A1B2C3D4E5F60", 1),
            ("a placeholder is not", "00000000-0000000000000001", 0),
        ]
        for name, value, want in tests:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                tmp = pathlib.Path(tmp)
                raw = tmp / "raw"
                (raw / "exec").mkdir(parents=True)
                (raw / "fs/etc").mkdir(parents=True)
                (raw / "fs/etc/os-release").write_text('ID=example\nVERSION_ID="1.0"\n')
                (raw / "fs/etc/example.conf").write_text(value + "\n")
                (raw / "secrets").write_text("")
                sources = tmp / "sources.txt"
                sources.write_text("widget linux file /etc/example.conf\n")
                with unittest.mock.patch.object(scrub.Scrubber, "udid", lambda _s, v: v), \
                        contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                    code = scrub.main(raw, sources, tmp / "collectors")
                self.assertEqual(want, code)


class SerialFieldTest(unittest.TestCase):
    """The value of a JSON field named for a serial number becomes a
    placeholder, and the leak check finds one that is left."""

    def test_scrub(self):
        tests = [
            ("a display's serial from system_profiler",
             '"_spdisplays_display-serial-number" : "0a1b2c3d"',
             '"_spdisplays_display-serial-number" : "redacted1"'),
            ("a serial_number field", '"serial_number": "C02EXAMPLE01"', '"serial_number": "redacted1"'),
            ("a placeholder stays", '"serial_number" : "redacted4"', '"serial_number" : "redacted4"'),
            ("a field that names no serial number stays", '"_spdisplays_displayID" : "2"',
             '"_spdisplays_displayID" : "2"'),
        ]
        for name, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([], darwin=True).scrub(text))

    def test_leak(self):
        tests = [
            ("a serial that no rule scrubbed is a leak", '{"serial_number": "C02EXAMPLE01"}', 1),
            ("a placeholder is not", '{"serial_number": "redacted1"}', 0),
        ]
        for name, value, want in tests:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                tmp = pathlib.Path(tmp)
                raw = tmp / "raw"
                (raw / "exec").mkdir(parents=True)
                (raw / "fs/etc").mkdir(parents=True)
                (raw / "fs/etc/os-release").write_text('ID=example\nVERSION_ID="1.0"\n')
                (raw / "fs/etc/example.conf").write_text(value + "\n")
                (raw / "secrets").write_text("")
                sources = tmp / "sources.txt"
                sources.write_text("widget linux file /etc/example.conf\n")
                with unittest.mock.patch.object(scrub.Scrubber, "serial", lambda _s, v: v), \
                        contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                    code = scrub.main(raw, sources, tmp / "collectors")
                self.assertEqual(want, code)


class AddressTest(unittest.TestCase):
    """The address, bridge id, DNS name, label and volume rules."""

    def test_scrub(self):
        tests = [
            (
                "a loopback secret stays, and a link-local server is whole",
                ["::1", "127.0.0.1"],
                "fe80::1:2:3:4 ::1 127.0.0.1",
                "2001:db8::1 ::1 127.0.0.1",
            ),
            (
                "a link-local and a global address of the host",
                ["fe80::1:2:3:4", "2001:db8:1::5", "::1"],
                "fe80::1:2:3:4 2001:db8:1::5 ::1",
                "2001:db8::1 2001:db8::2 ::1",
            ),
            (
                "a VPN's ts.net name, and a host in it, become example names",
                [],
                "search tail0000.ts.net\nhost.tail0000.ts.net",
                "search vpn1.example\nvpn2.example",
            ),
            (
                "a DNS domain of the host, in a search list and a full name",
                ["corp.example.org"],
                "search corp.example.org\nweb.corp.example.org",
                "search redacted1\nweb.redacted1",
            ),
            (
                "the volume ID that blkid gives",
                [],
                '/dev/vda1: UUID="ABCD-1234" TYPE="vfat"',
                '/dev/vda1: UUID="0000-0001" TYPE="vfat"',
            ),
            (
                "the labels that lsblk gives",
                [],
                '{"label": "my-data", "partlabel": "my-part"}',
                '{"label": "label1", "partlabel": "label2"}',
            ),
            (
                "the labels that blkid gives",
                [],
                '/dev/vda2: LABEL="my-data" PARTLABEL="my-part"',
                '/dev/vda2: LABEL="label1" PARTLABEL="label2"',
            ),
            (
                "Apple's system volumes stay",
                [],
                "/dev/disk3s6 on /System/Volumes/VM (apfs, local, noexec)\n"
                "/System/Volumes/VM/kernelcore\n"
                "/dev/disk3s5 on /System/Volumes/Data (apfs, local)",
                "/dev/disk3s6 on /System/Volumes/VM (apfs, local, noexec)\n"
                "/System/Volumes/VM/kernelcore\n"
                "/dev/disk3s5 on /System/Volumes/Data (apfs, local)",
            ),
            (
                "a file:// URL of a volume",
                [],
                "file:///Volumes/Example/notes.txt",
                "file:///Volumes/Volume 1/notes.txt",
            ),
            (
                "a top-level volume name in mount",
                [],
                "/dev/disk9s1 on /Volumes/Example Backup (apfs, local)",
                "/dev/disk9s1 on /Volumes/Volume 1 (apfs, local)",
            ),
            (
                "a macOS volume name in mount, df and a path",
                [],
                "/dev/disk9s1 on /Volumes/My Disk (apfs, local)\n"
                "/dev/disk9s1 10 1 9 10% /Volumes/My Disk\n"
                "/Volumes/My Disk/notes",
                "/dev/disk9s1 on /Volumes/Volume 1 (apfs, local)\n"
                "/dev/disk9s1 10 1 9 10% /Volumes/Volume 1\n"
                "/Volumes/Volume 1/notes",
            ),
            (
                "the volume ID that lsblk gives a vfat partition",
                [],
                '{"uuid": "ABCD-1234", "label": "EFI"}',
                '{"uuid": "0000-0001", "label": "label1"}',
            ),
            (
                "a host's ::1 is not a part of a neighbour's link-local",
                ["::1", "fe80::5a"],
                "fe80::1abc:12ff:fe34:5678 dev eth0 router\n",
                "2001:db8::1 dev eth0 router\n",
            ),
            (
                "the host's own link-local is still scrubbed",
                ["::1", "fe80::abcd:12ff:fe34:5678"],
                "inet6 fe80::abcd:12ff:fe34:5678/64 scope link\n",
                "inet6 2001:db8::1/64 scope link\n",
            ),
            (
                "lo's all-zero MAC stays, so lo has no MAC",
                ["00:00:00:00:00:00", "0a:bc:de:12:34:56"],
                "lo 00:00:00:00:00:00\neth0 0a:bc:de:12:34:56\n",
                "lo 00:00:00:00:00:00\neth0 02:00:00:00:00:01\n",
            ),
            (
                "an address right after the field of nmcli -t is scrubbed",
                ["fd12:3456::a", "corp.example.org"],
                "IP4.DNS[1]:10.1.2.3\nIP6.DNS[1]:fd12:3456::1\nIP6.DNS[2]:fe80::1%eth0\n"
                "IP6.DNS[3]:fd12:3456::a\nIP6.DNS[4]:::1\nIP4.DOMAIN[1]:corp.example.org\n",
                "IP4.DNS[1]:192.0.2.1\nIP6.DNS[1]:2001:db8::1\nIP6.DNS[2]:2001:db8::2%eth0\n"
                "IP6.DNS[3]:2001:db8::3\nIP6.DNS[4]:::1\nIP4.DOMAIN[1]:redacted1\n",
            ),
            (
                "an address right after a bracket is scrubbed",
                [],
                "[1]fd12:3456::1 eth0]fe80::1\n",
                "[1]2001:db8::1 eth0]2001:db8::2\n",
            ),
            (
                "a bridge id's MAC with no leading zeros is scrubbed",
                [],
                "bridge_id 8000.a:bc:de:1:34:56 designated_root 8000.a:bc:de:1:34:56\n",
                "bridge_id 8000.2:0:0:0:0:1 designated_root 8000.2:0:0:0:0:1\n",
            ),
            (
                "a bridge id names the same placeholder as its padded MAC",
                [],
                "address 0a:bc:de:01:34:56 bridge_id 8000.a:bc:de:1:34:56\n",
                "address 02:00:00:00:00:01 bridge_id 8000.2:0:0:0:0:1\n",
            ),
        ]
        for name, secrets, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber(secrets).scrub(text))

    def test_leak(self):
        tests = [
            ("a ts.net name", "search tail0000.ts.net\n", 1),
            ("an address right after the field of nmcli -t", "IP6.DNS[1]:fd12:3456::1\n", 1),
            ("an address right after a bracket", "[1]fd12:3456::1\n", 1),
            ("a volume ID", '{"uuid": "ABCD-1234"}\n', 1),
            ("a blkid volume ID", 'UUID="ABCD-1234"\n', 1),
            ("a label", '{"label": "my-data"}\n', 1),
            ("a macOS volume name", "/Volumes/My Disk/notes\n", 1),
            ("a volume in a file:// URL", "file:///Volumes/Example/notes\n", 1),
            ("a volume inside a longer path", "/private/mnt/Volumes/Example/notes\n", 1),
            (
                "Apple's system and simulator volumes are no leak",
                "/System/Volumes/VM/kernelcore\n"
                "/dev/disk3s6 on /System/Volumes/VM (apfs, local)\n"
                'path="/System/Volumes/Data/x"\n'
                "file:///System/Volumes/Preboot/x\n"
                "/Library/Developer/CoreSimulator/Volumes/iOS_0000/x\n",
                0,
            ),
            (
                "a System folder of a person's own",
                "/Users/example/System/Volumes/Backup/x\n",
                1,
            ),
            (
                "a CoreSimulator folder of a person's own",
                "/Users/example/Library/Developer/CoreSimulator/Volumes/Example/x\n",
                1,
            ),
        ]
        for name, data, want in tests:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                tmp = pathlib.Path(tmp)
                raw = tmp / "raw"
                (raw / "exec").mkdir(parents=True)
                (raw / "fs" / "etc").mkdir(parents=True)
                (raw / "fs" / "etc" / "os-release").write_text(
                    'ID=example\nVERSION_ID="1.0"\n'
                )
                (raw / "fs" / "etc" / "example.conf").write_text(data)
                (raw / "secrets").write_text("")
                sources = tmp / "sources.txt"
                sources.write_text("widget linux file /etc/example.conf\n")
                out = tmp / "collectors"
                # With the replacement off, the check must still find each leak.
                with (
                    unittest.mock.patch.object(scrub.Scrubber, "scrub", lambda _s, t: t),
                    contextlib.redirect_stderr(io.StringIO()),
                    contextlib.redirect_stdout(io.StringIO()),
                ):
                    code = scrub.main(raw, sources, out)
                self.assertEqual(want, code)
                written = (out / "widget" / "testdata" / "example-1.0").exists()
                self.assertEqual(want == 0, written)



class IPv4Test(unittest.TestCase):
    """Where a dotted quad is an address, and where it is a version."""

    def test_scrub(self):
        tests = [
            (
                "a full stop after an address ends the address",
                "peer 198.51.100.9.\n",
                "peer 192.0.2.1.\n",
            ),
            (
                "an address in a sentence is scrubbed",
                "at 198.51.100.7, then\n",
                "at 192.0.2.1, then\n",
            ),
            (
                "a run of five numbers is not an address",
                "build 1.2.3.4.5\n",
                "build 1.2.3.4.5\n",
            ),
            (
                "an address before a dash and a letter is an address",
                "via 198.51.100.7-gw\n",
                "via 192.0.2.1-gw\n",
            ),
            (
                "an address before an interface name is an address",
                "198.51.100.7-eth0 up\n",
                "192.0.2.1-eth0 up\n",
            ),
            (
                "an address after the word version is an address",
                "version 198.51.100.7 peer\n",
                "version 192.0.2.1 peer\n",
            ),
        ]
        for name, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([]).scrub(text))

    def test_version_file(self):
        tests = [
            ("a module's version stays", "1.0.2.0-k\n", "1.0.2.0-k\n"),
            ("a file that is not a version is scrubbed", "peer 198.51.100.7\n", "peer 192.0.2.1\n"),
        ]
        for name, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([]).version_file(text))

    def test_packages(self):
        tests = [
            (
                "the version field stays, the other fields are scrubbed",
                "example-tool\t3.10.20.4\tall\ttalks to 198.51.100.7\n",
                "example-tool\t3.10.20.4\tall\ttalks to 192.0.2.1\n",
            ),
            (
                "a field that is not a version is scrubbed",
                "example-tool\t198.51.100.7 x\n",
                "example-tool\t192.0.2.1 x\n",
            ),
        ]
        for name, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([]).packages(text))


class AppNameTest(unittest.TestCase):
    """The macOS rule for an app's name in plain words: the app that made a
    VPN, a content filter or a DNS proxy, and an agent's vendor domain, in
    ifconfig -v."""

    def test_names(self):
        tests = [
            (
                "a third-party VPN app is scrubbed, and the flags stay",
                'agent domain:NetworkExtension type:VPN flags:0xf desc:"VPN: Example Tunnel"\n',
                'agent domain:NetworkExtension type:VPN flags:0xf desc:"VPN: Software 1"\n',
            ),
            (
                "a content filter's app is scrubbed",
                'desc:"Content Filter: Example Guard"\n',
                'desc:"Content Filter: Software 1"\n',
            ),
            (
                "a DNS proxy's app is scrubbed",
                'desc:"DNS Proxy: Example Resolver"\n',
                'desc:"DNS Proxy: Software 1"\n',
            ),
            (
                "a vendor's agent domain is scrubbed",
                "agent domain:ExampleCorp type:ContentFilter flags:0x3\n",
                "agent domain:Vendor1 type:ContentFilter flags:0x3\n",
            ),
            (
                "Apple's agent domains stay",
                "agent domain:Skywalk type:NetIf\nagent domain:ids501 type:transport\n",
                "agent domain:Skywalk type:NetIf\nagent domain:ids501 type:transport\n",
            ),
            (
                "an app proxy's app is scrubbed",
                'desc:"App Proxy: Example Shield"\n',
                'desc:"App Proxy: Software 1"\n',
            ),
            (
                "a transparent proxy's app is scrubbed",
                'desc:"Transparent Proxy: Example Filter"\n',
                'desc:"Transparent Proxy: Software 1"\n',
            ),
            (
                "a relay's app is scrubbed",
                'desc:"Relay: Example Relay"\n',
                'desc:"Relay: Software 1"\n',
            ),
            (
                "a packet tunnel's app is scrubbed",
                'desc:"Packet Tunnel: Example Link"\n',
                'desc:"Packet Tunnel: Software 1"\n',
            ),
            (
                "an Apple VPN keeps its name",
                'desc:"VPN: Apple Example"\n',
                'desc:"VPN: Apple Example"\n',
            ),
        ]
        for name, text, want in tests:
            with self.subTest(name):
                self.assertEqual(want, scrub.Scrubber([], darwin=True).scrub(text))

    def test_leak(self):
        tests = [
            ("a VPN app", 'desc:"VPN: Example Tunnel"\n', "Example Tunnel"),
            ("a content filter's app", 'desc:"Content Filter: Example Guard"\n', "Example Guard"),
            ("a DNS proxy's app", 'desc:"DNS Proxy: Example Resolver"\n', "Example Resolver"),
            ("a vendor's agent domain", "agent domain:ExampleCorp type:VPN\n", "ExampleCorp"),
            ("an app proxy's app", 'desc:"App Proxy: Example Shield"\n', "Example Shield"),
            ("a packet tunnel's app", 'desc:"Packet Tunnel: Example Link"\n', "Example Link"),
        ]
        for name, data, private in tests:
            for noop in (False, True):
                with self.subTest(name, scrub_off=noop), tempfile.TemporaryDirectory() as tmp:
                    root = pathlib.Path(tmp)
                    raw, out = root / "raw", root / "out"
                    (raw / "fs/System/Library/CoreServices").mkdir(parents=True)
                    (raw / "exec").mkdir()
                    (raw / "fs/System/Library/CoreServices/SystemVersion.plist").write_bytes(
                        b'<?xml version="1.0"?><plist version="1.0"><dict>'
                        b"<key>ProductVersion</key><string>26.5</string></dict></plist>"
                    )
                    (raw / "exec/1.line").write_text("ifconfig -a -v")
                    (raw / "exec/1.out").write_text(data)
                    (raw / "secrets").write_text("")
                    sources = root / "sources.txt"
                    sources.write_text("network darwin exec ifconfig -a -v\n")
                    off = (
                        # With the replacement off, the check must still find the leak.
                        unittest.mock.patch.object(scrub.Scrubber, "scrub", lambda _s, t: t)
                        if noop
                        else contextlib.nullcontext()
                    )
                    with (
                        off,
                        contextlib.redirect_stderr(io.StringIO()),
                        contextlib.redirect_stdout(io.StringIO()),
                    ):
                        code = scrub.main(raw, sources, out)
                    if noop:
                        self.assertEqual(1, code)
                        continue
                    self.assertEqual(0, code)
                    got = (out / "network/testdata/macos-26.5/exec/ifconfig%20-a%20-v").read_text()
                    self.assertNotIn(private, got)


if __name__ == "__main__":
    unittest.main()
