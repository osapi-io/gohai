"""Tests of scrub.py. Run: python3 -I scripts/fixtures/scrub_test.py"""

import base64
import contextlib
import io
import pathlib
import sys
import tempfile
import unittest
import urllib.parse

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import scrub  # noqa: E402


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


if __name__ == "__main__":
    unittest.main()
