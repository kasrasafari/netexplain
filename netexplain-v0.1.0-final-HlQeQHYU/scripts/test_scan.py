"""Offline publication scan regressions. Never modify the project's index."""
from pathlib import Path
import subprocess
import tempfile
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import scan


class PublicationTest(unittest.TestCase):
    def test_denied_paths(self):
        for name in (".local/cache/a", "review_package/source.zip", "../other",
                     ".env.local", "KEY.PEM", "build.exe", "data.log"):
            with self.subTest(name=name), self.assertRaises(SystemExit):
                scan.allowed(name)

    def test_staged_bytes_and_cli_versions(self):
        for modern in (False, True):
            with self.subTest(modern=modern):
                locations = []

                def inspect(args, check):
                    self.assertTrue(check)
                    self.assertIn("--redact", args)
                    self.assertIn("dir" if modern else "--no-git", args)
                    root = Path(args[2] if modern else args[4])
                    locations.append(root)
                    self.assertEqual((root / "scripts/example").read_bytes(), b"index")

                with patch.object(scan, "git", return_value=b"index") as git, \
                        patch.object(scan.subprocess, "run", side_effect=inspect):
                    scan.scan("synthetic index", {"scripts/example": "deadbeef"}, modern)
                git.assert_called_once_with("cat-file", "blob", "deadbeef")
                self.assertFalse(locations[0].exists())

    def test_vulnerability_gate(self):
        for status, text, expected in [
            (0, "No vulnerabilities found.", 0),
            (0, "HTTP 403 Forbidden\nNo vulnerabilities found.", 2),
            (1, "HTTP 403", 2),
            (1, "lookup failed", 2),
            (0, "", 2),
            (0, "scanning...", 2),
            (3, "reachable vulnerability", 3),
        ]:
            with self.subTest(text=text), tempfile.NamedTemporaryFile(dir=".local/tmp") as log:
                log.write(text.encode())
                log.flush()
                result = subprocess.run(
                    ["bash", "scripts/check-vulnerability-result.sh", str(status), log.name],
                    capture_output=True, check=False)
                self.assertEqual(result.returncode, expected)

    def test_ignore_rules(self):
        names = ["review_package/NetExplain_Final_Review.zip", "inside-test.txt",
                 ".local/reports/benchmark.txt", "trace.log", "NetExplain_Final_Review.zip", "scripts/__pycache__/scan.pyc"]
        ignored = scan.git("check-ignore", "--no-index", "--", *names).decode().splitlines()
        self.assertEqual(names, ignored)


if __name__ == "__main__":
    unittest.main()
