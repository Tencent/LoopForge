import contextlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import review


class ReviewTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.repo = Path(temp.name) / "repo"
        self.repo.mkdir()
        self.output = Path(temp.name) / "reports"
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "CI test")
        self.git("config", "user.email", "ci@example.invalid")
        self.write("internal/repo/query.go", "package repo\n\nconst batchSize = 10\n")
        self.base = self.commit()

    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.repo, text=True).strip()

    def write(self, name, text):
        path = self.repo / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def commit(self):
        self.git("add", "--all")
        self.git("commit", "-qm", "fixture")
        return self.git("rev-parse", "HEAD")

    def run_review(self, head, response=None, *, prepare=False, key="fixture-key"):
        args = [
            "review.py", "--base", self.base, "--head", head,
            "--repo", str(self.repo), "--output", str(self.output),
        ]
        if prepare:
            args.append("--prepare-only")
        with (
            patch.object(sys, "argv", args),
            patch.dict(os.environ, DEEPSEEK_API_KEY=key, DEEPSEEK_MODEL="", GITHUB_STEP_SUMMARY=""),
            patch.object(review, "HTTPSConnection") as client,
            contextlib.redirect_stdout(io.StringIO()),
        ):
            if response is not None:
                connection = client.return_value
                connection.getresponse.return_value.status = 200
                connection.getresponse.return_value.read.return_value = json.dumps({
                    "choices": [{"finish_reason": "stop", "message": {"content": json.dumps(response)}}],
                }).encode()
            status = review.main()
        return status, json.loads((self.output / "review.json").read_text()), client

    def test_reviews_only_the_pr_diff_and_checks_added_and_removed_lines(self):
        common = self.base
        self.git("switch", "-q", "-c", "pr")
        self.write("internal/repo/query.go", "package repo\n\nconst batchSize = 0\n")
        self.write("web/vendor/generated.js", "a" * (review.MAX_DIFF_BYTES + 1))
        head = self.commit()
        self.git("switch", "-q", "main")
        self.write("internal/repo/other.go", "package repo\n")
        self.base = self.commit()

        finding = {
            "check": "bug-risk", "severity": "high", "path": "internal/repo/query.go",
            "side": "head", "line": 3, "detail": "A zero batch size prevents progress.",
        }
        findings = [finding, dict(finding, side="base", detail="The positive limit was removed.")]
        status, report, client = self.run_review(head, {"findings": findings})
        self.assertEqual(status, 0)
        self.assertEqual(report["diff_base"], common)
        self.assertEqual(report["findings"], findings)
        client.assert_called_once_with("api.deepseek.com", timeout=45)
        request = client.return_value.request.call_args.args
        self.assertEqual(request[:2], ("POST", "/chat/completions"))
        files = json.loads(json.loads(request[2])["messages"][1]["content"])["files"]
        self.assertEqual([file["path"] for file in files], ["internal/repo/query.go"])
        self.assertIn("-3 const batchSize = 10", files[0]["patch"])
        self.assertIn("+3 const batchSize = 0", files[0]["patch"])

    def test_prepare_only_and_excluded_paths_skip_the_model(self):
        self.write("docs/example.md", "# Documentation")
        status, report, client = self.run_review(self.commit())
        self.assertEqual((status, report["status"]), (0, "not_applicable"))
        client.assert_not_called()
        self.write("internal/repo/query.go", "package repo\n\nconst batchSize = 20\n")
        status, report, client = self.run_review(self.commit(), prepare=True, key="")
        self.assertEqual((status, report["status"]), (0, "prepared"))
        client.assert_not_called()

    def test_candidate_credentials_and_large_diffs_do_not_reach_the_model(self):
        for value in ("sk-" + "a" * 32, "a" * review.MAX_DIFF_BYTES):
            with self.subTest(size=len(value)):
                self.write("internal/repo/query.go", f'package repo\n\nconst value = "{value}"\n')
                status, report, client = self.run_review(self.commit())
                self.assertEqual((status, report["status"]), (2, "manual_review"))
                self.assertNotIn(value, (self.output / "review.json").read_text())
                client.assert_not_called()

    def test_missing_secret_and_unanchored_findings_are_errors(self):
        self.write("internal/repo/query.go", "package repo\n\nconst batchSize = 20\n")
        head = self.commit()
        status, report, client = self.run_review(head, key="")
        self.assertEqual((status, report["status"]), (1, "error"))
        client.assert_not_called()
        finding = {
            "check": "bug-risk", "severity": "high", "path": "internal/repo/query.go",
            "side": "head", "line": 1, "detail": "This line only appears as context.",
        }
        status, report, _ = self.run_review(head, {"findings": [finding]})
        self.assertEqual((status, report["status"]), (1, "error"))
        self.assertEqual(report["findings"], [])
