"""Read-only SkillHub signed-package audit; never extracts, installs or executes.

Requires cryptography (Ed25519). The caller must independently authenticate the
HTTPS API inputs and select an exact namespace/slug/version. The legacy strict
ZIP audit remains unchanged. Only a validated root registry envelope is treated
separately from the provider's signed publisher-file inventory.
"""
import argparse
import base64
import binascii
import hashlib
import io
import json
import re
import stat
import zipfile

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
from audit_zip import AuditError, MAX_ARCHIVE, MAX_ENTRIES, expected_files, audit_archive, read_limited

IDENT = re.compile(r'[A-Za-z0-9][A-Za-z0-9._-]{0,127}')
HEX128 = re.compile(r'[0-9a-f]{32}')
META_PATH = '_meta.json'
META_LIMIT = 4096


def unique_json(raw):
    def object_pairs(pairs):
        out = {}
        for k, v in pairs:
            if k in out:
                raise AuditError('duplicate JSON key')
            out[k] = v
        return out
    def reject_constant(_):
        raise AuditError('non-finite JSON value')
    try:
        return json.loads(raw, object_pairs_hook=object_pairs, parse_constant=reject_constant)
    except (ValueError, TypeError, UnicodeError) as exc:
        raise AuditError('invalid JSON evidence') from exc


def require(condition, message):
    if not condition:
        raise AuditError(message)


def integer(value):
    return type(value) is int and value > 0


def check_namespace(record, namespace, slug):
    require(isinstance(record, dict) and record.get('handle') == namespace
            and record.get('publicSlug') == slug
            and record.get('canonicalName') == '@' + namespace + '/' + slug,
            'namespace/slug evidence mismatch')


