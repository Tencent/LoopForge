"""Vietnamese Classic Codex role sources and generated host contract tests."""

import importlib.util
import re
try:
    import tomllib  # Python 3.11+
except ModuleNotFoundError:
    import tomli as tomllib  # Python 3.8-3.10; pinned in CI
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
AGENTS = ROOT / ".codex" / "agents"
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
PROTECTED_TOKENS = {
    "architect": (
        "TASK-02_completed", "execution-plan.md", "files_whitelist",
        "max_parallel_sub_developers", "api-docs.md", "PT-last",
    ),
    "code-reviewer": (
        "CODE-REVIEW_failed", "CODE-REVIEW_passed", "api_docs_required",
        "files_whitelist", "review-report.md",
    ),
    "developer": (
        "TASK-03_failed", "TASK-03_completed", "files_whitelist",
        "api-docs.md", "parallel_tasks", "change-report.md",
    ),
    "knowledge-engineer": (
        "knowledge-distillation", "TASK-05_completed",
        "{ARTIFACTS_ROOT}/knowledge/{task_slug}.md",
    ),
    "leader": (
        "TASK-05_completed", "workflow_completed",
        "summary.completed_at", "workflow-summary.md",
    ),
    "solo-developer": (
        "size_class", "SOLO_overflow", "workflow_completed",
        "files_whitelist", "solo-report.md",
    ),
    "test-engineer": (
        "TASK-04_failed", "TASK-04_completed", "test-report.md",
        "added-cases.md", "rules_loaded.test-engineer",
    ),
}


class ClassicVietnameseRolesTests(unittest.TestCase):
    def test_all_seven_canonical_role_instructions_are_vietnamese(self):
        for role in ROLES:
            with self.subTest(role=role):
                source = (AGENTS / f"{role}.md").read_text(encoding="utf-8")
                self.assertIn(f"name: {role}\n", source)
                self.assertIn("permissionMode: bypassPermissions\n", source)
                self.assertIn("agentMode: agentic\n", source)
                self.assertNotRegex(source, HAN, f"{role} still has untranslated prose")
                for token in PROTECTED_TOKENS[role]:
                    self.assertIn(token, source, f"{role} lost behavior token {token}")

    def test_generated_codex_and_other_hosts_preserve_role_identity_and_prompts(self):
        source_file = ROOT / "scripts" / "build-classic-hosts.py"
        spec = importlib.util.spec_from_file_location("classic_hosts_generator", source_file)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        for role in ROLES:
            with self.subTest(role=role):
                source = (AGENTS / f"{role}.md").read_text(encoding="utf-8")
                body = module.strip_frontmatter(source).rstrip()
                toml_path = AGENTS / f"devflow-{role}.toml"
                parsed = tomllib.loads(toml_path.read_text(encoding="utf-8"))
                self.assertEqual(f"devflow-{role}", parsed["name"])
                self.assertEqual(body + "\n", parsed["developer_instructions"])
                self.assertEqual(
                    toml_path.read_bytes(),
                    module.render_codex_agent(role, module.ROLES[role]).encode("utf-8"),
                )
                for host in ("cursor", "claude"):
                    generated_path = ROOT / f".{host}" / "agents" / f"devflow-{role}.md"
                    text = generated_path.read_text(encoding="utf-8")
                    self.assertEqual(text, module.render_agent(role, host))
                    self.assertIn(f"name: devflow-{role}", text)
                    for token in PROTECTED_TOKENS[role]:
                        self.assertIn(token, text)
                    self.assertNotRegex(module.strip_frontmatter(text), HAN, f"{host}/{role} prompt still has Han")
                    self.assertIn("generated-by: build-classic-hosts.py", text)


if __name__ == "__main__":
    unittest.main()
