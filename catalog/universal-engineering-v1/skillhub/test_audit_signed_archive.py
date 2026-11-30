"""Synthetic signature/metadata cases; no marketplace package execution."""
import base64
import hashlib
import json
import stat
import unittest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat
from audit_zip import AuditError
from test_audit_zip import fixture, manifest
from audit_signed_archive import audit_signed_archive


class SignedArchiveTests(unittest.TestCase):
    def make_case(self, *, extra=None, meta=None, activated=1, org=False, raw_meta=None, meta_mode=stat.S_IFREG | 0o644):
        ns = 'org-test' if org else 'owner-test'
        files = [('SKILL.md', b'---\nname: example\n---\n', stat.S_IFREG | 0o644)]
        envelope = {'ownerId': '42', 'slug': 'example', 'version': '1.0.0', 'publishedAt': 1}
        if meta: envelope.update(meta)
        entries = files + [('_meta.json', json.dumps(envelope).encode() if raw_meta is None else raw_meta, meta_mode)]
        if extra: entries.extend(extra)
        raw = fixture(entries)
        m = manifest(files)
        m['namespace'] = {'handle': ns, 'publicSlug': 'example', 'canonicalName': '@'+ns+'/example'}
        content_hash = hashlib.sha256(''.join(f"{f['path']}:{f['sha256']}\n" for f in m['files']).encode()).hexdigest()
        payload = json.dumps({'v': 1, 'issuer': 'skillhub.cn', 'content_hash': content_hash, 'file_count': 1, 'issued_at': 2, 'package_md5': hashlib.md5(raw).hexdigest(), 'publisher_id': 42, 'publisher_user_name': 'owner-test', 'skill_slug': 'example', 'skill_version': '1.0.0', 'version_id': 99})
        key = Ed25519PrivateKey.generate()
        sig = {'signed': True, 'hash_version': 1, 'key_id': 'test-key', 'payload': payload, 'content_hash': content_hash, 'signature': base64.b64encode(key.sign(payload.encode())).decode()}
        keys = {'keys': [{'key_id': 'test-key', 'algorithm': 'Ed25519', 'issuer': 'skillhub.cn', 'status': 'active', 'activated_at': activated, 'public_key_raw_b64': base64.b64encode(key.public_key().public_bytes(Encoding.Raw, PublicFormat.Raw)).decode()}]}
        detail = {'slug': 'example', 'namespace': m['namespace'], 'owner': {'handle': 'owner-test'}}
        return [raw, m, sig, keys, detail, ns, 'example', '1.0.0']

    def test_valid_signed_envelope_is_still_quarantined(self):
        result = audit_signed_archive(*self.make_case())
        self.assertTrue(result['signatureVerified'])
        self.assertTrue(result['contentHashMatches'])
        self.assertFalse(result['certified'])
        self.assertEqual(result['status'], 'quarantined')
        self.assertEqual([f['path'] for f in result['files']], ['SKILL.md'])
        self.assertEqual(result['registryEnvelope']['path'], '_meta.json')

    def test_unlisted_file_cannot_hide_behind_envelope(self):
        with self.assertRaises(AuditError):
            audit_signed_archive(*self.make_case(extra=[('extra.sh', b'echo x', stat.S_IFREG | 0o644)]))

    def test_wrong_envelope_owner_is_rejected(self):
        with self.assertRaises(AuditError):
            audit_signed_archive(*self.make_case(meta={'ownerId': '43'}))

    def test_registry_slug_alias_is_not_implicitly_accepted(self):
        # Real marketplace variants had a different slug in the envelope.
        # Even with a valid signature and file list, require explicit identity.
        with self.assertRaisesRegex(AuditError, 'registry envelope identity mismatch'):
            audit_signed_archive(*self.make_case(meta={'slug': 'example-original'}))

    def test_unknown_metadata_field_is_rejected(self):
        with self.assertRaises(AuditError):
            audit_signed_archive(*self.make_case(meta={'command':'run'}))

    def test_signature_tampering_is_rejected(self):
        args = self.make_case(); args[2]['payload'] += ' '
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_wrong_namespace_is_rejected(self):
        args = self.make_case(); args[5] = 'other-owner'
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_organization_owner_mapping_is_explicit(self):
        args = self.make_case(org=True)
        self.assertTrue(audit_signed_archive(*args)['publisherMatchesRegistryOwner'])
        args[4]['owner']['handle'] = 'unknown'
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_late_key_activation_is_recorded_not_certified(self):
        result = audit_signed_archive(*self.make_case(activated=3))
        self.assertFalse(result['keyActivatedBeforeIssuance'])
        self.assertFalse(result['certified'])

    def test_unknown_key_is_rejected(self):
        args = self.make_case(); args[2]['key_id'] = 'unknown'
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_mutated_manifest_cannot_validate(self):
        args = self.make_case(); args[1]['files'][0]['sha256'] = '0'*64
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_unsafe_envelope_modes_are_rejected(self):
        for mode in (stat.S_IFLNK | 0o777, stat.S_IFREG | 0o755):
            with self.subTest(mode=mode), self.assertRaises(AuditError):
                audit_signed_archive(*self.make_case(meta_mode=mode))

    def test_duplicate_json_metadata_keys_are_rejected(self):
        with self.assertRaises(AuditError):
            audit_signed_archive(*self.make_case(raw_meta=b'{"ownerId":"42","ownerId":"42","slug":"example","version":"1.0.0","publishedAt":1}'))

    def test_duplicate_case_variant_cannot_be_hidden(self):
        with self.assertRaises(AuditError):
            audit_signed_archive(*self.make_case(extra=[('_META.JSON', b'{}', stat.S_IFREG | 0o644)]))

    def test_key_must_be_active_and_unique(self):
        args = self.make_case(); args[3]['keys'][0]['status'] = 'revoked'
        with self.assertRaises(AuditError): audit_signed_archive(*args)
        args = self.make_case(); args[3]['keys'].append(args[3]['keys'][0].copy())
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_changed_archive_bytes_cannot_validate(self):
        args = self.make_case(); args[0] += b'trailing data'
        with self.assertRaises(AuditError): audit_signed_archive(*args)

    def test_unsigned_response_is_rejected(self):
        args = self.make_case(); args[2]['signed'] = False
        with self.assertRaises(AuditError): audit_signed_archive(*args)

if __name__ == '__main__': unittest.main()
