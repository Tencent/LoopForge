import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

import export

class ExportTest(unittest.TestCase):
    def test_complete_bound_bundle(self):
        with tempfile.TemporaryDirectory() as d:
            out = Path(d) / 'pack'
            export.export_bundle(out, 'test-project', 'test-native')
            plan = json.loads((out / 'install-plan.json').read_text())
            self.assertFalse(plan['certified'])
            self.assertEqual(plan['projectId'], 'test-project')
            self.assertEqual([step['kind'] for step in plan['steps']], ['capabilities','roles','sops','pipelines'])
            self.assertEqual([len(step['ids']) for step in plan['steps']], [44,32,24,8])
            for rel, digest in plan['sha256'].items():
                self.assertEqual(hashlib.sha256((out / rel).read_bytes()).hexdigest(), digest)
            with ZipFile(out / 'capability-pack.zip') as z:
                self.assertEqual(len(z.namelist()), 351)
            workflows = [json.loads(f.read_text()) for f in (out / 'workflows').glob('*/*.json')]
            self.assertEqual(len(workflows), 32)
            self.assertTrue(all(w['projectId']=='test-project' and w['sandboxProfileId']=='test-native' and w['revision']==0 and w['status']=='draft' for w in workflows))
            with self.assertRaises(FileExistsError):
                export.export_bundle(out, 'test-project', 'test-native')

    def test_rejects_unsafe_project_id(self):
        with tempfile.TemporaryDirectory() as d:
            out = Path(d) / 'pack'
            with self.assertRaises(ValueError):
                export.export_bundle(out, '../bad', 'test-native')
            self.assertFalse(out.exists())

if __name__ == '__main__':
    unittest.main()
