"""Tests of scrub.py. Run: python3 -I scripts/fixtures/scrub_test.py"""

import pathlib
import sys
import unittest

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


if __name__ == "__main__":
    unittest.main()
