"""Offline user attachment intake; synthetic inputs never execute source."""
import hashlib
import io
import json
from pathlib import Path
import tempfile
import unittest
import zipfile

from skillhub.user_bundle import build_review_pack

def sha(data):
    return hashlib.sha256(data).hexdigest()

def make_zip(entries):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, 'w') as z:
        for name, value in entries:
            info = zipfile.ZipInfo(name)
            if isinstance(value, tuple):
                info.external_attr, value = value
            else:
                info.external_attr = 0o100644 << 16
            z.writestr(info, value)
    return buf.getvalue()

BODY = b'---\nname: sample\ndescription: Sample\n---\n# English\n\n```py\nprint(123)\n```\n'
TRANS = BODY.replace(b'# English', '# Tiếng Việt'.encode())
CODE = b'print("unchanged")\r\n'

class UserBundleTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        self.source = self.base / 'source.zip'
        self.overlays = self.base / 'overlays'
        self.overlays.mkdir()
        self.output = self.base / 'output'
        self.lock = self.base / 'lock.json'
        self.path = 'skill/sample.zip'
        self.skill_path = 'root/skills/sample/SKILL.md'
        self.cid = 'lf-user-synthetic-sample'

    def setup_package(self, extra=(), source_body=BODY, ignored=(), exclude=None):
        nested = make_zip([(self.skill_path, source_body),
                           ('root/skills/sample/scripts/example.py', CODE),
                           ('root/LICENSE', b'Fixture license text\n'), *extra])
        outer = make_zip([(self.path, nested)])
        self.source.write_bytes(outer)
        candidate = {
            'id': self.cid, 'name': 'sample', 'sourcePath': self.skill_path,
            'sourceSha256': sha(source_body), 'licenseEvidence': 'license-file-included-review-scope',
            'license': 'MIT', 'licensePaths': ['root/LICENSE'],
            'reviewPack': exclude is None,
        }
        if exclude:
            candidate['exclusionReason'] = exclude
        lock = {'schemaVersion': 1, 'sourceSha256': sha(outer), 'archives': [{
            'path': self.path, 'sha256': sha(nested), 'ignoredSymlinks': list(ignored), 'skills': [candidate],
        }]}
        self.lock.write_text(json.dumps(lock))
        self.write_overlays([])
        return lock

    def write_overlays(self, rows):
        lock = json.loads(self.lock.read_text())
        (self.overlays / 'translations.json').write_text(json.dumps({
            'schemaVersion': 1, 'sourceSha256': lock['sourceSha256'], 'translations': rows,
        }))

    def overlay(self, data=TRANS, **kw):
        path = self.overlays / 'SKILL.md'
        path.write_bytes(data)
        row = {'id': self.cid, 'originalSha256': sha(BODY), 'localizedSha256': sha(data),
               'file': 'SKILL.md'}
        row.update(kw)
        self.write_overlays([row])
        return row

    def build(self):
        return build_review_pack(self.source, self.overlays, self.output, lock_path=self.lock)

    def test_deterministic_native_pack_and_private_inventory(self):
        self.setup_package()
        self.overlay()
        self.build()
        pack = self.output / 'capability-pack.zip'
        with zipfile.ZipFile(pack) as z:
            manifest = json.loads(z.read('manifest.json'))
            self.assertEqual(manifest['format'], 'loopforge-capability-pack')
            self.assertEqual(manifest['schemaVersion'], 1)
            self.assertEqual(manifest['skills'][0]['id'], self.cid)
            prefix = 'skills/'+self.cid+'/'
            self.assertEqual(z.read(prefix+'SKILL.md'), TRANS)
            self.assertEqual(z.read(prefix+'scripts/example.py'), CODE)
            self.assertEqual(z.read(prefix+'LICENSE'), b'Fixture license text\n')
            self.assertNotIn('root/LICENSE', z.namelist())
            self.assertEqual(z.testzip(), None)
        inv = json.loads((self.output/'review-inventory.json').read_text())
        self.assertEqual(inv['status'], 'draft')
        self.assertFalse(inv['certified'])
        self.assertFalse(inv['activationAllowed'])
        self.assertFalse(inv['publicationAllowed'])
        self.assertEqual(inv['capabilityPackSha256'], sha(pack.read_bytes()))
        self.assertEqual(inv['candidates'][0]['localizedSha256'], sha(TRANS))
        self.output = self.base/'output2'
        self.build()
        self.assertEqual(pack.read_bytes(), (self.output/'capability-pack.zip').read_bytes())
        self.assertEqual((self.base/'output'/'review-inventory.json').read_bytes(),
                         (self.output/'review-inventory.json').read_bytes())

    def test_bad_outer_hash_and_missing_source(self):
        self.setup_package()
        self.source.write_bytes(self.source.read_bytes()+b'bad')
        with self.assertRaisesRegex(ValueError, 'source.*hash'):
            self.build()
        self.assertFalse(self.output.exists())
        self.source.unlink()
        with self.assertRaisesRegex(ValueError, 'source'):
            self.build()

    def test_traversal_symlink_duplicate_case_collision(self):
        for extra, err in [
            ([('../escape', b'bad')], 'path'),
            ([('root/skills/sample/colon:name', b'bad')], 'path'),
            ([('root/skills/sample/link', (0o120777<<16, b'../../bad'))], 'symlink'),
            ([('root/skills/sample/scripts/EXAMPLE.py', b'bad')], 'duplicate'),
            ([('root/skills/sample/scripts/example.py', b'bad')], 'duplicate'),
        ]:
            with self.subTest(err=err, extra=extra):
                self.setup_package(extra)
                with self.assertRaisesRegex(ValueError, err):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_pinned_root_symlink_ignored_not_followed(self):
        target = b'AGENTS.md'
        symlink = 'root/CLAUDE.md'
        self.setup_package([(symlink, (0o120777 << 16, target)), ('root/AGENTS.md', b'private root')],
                           ignored=[{'path': symlink, 'sha256': sha(target)}])
        self.build()
        with zipfile.ZipFile(self.output/'capability-pack.zip') as z:
            self.assertFalse(any('CLAUDE.md' in p or 'AGENTS.md' in p for p in z.namelist()))

    def test_unknown_overlay_altered_hash_identity_and_code(self):
        self.setup_package()
        cases = [
            (TRANS, {'id':'unknown'}, 'unknown'),
            (TRANS, {'localizedSha256':'0'*64}, 'localized.*hash'),
            (TRANS, {'originalSha256':'0'*64}, 'original.*hash'),
            (TRANS.replace(b'name: sample',b'name: changed'), {}, 'identity'),
            (TRANS.replace(b'print(123)',b'print(999)'), {}, 'fenced code'),
            (TRANS, {'file':'../SKILL.md'}, 'path'),
        ]
        for data, kwargs, err in cases:
            with self.subTest(err=err):
                self.overlay(data, **kwargs)
                with self.assertRaisesRegex(ValueError, err):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_ambiguous_root_frontmatter_keys_rejected(self):
        self.setup_package()
        for i, injected in enumerate((
            b'"name": changed',
            b"'name': changed",
            b'? name\n: changed',
            b'"n\\u0061me": changed',
            b'<<: {name: changed}',
            b'description: Duplicate description',
            b'  continued',
        )):
            with self.subTest(injected=injected):
                self.output = self.base / f'output-{i}'
                self.overlay(TRANS.replace(b'name: sample', b'name: sample\n'+injected))
                with self.assertRaisesRegex(ValueError, 'frontmatter'):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_noncanonical_values_preceding_identity_rejected(self):
        self.setup_package()
        cases = [
            # A multiline quoted scalar can absorb a column-zero name line.
            TRANS.replace(b'name: sample\ndescription: Sample',
                          b'description: "unfinished\nname: sample\nlicense: MIT"'),
            TRANS.replace(b'name: sample', b'id: [one]\nname: sample'),
            TRANS.replace(b'name: sample', b'id: !str one\nname: sample'),
            TRANS.replace(b'name: sample', b'id: &anchor one\nname: sample'),
            TRANS.replace(b'name: sample', b'id: *alias\nname: sample'),
            TRANS.replace(b'name: sample', b'id: >-\n  folded\nname: sample'),
            TRANS.replace(b'name: sample', b'id: "quoted" trailing\nname: sample'),
        ]
        for i, body in enumerate(cases):
            with self.subTest(body=body):
                self.output = self.base / f'prefix-{i}'
                self.overlay(body)
                with self.assertRaisesRegex(ValueError, 'frontmatter'):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_simple_scalar_values_preceding_identity_accepted(self):
        self.setup_package()
        prefix = "id: fixture-id\ntitle: \"Tiêu đề\"\nlabel: 'It''s valid'\n".encode()
        self.overlay(TRANS.replace(b'name: sample', prefix+b'name: sample'))
        self.assertEqual(self.build()['candidates'][0]['edition'], 'localized')

    def test_unicode_whitespace_cannot_change_identity(self):
        self.setup_package()
        for i, name in enumerate(("\u00a0sample", "sample\u00a0", "\u00a0'sample'",
                                  "sample\n \u00a0", "sample\n  \u2003")):
            with self.subTest(name=name):
                self.output = self.base / f'unicode-name-{i}'
                self.overlay(TRANS.replace(b'name: sample', f'name: {name}'.encode()))
                with self.assertRaisesRegex(ValueError, 'frontmatter identity'):
                    self.build()
                self.assertFalse(self.output.exists())

    def test_legacy_malformed_description_keeps_canonical_identity(self):
        # Some supplied SKILL.md files contain invalid YAML scalar quoting;
        # the identity gate checks canonical root keys, not arbitrary values.
        source = BODY.replace(b'description: Sample', b'description: "Trigger on "open a web page"."')
        self.setup_package(source_body=source)
        translated = source.replace(b'# English', '# Tiếng Việt'.encode())
        self.overlay(translated, originalSha256=sha(source))
        result = self.build()
        self.assertEqual(result['candidates'][0]['edition'], 'localized')

    def test_missing_overlay_and_existing_output_rejected(self):
        self.setup_package()
        self.overlay()
        (self.overlays/'SKILL.md').unlink()
        with self.assertRaisesRegex(ValueError, 'overlay'):
            self.build()
        self.output.mkdir()
        (self.output/'sentinel').write_bytes(b'untouched')
        self.write_overlays([])
        with self.assertRaisesRegex(ValueError,'output'):
            self.build()
        self.assertEqual((self.output/'sentinel').read_bytes(), b'untouched')

    def test_duplicate_overlay_and_no_overwrite(self):
        self.setup_package()
        row = self.overlay()
        self.write_overlays([row,row])
        with self.assertRaisesRegex(ValueError, 'duplicate'):
            self.build()
        self.assertFalse(self.output.exists())

    def test_excluded_candidate_recorded_but_not_packaged(self):
        self.setup_package(exclude='restricted/offline-only')
        self.overlay()
        self.build()
        self.assertFalse((self.output/'capability-pack.zip').exists())
        inv=json.loads((self.output/'review-inventory.json').read_text())
        self.assertEqual(inv['candidates'][0]['exclusionReason'],'restricted/offline-only')
        self.assertEqual(inv['candidates'][0]['localizedSha256'],sha(TRANS))
        self.assertFalse(inv['certified'])

    def test_identical_overlay_is_source_only(self):
        self.setup_package()
        self.overlay(BODY)
        out = self.build()
        self.assertEqual(out['candidates'][0]['edition'], 'source-only')
        self.assertIsNone(out['candidates'][0]['localizedSha256'])

    def test_bad_nested_digest_and_invalid_zip(self):
        lock = self.setup_package()
        lock['archives'][0]['sha256'] = '0'*64
        self.lock.write_text(json.dumps(lock))
        with self.assertRaisesRegex(ValueError,'archive.*hash'):
            self.build()
        raw = b'not a zip'
        self.source.write_bytes(raw)
        lock['sourceSha256'] = sha(raw)
        self.lock.write_text(json.dumps(lock))
        with self.assertRaisesRegex(ValueError,'invalid source ZIP'):
            self.build()

    def test_review_edition_and_registry_envelope(self):
        envelope = b'{"publisher":"original","version":"1.0.0"}'
        self.setup_package([('root/skills/sample/_meta.json', envelope)])
        self.overlay()
        inv = self.build()
        candidate = inv['candidates'][0]
        self.assertEqual(candidate['edition'], 'localized')
        self.assertEqual(candidate['archiveMetadata'][0]['sha256'], sha(envelope))
        self.assertEqual(candidate['archiveMetadata'][0]['path'], '_meta.json')
        self.assertIn('review-only', candidate['fileModePolicy'])
        with zipfile.ZipFile(self.output/'capability-pack.zip') as z:
            self.assertNotIn('skills/'+self.cid+'/_meta.json', z.namelist())
            manifest = json.loads(z.read('manifest.json'))
            self.assertIn('Việt hóa', manifest['skills'][0]['description'])
            self.assertEqual(z.getinfo('skills/'+self.cid+'/scripts/example.py').external_attr >> 16 & 0o777, 0o644)
        self.output = self.base/'source-only'
        self.write_overlays([])
        self.build()
        with zipfile.ZipFile(self.output/'capability-pack.zip') as z:
            self.assertIn('Chưa Việt hóa', json.loads(z.read('manifest.json'))['skills'][0]['description'])

    def test_oversize_native_skill_file(self):
        self.setup_package([('root/skills/sample/binary', b'x'*(10*1048576+1))])
        with self.assertRaisesRegex(ValueError,'size'):
            self.build()
        self.assertFalse(self.output.exists())

if __name__ == '__main__':
    unittest.main()
