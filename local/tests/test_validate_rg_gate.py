"""Regression coverage for the public-release forbidden-content scanner.

The fixture runs the actual validate.sh in an isolated minimal repository; the
second validation step is our marker that the first three scans all succeeded.
"""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


VALIDATE = Path(__file__).resolve().parents[1] / "scripts" / "validate.sh"


class ValidateRipgrepGateTests(unittest.TestCase):
    def run_fixture(self, marker=None, location="source.txt", rg_mode="host"):
        with tempfile.TemporaryDirectory(prefix="validate-rg-gate-") as directory:
            root = Path(directory) / "local"
            script_dir = root / "scripts"
            script_dir.mkdir(parents=True)
            (root / "tools" / "tcmcp").mkdir(parents=True)
            script = script_dir / "validate.sh"
            script.write_bytes(VALIDATE.read_bytes())

            if marker is not None:
                file_path = root / location
                file_path.parent.mkdir(parents=True, exist_ok=True)
                file_path.write_text(marker, encoding="utf-8")

            env = os.environ.copy()
            if rg_mode != "host":
                bin_dir = Path(directory) / "bin"
                bin_dir.mkdir()
                (bin_dir / "dirname").symlink_to(shutil.which("dirname"))
                if rg_mode == "error":
                    rg = bin_dir / "rg"
                    rg.write_text("#!/bin/sh\nexit 2\n", encoding="utf-8")
                    rg.chmod(0o755)
                env["PATH"] = str(bin_dir)

            return subprocess.run(
                ["/bin/bash", str(script)],
                cwd=str(root),
                env=env,
                capture_output=True,
                text=True,
                check=False,
                timeout=20,
            )

    def test_missing_rg_fails_before_any_syntax_checks(self):
        result = self.run_fixture(rg_mode="missing")
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("[2/6]", result.stdout)
        self.assertIn("ripgrep (rg)", result.stderr)

    def test_rg_runtime_failure_is_not_treated_as_clean_scan(self):
        result = self.run_fixture(rg_mode="error")
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("[2/6]", result.stdout)
        self.assertIn("ripgrep", result.stderr.lower())

    @unittest.skipUnless(shutil.which("rg"), "system ripgrep needed for real scanner integration")
    def test_clean_fixture_does_not_trigger_false_positive(self):
        result = self.run_fixture(marker="A normal public document with safe text.")
        self.assertIn("[2/6]", result.stdout)
        self.assertNotIn("found.", result.stderr.lower())

    @unittest.skipUnless(shutil.which("rg"), "system ripgrep needed for real scanner integration")
    def test_old_repository_slug_is_rejected(self):
        legacy_slug = "Tencent/" + "multi-agents-dev-workflow-open-source"
        result = self.run_fixture(marker=legacy_slug)
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("[2/6]", result.stdout)
        self.assertIn("Legacy public repository name found", result.stderr)

    @unittest.skipUnless(shutil.which("rg"), "system ripgrep needed for real scanner integration")
    def test_synthetic_credential_marker_is_rejected(self):
        marker = "ghp_" + ("Z" * 32)
        result = self.run_fixture(marker=marker)
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("[2/6]", result.stdout)
        self.assertIn("Credential-like content found", result.stderr)

    @unittest.skipUnless(shutil.which("rg"), "system ripgrep needed for real scanner integration")
    def test_internal_tool_domain_is_rejected(self):
        marker = "woa" + ".com"
        result = self.run_fixture(marker=marker, location="tools/tcmcp/sentinel.txt")
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("[2/6]", result.stdout)
        self.assertIn("Internal or credential-like content found", result.stderr)


if __name__ == "__main__":
    unittest.main()
