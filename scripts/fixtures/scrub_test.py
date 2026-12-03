"""Tests of scrub.py. Run: python3 -I scripts/fixtures/scrub_test.py"""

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


if __name__ == "__main__":
    unittest.main()