def audit_signed_archive(raw, manifest, signature, keys, detail, namespace, slug, version):
    require(isinstance(raw, bytes) and 0 < len(raw) <= MAX_ARCHIVE, 'invalid archive size')
    require(all(isinstance(x, str) and IDENT.fullmatch(x) for x in (namespace, slug)), 'invalid package identity')
    require(all(isinstance(x, dict) for x in (manifest, signature, keys, detail)), 'invalid evidence objects')
    listed = expected_files(manifest, version)
    require(META_PATH not in listed, 'registry envelope must not be a publisher file')
    check_namespace(manifest.get('namespace'), namespace, slug)
    check_namespace(detail.get('namespace'), namespace, slug)
    require(detail.get('slug') == slug, 'detail slug mismatch')
    owner = detail.get('owner')
    require(isinstance(owner, dict) and isinstance(owner.get('handle'), str) and IDENT.fullmatch(owner['handle']), 'missing registry owner')
    require(signature.get('signed') is True and type(signature.get('hash_version')) is int
            and signature['hash_version'] == 1, 'unsigned or unsupported signature format')
    payload_text = signature.get('payload')
    require(isinstance(payload_text, str) and 0 < len(payload_text.encode('utf-8')) <= 16384, 'invalid signature payload')
    key_id = signature.get('key_id')
    require(isinstance(key_id, str) and isinstance(keys.get('keys'), list), 'missing public key evidence')
    matches = [k for k in keys['keys'] if isinstance(k, dict) and k.get('key_id') == key_id]
    require(len(matches) == 1, 'unknown or duplicate public key')
    key = matches[0]
    require(key.get('algorithm') == 'Ed25519' and key.get('issuer') == 'skillhub.cn'
            and key.get('status') == 'active' and integer(key.get('activated_at')), 'untrusted key metadata')
    try:
        public = base64.b64decode(key['public_key_raw_b64'], validate=True)
        sig = base64.b64decode(signature['signature'], validate=True)
        Ed25519PublicKey.from_public_bytes(public).verify(sig, payload_text.encode('utf-8'))
    except (InvalidSignature, KeyError, ValueError, TypeError, binascii.Error) as exc:
        raise AuditError('Ed25519 verification failed') from exc
    payload = unique_json(payload_text)
    require(isinstance(payload, dict) and type(payload.get('v')) is int and payload['v'] == 1
            and payload.get('issuer') == 'skillhub.cn', 'invalid signed payload version/issuer')
    require(payload.get('skill_slug') == slug and payload.get('skill_version') == version,
            'signed package identity mismatch')
    require(integer(payload.get('publisher_id')) and payload.get('publisher_user_name') == owner['handle'],
            'signed publisher does not match registry owner')
    require(integer(payload.get('issued_at')) and integer(payload.get('version_id')),
            'invalid signed timestamps or version ID')
    require(type(payload.get('file_count')) is int and payload['file_count'] == len(listed), 'signed file count mismatch')
    content_hash = hashlib.sha256(''.join(f'{p}:{listed[p][1]}\n' for p in sorted(listed)).encode('utf-8')).hexdigest()
    require(payload.get('content_hash') == content_hash == signature.get('content_hash'), 'signed content hash mismatch')
    # MD5 is only a supplemental comparison with the signed envelope; all
    # publisher content is also validated against the signed SHA-256 inventory.
    md5 = payload.get('package_md5')
    require(isinstance(md5, str) and HEX128.fullmatch(md5) and hashlib.md5(raw).hexdigest() == md5,
            'signed package MD5 mismatch')
    envelope = None
    augmented = dict(manifest)
    augmented['files'] = list(manifest['files'])
    try:
        with zipfile.ZipFile(io.BytesIO(raw)) as z:
            require(len(z.infolist()) <= MAX_ENTRIES, 'too many entries')
            meta = [i for i in z.infolist() if i.filename == META_PATH]
            require(len(meta) <= 1, 'duplicate registry envelope')
            if meta:
                i = meta[0]
                mode = i.external_attr >> 16
                require(i.orig_filename == i.filename and not i.is_dir() and stat.S_IFMT(mode) in (0, stat.S_IFREG)
                        and not mode & 0o111 and 0 < i.file_size <= META_LIMIT
                        and not i.flag_bits & 1 and i.compress_type in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED),
                        'unsafe registry envelope')
                with z.open(i) as f:
                    data = f.read(META_LIMIT + 1)
                require(len(data) == i.file_size, 'invalid registry envelope size')
                m = unique_json(data.decode('utf-8'))
                require(isinstance(m, dict) and set(m) == {'ownerId', 'slug', 'version', 'publishedAt'},
                        'unexpected registry envelope fields')
                require(isinstance(m['ownerId'], str) and m['ownerId'] == str(payload['publisher_id'])
                        and m['slug'] == slug and m['version'] == version and integer(m['publishedAt']),
                        'registry envelope identity mismatch')
                envelope = {'path': META_PATH, 'size': len(data), 'sha256': hashlib.sha256(data).hexdigest()}
                # The original strict auditor verifies every original archive byte
                # against this local inventory; distinguish the unsigned envelope
                # hash from the signed publisher inventory in the result.
                augmented['files'].append(envelope)
    except (zipfile.BadZipFile, OSError, UnicodeError, RuntimeError, NotImplementedError) as exc:
        raise AuditError('unreadable registry envelope') from exc
    augmented['count'] = len(augmented['files'])
    result = audit_archive(raw, augmented, version)
    result['files'] = [f for f in result['files'] if f['path'] != META_PATH]
    if key['activated_at'] > payload['issued_at']:
        result['warnings'].append('platform key activation is later than signed issuance; confirm key history')
    result.update(namespace=namespace, slug=slug, signatureVerified=True, contentHashMatches=True,
                  packageMd5Matches=True, publisherMatchesRegistryOwner=True,
                  keyId=key_id, keyActivatedBeforeIssuance=key['activated_at'] <= payload['issued_at'],
                  keyActivatedAt=key['activated_at'], signatureIssuedAt=payload['issued_at'],
                  contentHash=content_hash, registryEnvelope=envelope,
                  limitations='Cryptographic verification using supplied registry key and metadata, not independent publisher trust, license or behavior approval. Registry envelope excluded from publisher SHA-256 fingerprint. Quarantined; no installation or certification.')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ('archive', 'manifest', 'signature', 'keys', 'detail'):
        parser.add_argument(name)
    for name in ('namespace', 'slug', 'version'):
        parser.add_argument('--'+name, required=True)
    args = parser.parse_args()
    try:
        objects = []
        for name in ('manifest', 'signature', 'keys', 'detail'):
            record = unique_json(read_limited(getattr(args, name), 4 * 1024 * 1024))
            require(isinstance(record, dict), 'invalid API response')
            if 'data' in record:
                require(record.get('code') == 0, 'API response not successful')
                record = record['data']
            objects.append(record)
        result = audit_signed_archive(read_limited(args.archive, MAX_ARCHIVE), *objects,
                                      args.namespace, args.slug, args.version)
    except (AuditError, OSError, ValueError, UnicodeError) as exc:
        parser.exit(1, 'REJECTED: '+str(exc)+'\n')
    print(json.dumps(result, ensure_ascii=True, indent=2))


if __name__ == '__main__':
    main()
