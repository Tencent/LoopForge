"""Vietnamese CodeBuddy source and Classic generated role descriptions."""

import importlib.util
import re
try:
    import tomllib  # Python 3.11+
except ModuleNotFoundError:
    import tomli as tomllib  # Python 3.8-3.10; pinned in CI
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
ROLES = (
    "architect",
    "code-reviewer",
    "developer",
    "knowledge-engineer",
    "leader",
    "solo-developer",
    "test-engineer",
)
HAN = re.compile(r"[\u3400-\u9fff]")
REQUIRED = {
    "architect": ("TASK-02_completed", "files_whitelist", "PT-last", "api-docs.md", "max_parallel_sub_developers", 'content=<JSON event=TASK-02_completed>'),
    "code-reviewer": ("CODE-REVIEW_passed", "CODE-REVIEW_failed", "api_docs_required", "P0", "P1", "files_whitelist"),
    "developer": ("TASK-03_completed", "TASK-03_failed", "Task(", 'subagent_name="developer"', 'team_name="multi-agents-devflow-${TASK_SLUG}"', "notify_main", "api-docs.md"),
    "knowledge-engineer": ("knowledge-distillation", 'use_skill("knowledge-distillation")', "TASK-05_completed", "{ARTIFACTS_ROOT}/knowledge/{task_slug}.md"),
    "leader": ("TASK-05_completed", "workflow_completed", '"subagent_name":"main"', "shutdown_request", "shutdown_response(approve=true)"),
    "solo-developer": ("size_class", "SOLO_overflow", "workflow_completed", "files_whitelist", "`read_file`", "`replace_in_file`", "`write_to_file`"),
    "test-engineer": ("TASK-04_completed", "TASK-04_failed", "test-report.md", "added-cases.md"),
}


class CodeBuddyVietnameseRolesTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        spec = importlib.util.spec_from_file_location(
            "classic_hosts_metadata", ROOT / "scripts" / "build-classic-hosts.py"
        )
        cls.module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.module)

    def test_seven_codebuddy_sources_are_vietnamese_preserving_native_commands(self):
        for role in ROLES:
            with self.subTest(role=role):
                source = (ROOT / ".codebuddy/agents" / f"{role}.md").read_text(encoding="utf-8")
                self.assertIn(f"name: {role}\n", source)
                self.assertIn("permissionMode: bypassPermissions\n", source)
                self.assertIn("agentMode: agentic\n", source)
                self.assertIn("send_message(recipient=\"main\"", source)
                self.assertNotRegex(source, HAN)
                for token in REQUIRED[role]:
                    self.assertIn(token, source, f"{role}: lost {token}")

    def test_all_generated_description_fields_are_vietnamese_and_role_identical(self):
        module = self.module
        for role in ROLES:
            with self.subTest(role=role):
                self.assertNotRegex(module.ROLES[role], HAN)
                source = (ROOT / ".codebuddy/agents" / f"{role}.md").read_text(encoding="utf-8")
                original_description = module.description(source, role)
                self.assertNotRegex(original_description, HAN)
                toml_file = ROOT / ".codex/agents" / f"devflow-{role}.toml"
                codex = tomllib.loads(toml_file.read_text(encoding="utf-8"))
                self.assertEqual(f"devflow-{role}", codex["name"])
                self.assertEqual(module.ROLES[role], codex["description"])
                self.assertNotRegex(codex["description"], HAN)
                for host in ("cursor", "claude"):
                    host_file = ROOT / f".{host}/agents" / f"devflow-{role}.md"
                    text = host_file.read_text(encoding="utf-8")
                    self.assertEqual(module.render_agent(role, host), text)
                    self.assertIn(f"name: devflow-{role}", text)
                    self.assertIn("description: ", text)
                    self.assertNotRegex(text.split("\n---\n", 1)[0], HAN)
                    self.assertNotRegex(text, HAN)


if __name__ == "__main__":
    unittest.main()
