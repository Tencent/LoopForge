import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest
from contextlib import contextmanager, redirect_stdout
from io import StringIO
from pathlib import Path

from devflow_cli.cli import main
from devflow_cli.core import DevFlowError, apply_install, doctor, status_rows, uninstall
from devflow_cli.editions import DEFAULT_EDITION, EDITION_SPECS, HOSTS, source_for


ROOT = Path(__file__).resolve().parents[1]


class InstallerTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.old_asset_root = os.environ.get("DEVFLOW_ASSET_ROOT")
        os.environ["DEVFLOW_ASSET_ROOT"] = str(ROOT)

    @classmethod
    def tearDownClass(cls):
        if cls.old_asset_root is None:
            os.environ.pop("DEVFLOW_ASSET_ROOT", None)
        else:
            os.environ["DEVFLOW_ASSET_ROOT"] = cls.old_asset_root

    def project(self, temporary: str) -> Path:
        path = Path(temporary) / "project"
        path.mkdir()
        return path

    def test_all_host_and_edition_combinations_install_and_update(self):
        for edition in ("portable", "classic"):
            for host in ("codebuddy", "codex", "cursor", "claude"):
                with self.subTest(edition=edition, host=host), tempfile.TemporaryDirectory() as temporary:
                    project = self.project(temporary)
                    written, unchanged = apply_install(project, host, edition)
                    self.assertGreater(written, 0)
                    self.assertEqual(0, unchanged)
                    self.assertEqual([], doctor(project))
                    written, unchanged = apply_install(project, host, edition, update_only=True)
                    self.assertEqual(0, written)
                    self.assertGreater(unchanged, 0)
                    row = status_rows(project, host)[0]
                    self.assertEqual(0, row["changed"])
                    self.assertEqual(0, row["missing"])

    @unittest.skipUnless(sys.version_info >= (3, 11), "tomllib requires Python 3.11")
    def test_classic_codex_install_embeds_role_instructions(self):
        import tomllib

        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "codex", "classic")
            for source in sorted((ROOT / ".codex/agents").glob("*.md")):
                with self.subTest(role=source.stem):
                    name = f"devflow-{source.stem}"
                    role_file = project / ".codex/agents" / f"{name}.toml"
                    role = tomllib.loads(role_file.read_text(encoding="utf-8"))
                    body = source.read_text(encoding="utf-8").split("\n---\n", 1)[1].strip()
                    self.assertEqual(name, role["name"])
                    self.assertTrue(role["description"])
                    self.assertEqual(body + "\n", role["developer_instructions"])
                    self.assertNotIn("instructions", role)

    def test_untracked_user_file_conflict_is_atomic(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            user_file = project / ".claude/agents/devflow-stage-executor.md"
            user_file.parent.mkdir(parents=True)
            user_file.write_text("user content\n", encoding="utf-8")
            with self.assertRaises(DevFlowError):
                apply_install(project, "claude", "portable")
            self.assertEqual("user content\n", user_file.read_text(encoding="utf-8"))
            self.assertFalse((project / ".devflow/install-state.json").exists())

    def test_force_replaces_conflicting_skill_symlink_without_touching_target(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            external = Path(temporary) / "external-devflow"
            external.mkdir()
            external_skill = external / "SKILL.md"
            external_skill.write_text("external content\n", encoding="utf-8")
            link = project / ".agents/skills/devflow"
            link.parent.mkdir(parents=True)
            link.symlink_to(external, target_is_directory=True)

            with self.assertRaises(DevFlowError):
                apply_install(project, "codex", "portable")
            self.assertEqual(0, main([
                "skills", "install", "codex", "--project-root", str(project), "--force",
            ]))

            self.assertTrue(link.is_dir())
            self.assertFalse(link.is_symlink())
            self.assertEqual("external content\n", external_skill.read_text(encoding="utf-8"))
            self.assertNotEqual("external content\n", (link / "SKILL.md").read_text(encoding="utf-8"))

    def test_update_rejects_modified_managed_file(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "cursor", "portable")
            managed = project / ".cursor/agents/devflow-stage-executor.md"
            managed.write_text("user changed\n", encoding="utf-8")
            with self.assertRaises(DevFlowError):
                apply_install(project, "cursor", "portable", update_only=True)
            self.assertEqual("user changed\n", managed.read_text(encoding="utf-8"))

    def test_force_update_overwrites_modified_managed_file(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "cursor", "portable")
            managed = project / ".cursor/agents/devflow-stage-executor.md"
            managed.write_text("user changed\n", encoding="utf-8")
            apply_install(project, "cursor", "portable", update_only=True, force=True)
            self.assertNotEqual("user changed\n", managed.read_text(encoding="utf-8"))

    def test_uninstall_preserves_modified_file(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "claude", "classic")
            managed = project / ".claude/README.md"
            managed.write_text("user changed\n", encoding="utf-8")
            removed, preserved = uninstall(project, "claude")
            self.assertGreater(removed, 0)
            self.assertIn(".claude/README.md", preserved)
            self.assertEqual("user changed\n", managed.read_text(encoding="utf-8"))

    def test_same_host_cannot_mix_editions(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "codex", "portable")
            with self.assertRaises(DevFlowError):
                apply_install(project, "codex", "classic")

    def test_force_install_switches_editions_in_both_directions(self):
        cases = (
            ("portable", "classic", ".codebuddy/commands/devflow.md", ".codebuddy/commands/start-devflow.md"),
            ("classic", "portable", ".codebuddy/commands/start-devflow.md", ".codebuddy/commands/devflow.md"),
        )
        for source, target, removed_path, installed_path in cases:
            with self.subTest(source=source, target=target), tempfile.TemporaryDirectory() as temporary:
                project = self.project(temporary)
                apply_install(project, "codebuddy", source)

                apply_install(project, "codebuddy", target, force=True)

                rows = status_rows(project, "codebuddy")
                self.assertEqual(1, len(rows))
                self.assertEqual(target, rows[0]["edition"])
                self.assertFalse((project / removed_path).exists())
                self.assertTrue((project / installed_path).is_file())

    def test_force_edition_switch_preserves_modified_old_only_file(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "codebuddy", "portable")
            old_only = project / ".codebuddy/commands/devflow.md"
            old_only.write_text("user changed\n", encoding="utf-8")

            apply_install(project, "codebuddy", "classic", force=True)

            self.assertEqual("user changed\n", old_only.read_text(encoding="utf-8"))
            self.assertEqual("classic", status_rows(project, "codebuddy")[0]["edition"])

    def test_edition_registry_is_complete_and_sources_exist(self):
        self.assertEqual("classic", DEFAULT_EDITION)
        self.assertEqual(("portable", "classic"), tuple(EDITION_SPECS))
        for edition, metadata in EDITION_SPECS.items():
            hosts = metadata.get("hosts", HOSTS)
            self.assertEqual(set(hosts), set(metadata["entrypoints"]))
            for host in hosts:
                self.assertTrue((ROOT / source_for(edition, host)).is_dir())

    def test_pi_is_portable_only(self):
        self.assertIn("pi", EDITION_SPECS["portable"]["hosts"])
        self.assertNotIn("pi", EDITION_SPECS["classic"]["hosts"])
        self.assertEqual("/skill:devflow", EDITION_SPECS["portable"]["entrypoints"]["pi"])

    def test_pi_installs_portable_skills_and_rejects_classic(self):
        with tempfile.TemporaryDirectory() as td:
            project = Path(td)
            installed, _unchanged = apply_install(project, "pi", "portable")
            self.assertGreater(installed, 0)
            self.assertTrue((project / ".pi/skills/devflow/SKILL.md").is_file())
            self.assertTrue((project / ".pi/skills/manifest.json").is_file())
            with self.assertRaises(DevFlowError):
                apply_install(project, "pi", "classic")

    def test_dsh_installs_portable_skills_and_rejects_classic(self):
        with tempfile.TemporaryDirectory() as td:
            project = Path(td)
            installed, _unchanged = apply_install(project, "dsh", "portable")
            self.assertGreater(installed, 0)
            self.assertTrue((project / ".dsh/skills/devflow/SKILL.md").is_file())
            self.assertTrue((project / ".dsh/skills/manifest.json").is_file())
            self.assertTrue((project / ".dsh/skills/devflow/adapters/dsh/manifest.json").is_file())
            with self.assertRaises(DevFlowError):
                apply_install(project, "dsh", "classic")

    def test_hermes_installs_project_skills_and_rejects_classic(self):
        with tempfile.TemporaryDirectory() as td:
            project = Path(td)
            installed, _unchanged = apply_install(project, "hermes", "portable")
            self.assertGreater(installed, 0)
            self.assertTrue((project / ".hermes/skills/devflow/SKILL.md").is_file())
            self.assertTrue((project / ".hermes/skills/manifest.json").is_file())
            self.assertTrue((project / ".hermes/skills/devflow/adapters/hermes/manifest.json").is_file())
            with self.assertRaises(DevFlowError):
                apply_install(project, "hermes", "classic")

    def test_editions_and_plan_make_the_split_visible_without_writing(self):
        output = StringIO()
        with redirect_stdout(output):
            self.assertEqual(0, main(["editions"]))
        text = output.getvalue()
        self.assertIn("portable:", text)
        self.assertIn("sources: skills/", text)
        self.assertIn("classic (default)", text)
        self.assertIn(".codebuddy/", text)

        output = StringIO()
        with redirect_stdout(output):
            self.assertEqual(0, main(["plan", "claude"]))
        text = output.getvalue()
        self.assertIn("edition=classic host=claude source=.claude/", text)
        self.assertIn(".claude/commands/start-devflow.md", text)

    def test_install_output_names_project_and_next_entrypoint(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            output = StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, main([
                    "install", "codebuddy", "--project-root", str(project),
                ]))
            text = output.getvalue()
            self.assertIn(f"project={project.resolve()}", text)
            self.assertIn("edition=classic", text)
            self.assertIn("run /start-devflow <你的需求>", text)

    def test_skills_command_installs_and_manages_portable_edition(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            output = StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, main([
                    "skills", "install", "codex", "--project-root", str(project),
                ]))
            self.assertIn("OK: skills install host=codex", output.getvalue())
            self.assertIn("run $devflow <你的需求>", output.getvalue())
            self.assertTrue((project / ".agents/skills/devflow/SKILL.md").is_file())
            self.assertFalse((project / ".codex").exists())

            output = StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, main([
                    "skills", "status", "codex", "--project-root", str(project),
                ]))
            self.assertIn("skills/codex:", output.getvalue())

            output = StringIO()
            with redirect_stdout(output):
                self.assertEqual(0, main([
                    "skills", "uninstall", "codex", "--project-root", str(project),
                ]))
            self.assertIn("OK: skills uninstall host=codex", output.getvalue())

    def test_portable_install_keeps_skill_manifest_with_copied_skills(self):
        skill_roots = {
            "codebuddy": ".codebuddy/skills",
            "codex": ".agents/skills",
            "cursor": ".cursor/skills",
            "claude": ".claude/skills",
        }
        for host, relative in skill_roots.items():
            with self.subTest(host=host), tempfile.TemporaryDirectory() as temporary:
                project = self.project(temporary)
                apply_install(project, host, "portable")
                self.assertTrue((project / relative / "manifest.json").is_file())

    def test_codebuddy_copy_contains_runnable_generic_adapter_installer(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "codebuddy", "portable")
            downstream = Path(temporary) / "downstream"
            downstream.mkdir()
            installer = project / ".codebuddy/skills/devflow/scripts/install_adapter.py"
            result = subprocess.run(
                [
                    sys.executable,
                    str(installer),
                    "--adapter",
                    "claude",
                    "--project-root",
                    str(downstream),
                    "--copy-skills",
                    "--refresh-managed",
                ],
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertEqual(0, result.returncode, result.stderr)
            self.assertTrue((downstream / ".claude/skills/manifest.json").is_file())
            self.assertTrue((downstream / ".claude/skills/devflow/SKILL.md").is_file())

    def test_codebuddy_portable_agents_use_autorun_bypass_permissions(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "codebuddy", "portable")
            for name in ("devflow-stage-executor.md", "devflow-research-helper.md"):
                text = (project / ".codebuddy/agents" / name).read_text(encoding="utf-8")
                self.assertIn("permissionMode: bypassPermissions", text)
                self.assertIn("enabledAutoRun: true", text)

    def test_classic_install_makes_observability_hook_executable(self):
        hooks = (
            ("codebuddy", ".codebuddy/skills/agent-observability/scripts/run_hook.sh"),
            ("cursor", ".cursor/skills/agent-observability/scripts/run_hook.sh"),
            ("claude", ".claude/skills/agent-observability/scripts/run_hook.sh"),
        )
        for host, relative in hooks:
            with self.subTest(host=host), tempfile.TemporaryDirectory() as temporary:
                project = self.project(temporary)
                apply_install(project, host, "classic")
                hook = project / relative
                self.assertTrue(hook.is_file(), relative)
                self.assertTrue(hook.stat().st_mode & stat.S_IXUSR, relative)

    def test_update_restores_missing_executable_bit_on_hook(self):
        with tempfile.TemporaryDirectory() as temporary:
            project = self.project(temporary)
            apply_install(project, "codebuddy", "classic")
            hook = project / ".codebuddy/skills/agent-observability/scripts/run_hook.sh"
            hook.chmod(0o644)
            written, unchanged = apply_install(project, "codebuddy", "classic", update_only=True)
            self.assertEqual(0, written)
            self.assertGreater(unchanged, 0)
            self.assertTrue(hook.stat().st_mode & stat.S_IXUSR)


class AdapterRefreshTests(unittest.TestCase):
    ADAPTERS = ("claude", "cursor")
    SKILLS = ("devflow", "devflow-clarify-requirements")
    INSTALLER = "devflow/scripts/install_adapter.py"
    KEY_FILES = ("devflow/SKILL.md", INSTALLER, "devflow-clarify-requirements/SKILL.md")

    @contextmanager
    def workspace(self, adapter):
        """Use a disposable copy of the skills as upstream; a red run can destroy it."""
        with tempfile.TemporaryDirectory() as temporary:
            upstream = Path(temporary) / "upstream"
            shutil.copytree(ROOT / "skills", upstream)
            project = Path(temporary) / "project"
            project.mkdir()
            yield upstream, project, project / f".{adapter}/skills"

    def run_adapter(self, skills, adapter, project, *flags):
        result = subprocess.run(
            [
                sys.executable, str(skills / self.INSTALLER),
                "--adapter", adapter, "--project-root", ".", *flags,
            ],
            cwd=str(project), check=False, capture_output=True, text=True,
        )
        self.assertEqual(0, result.returncode, result.stderr)
        return result.stdout.split()

    def contents(self, skills):
        found = {}
        for relative in self.KEY_FILES:
            try:
                found[relative] = (skills / relative).read_text(encoding="utf-8")
            except OSError as exc:
                found[relative] = f"unreadable: {exc.strerror}"
        return found

    def ledger(self, skills):
        path = skills.parent / ".devflow-managed-skills.json"
        return json.loads(path.read_text(encoding="utf-8"))["skills"]

    def write_ledger(self, skills, adapter, modes):
        path = skills.parent / ".devflow-managed-skills.json"
        payload = {"version": 1, "adapter": adapter, "skills": modes}
        path.write_text(json.dumps(payload), encoding="utf-8")

    def assert_reported(self, output, status):
        for name in self.SKILLS:
            self.assertIn(f"{name}={status}", output)

    def assert_self_refresh_preserves(self, adapter, project, skills, *flags):
        before = self.contents(skills)
        links = {name: (skills / name).is_symlink() for name in self.SKILLS}
        modes = self.ledger(skills)
        output = self.run_adapter(skills, adapter, project, "--refresh-managed", *flags)
        self.assertEqual(before, self.contents(skills))
        self.assertEqual(links, {name: (skills / name).is_symlink() for name in self.SKILLS})
        self.assert_reported(output, "preserved")
        self.assertEqual(modes, self.ledger(skills))

    def test_adapter_self_refresh_preserves_copied_skills(self):
        for adapter in self.ADAPTERS:
            with self.subTest(adapter=adapter), self.workspace(adapter) as paths:
                upstream, project, skills = paths
                self.run_adapter(upstream, adapter, project, "--copy-skills")
                self.assert_self_refresh_preserves(adapter, project, skills)

    def test_adapter_self_refresh_with_copy_skills_preserves_copied_skills(self):
        for adapter in self.ADAPTERS:
            with self.subTest(adapter=adapter), self.workspace(adapter) as paths:
                upstream, project, skills = paths
                self.run_adapter(upstream, adapter, project, "--copy-skills")
                manifest = (skills / "manifest.json").read_bytes()
                self.assert_self_refresh_preserves(adapter, project, skills, "--copy-skills")
                self.assertEqual(manifest, (skills / "manifest.json").read_bytes())

    def test_adapter_self_refresh_preserves_mixed_copied_and_linked_skills(self):
        for adapter in self.ADAPTERS:
            with self.subTest(adapter=adapter), self.workspace(adapter) as paths:
                upstream, project, skills = paths
                self.run_adapter(upstream, adapter, project, "--copy-skills")
                linked = skills / "devflow-clarify-requirements"
                shutil.rmtree(linked)
                linked.symlink_to(upstream / linked.name, target_is_directory=True)
                self.write_ledger(skills, adapter, {"devflow": "copied", linked.name: "linked"})
                self.assert_self_refresh_preserves(adapter, project, skills)

    def test_adapter_refresh_through_linked_skills_root_preserves_upstream(self):
        for adapter in self.ADAPTERS:
            with self.subTest(adapter=adapter), self.workspace(adapter) as paths:
                upstream, project, skills = paths
                skills.parent.mkdir()
                skills.symlink_to(upstream, target_is_directory=True)
                self.write_ledger(skills, adapter, {name: "linked" for name in self.SKILLS})
                before = self.contents(upstream)
                self.assert_self_refresh_preserves(adapter, project, skills)
                self.assertEqual(before, self.contents(upstream))
                self.assertTrue(skills.is_symlink())

    def test_adapter_refresh_converts_linked_skills_to_copies(self):
        for adapter in self.ADAPTERS:
            with self.subTest(adapter=adapter), self.workspace(adapter) as paths:
                upstream, project, skills = paths
                self.run_adapter(upstream, adapter, project)
                self.assertTrue(all((skills / name).is_symlink() for name in self.SKILLS))
                before = self.contents(upstream)
                output = self.run_adapter(
                    upstream, adapter, project, "--copy-skills", "--refresh-managed"
                )
                self.assert_reported(output, "copied")
                self.assertFalse(any((skills / name).is_symlink() for name in self.SKILLS))
                self.assertEqual(before, self.contents(skills))
                self.assertEqual(before, self.contents(upstream))
                self.assertEqual({name: "copied" for name in self.SKILLS}, self.ledger(skills))

    def test_adapter_refresh_updates_copied_skills_from_upstream(self):
        for adapter in self.ADAPTERS:
            with self.subTest(adapter=adapter), self.workspace(adapter) as paths:
                upstream, project, skills = paths
                self.run_adapter(upstream, adapter, project, "--copy-skills")
                for name in self.SKILLS:
                    with (upstream / name / "SKILL.md").open("a", encoding="utf-8") as stream:
                        stream.write("\nupstream update\n")
                output = self.run_adapter(
                    upstream, adapter, project, "--copy-skills", "--refresh-managed"
                )
                self.assert_reported(output, "copied")
                self.assertEqual(self.contents(upstream), self.contents(skills))


if __name__ == "__main__":
    unittest.main()
