import importlib.util
import subprocess
import unittest
from pathlib import Path
from unittest.mock import Mock

spec = importlib.util.spec_from_file_location("release", Path(__file__).with_name("release-managed.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        self.lock = Mock()
        self.lock.active.return_value = False
        self.events = []

    def run_steps(self, fail="", count="0"):
        def step(name):
            self.events.append(name)
            if name == fail:
                raise subprocess.CalledProcessError(1, name)
            return count if name == "writers" else ""
        module.release(self.lock, step, step, 0)

    def test_order(self):
        self.run_steps()
        self.assertEqual(self.events, ["preflight", "plan", "drain", "writers", "apply", "check", "writers", "start", "ready"])

    def test_no_start_after_failure(self):
        for name in ("preflight", "plan", "drain", "writers", "apply", "check"):
            self.events.clear()
            with self.assertRaises(subprocess.CalledProcessError):
                self.run_steps(name)
            self.assertNotIn("start", self.events)

    def test_writer_safety(self):
        for value in ("", "unknown", "1", "-2"):
            with self.assertRaises(module.UpgradeError):
                self.run_steps(count=value)
        self.lock.active.return_value = True
        with self.assertRaises(module.UpgradeError):
            self.run_steps()
        self.assertNotIn("apply", self.events)

    def test_lease_returns_after_upgrade(self):
        self.lock.active.side_effect = [False, True]
        with self.assertRaises(module.UpgradeError):
            self.run_steps()
        self.assertNotIn("start", self.events)


if __name__ == "__main__":
    unittest.main()
