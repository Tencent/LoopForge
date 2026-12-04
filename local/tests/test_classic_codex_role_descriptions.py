"""Regression: Classic Codex role descriptions remain Vietnamese after regeneration."""

import json
import re
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
ROLE_IDS = (
    "architect",
    "code-reviewer",
    "developer",
    "knowledge-engineer",
    "leader",
    "solo-developer",
    "test-engineer",
)


class ClassicCodexRoleDescriptionTest(unittest.TestCase):
    def test_generated_role_descriptions_are_localized_for_vietnamese_users(self):
        for role in ROLE_IDS:
            with self.subTest(role=role):
                generated = (ROOT / ".codex/agents" / f"devflow-{role}.toml").read_text(encoding="utf-8")
                fields = dict(re.findall(r'^(name|description) = ("[^"\n]*")$', generated, flags=re.MULTILINE))
                self.assertEqual(json.loads(fields["name"]), f"devflow-{role}")
                description = json.loads(fields["description"])
                self.assertTrue(description.startswith("DevFlow "), description)
                self.assertNotRegex(description, r"[\u3400-\u9fff]")
                self.assertRegex(description, r"[ăâđêôơưàáảãạèéẻẽẹìíỉĩịòóỏõọùúủũụ]")
                self.assertGreater(len(description), len("DevFlow ") + 16)


if __name__ == "__main__":
    unittest.main()
