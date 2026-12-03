"""Build a private offline draft review pack from the exact user's skill.zip.

Never fetches, installs, executes, enables or binds a skill. The pinned input
and overlays remain outside git. A structural pack is not runtime approval.
"""
import argparse
import hashlib
import io
import json
import re
import stat
import zipfile
from pathlib import Path, PurePosixPath

LOCK = Path(__file__).with_name('user-bundle-lock.json')
MIB = 1 << 20
MAX_ZIP = 65 * MIB
MAX_UNPACKED = 128 * MIB
MAX_ENTRIES = 10000
MAX_MANIFEST = 2 * MIB
MAX_FILE = 10 * MIB
MAX_SKILL = 64 * MIB
MAX_FILES = 500
MAX_SKILLS = 100
ID = re.compile(r'^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$')
HASH = re.compile(r'^[0-9a-f]{64}$')
FENCE = re.compile(rb'^[ \t]*(`{3,}|~{3,})([^\r\n]*)')
ROOT_KEY = re.compile(r'([A-Za-z][A-Za-z0-9_-]*):(?:[ \t]+(.*))?')
POLICY = 'Private review only. The exporter performs no import; manual import is permitted only in a disposable private staging project with no Runner or credentials. Do not run, bind, share, publish, seed, activate or certify. Source-only entries are not localized.'


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def assert_hash(data, expected, label):
    if not isinstance(expected, str) or not HASH.fullmatch(expected) or sha256(data) != expected:
        raise ValueError(f'{label} hash mismatch')


def load_json_raw(data, label):
    def no_duplicate(pairs):
        out = {}
        for key, value in pairs:
            if key in out:
                raise ValueError(f'{label} duplicate JSON key: {key}')
            out[key] = value
        return out
    try:
        return json.loads(data, object_pairs_hook=no_duplicate)
    except (UnicodeError, json.JSONDecodeError) as exc:
        raise ValueError(f'invalid {label} JSON') from exc


def read_regular(path, label, limit):
    path = Path(path)
    if path.is_symlink() or any(parent.is_symlink() for parent in path.parents):
        raise ValueError(f'{label} symlink forbidden')
    if not path.is_file():
        raise ValueError(f'missing or invalid {label}')
    if path.stat().st_size > limit:
        raise ValueError(f'{label} exceeds size limit')
    with path.open('rb') as f:
        data = f.read(limit + 1)
    if len(data) > limit:
        raise ValueError(f'{label} exceeds size limit')
    return data


def relative_path(name, max_bytes=300):
    if (not isinstance(name, str) or not name or len(name.encode('utf-8')) > max_bytes
            or name.startswith('/') or '\\' in name or ':' in name or name != name.strip()
            or any(ord(ch) < 32 or ord(ch) == 127 for ch in name)
            or any(part in ('', '.', '..') for part in name.split('/'))):
        raise ValueError(f'invalid path: {name!r}')
    return name


def archive_entries(raw, label, ignored_symlinks=()):
    """Validate every entry, including unused and root directories. Never extract."""
    try:
        z = zipfile.ZipFile(io.BytesIO(raw))
    except zipfile.BadZipFile as exc:
        raise ValueError(f'invalid {label} ZIP') from exc
    with z:
        infos = z.infolist()
        if len(infos) > MAX_ENTRIES:
            raise ValueError(f'{label} ZIP entry count exceeds limit')
        exclusions = {}
        for entry in ignored_symlinks:
            path = relative_path(entry['path'])
            if path in exclusions:
                raise ValueError(f'duplicate excluded symlink: {path}')
            exclusions[path] = entry['sha256']
        found = set()
        seen = {}
        files = {}
        total = 0
        for item in infos:
            # zipfile .filename truncates NUL, .orig_filename does not.
            if item.orig_filename != item.filename:
                raise ValueError(f'invalid path in {label} ZIP')
            name = relative_path(item.filename.removesuffix('/'))
            folded = name.casefold()
            if folded in seen:
                raise ValueError(f'duplicate ZIP path: {name}')
            mode = item.external_attr >> 16
            kind = stat.S_IFMT(mode)
            if kind == stat.S_IFLNK:
                if name not in exclusions:
                    raise ValueError(f'unexpected symlink: {name}')
                if item.file_size > MAX_FILE:
                    raise ValueError(f'oversized ignored symlink: {name}')
                assert_hash(z.read(item), exclusions[name], 'ignored symlink')
                found.add(name)
                seen[folded] = 'file'
                continue
            if item.is_dir():
                if kind not in (0, stat.S_IFDIR) or item.file_size:
                    raise ValueError(f'non-regular directory: {name}')
                seen[folded] = 'dir'
                continue
            if kind not in (0, stat.S_IFREG):
                raise ValueError(f'non-regular ZIP entry: {name}')
            total += item.file_size
            if total > MAX_UNPACKED:
                raise ValueError(f'{label} decompressed ZIP exceeds size limit')
            try:
                body = z.read(item)
            except (zipfile.BadZipFile, RuntimeError, NotImplementedError) as exc:
                raise ValueError(f'invalid ZIP entry: {name}') from exc
            if len(body) != item.file_size:
                raise ValueError(f'invalid ZIP entry size: {name}')
            seen[folded] = 'file'
            files[name] = body
        if found != exclusions.keys():
            raise ValueError('pinned ignored symlink missing')
        # Refuse file/parent collision, including case variants.
        for name in seen:
            parts = name.split('/')
            for i in range(1, len(parts)):
                if seen.get('/'.join(parts[:i])) == 'file':
                    raise ValueError(f'ZIP file/directory collision: {name}')
        return files


def simple_prefix_scalar(value):
    """A preceding value must end on its own line, before the identity key."""
    value = (value or '').strip(' \t')
    if ID.fullmatch(value) or re.fullmatch(r"'(?:[^']|'')*'", value):
        return True
    if value.startswith('"'):
        try:
            return isinstance(json.loads(value), str)
        except json.JSONDecodeError:
            return False
    return False


def skill_name(body):
    try:
        doc = body.decode('utf-8').replace('\r\n', '\n')
    except UnicodeDecodeError as exc:
        raise ValueError('invalid UTF-8 SKILL.md') from exc
    if '\x00' in doc:
        raise ValueError('invalid UTF-8 SKILL.md')
    frontmatter = re.match(r'\A---[ \t]*\n(.*?)\n---[ \t]*(?:\n|\Z)', doc, re.DOTALL)
    if not frontmatter:
        raise ValueError('missing SKILL.md frontmatter identity')
    # Recognize only the canonical column-zero plain-key mapping used by
    # this pinned bundle. Reject alternate root key syntax (quoted, explicit,
    # merge, aliases, tags, etc.) and duplicate keys. This is deliberately
    # not a general YAML validator: legacy non-identity scalar values can be
    # malformed and are preserved for offline review, not runtime approval.
    fields = {}
    key = None
    for line in frontmatter[1].splitlines():
        # YAML separates the value with ASCII whitespace; other spaces
        # may be part of a scalar, including an indented continuation.
        if not line.strip(' \t') or line.lstrip(' \t').startswith('#'):
            continue
        if line.startswith((' ', '\t')):
            # A continuation before or within name can hide or change it.
            if 'name' not in fields or key == 'name':
                raise ValueError('ambiguous SKILL.md frontmatter identity')
            continue
        match = ROOT_KEY.fullmatch(line)
        if not match:
            raise ValueError('unsupported SKILL.md frontmatter root key')
        key, value = match.groups()
        if key in fields:
            raise ValueError('duplicate SKILL.md frontmatter root key')
        if key != 'name' and 'name' not in fields and not simple_prefix_scalar(value):
            raise ValueError('unsupported SKILL.md frontmatter value before identity')
        fields[key] = value
    name = (fields.get('name') or '').strip(' \t')
    if name[:1] in ("'", '"') and len(name) >= 2 and name[-1] == name[0]:
        name = name[1:-1]
    if not ID.fullmatch(name):
        raise ValueError('invalid SKILL.md frontmatter identity')
    return name


def fenced_blocks(body):
    """Capture complete raw Markdown fences, including delimiters/line endings."""
    result, current, marker = [], [], None
    for line in body.splitlines(keepends=True):
        match = FENCE.match(line)
        if marker is None:
            if match:
                marker = match[1]
                current = [line]
        else:
            current.append(line)
            if (match and match[1][:1] == marker[:1] and len(match[1]) >= len(marker)
                    and not match[2].strip()):
                result.append(b''.join(current))
                current, marker = [], None
    if marker is not None:
        result.append(b''.join(current))
    return result


def read_translations(directory, source_hash, candidates):
    directory = Path(directory)
    doc = load_json_raw(read_regular(directory/'translations.json', 'overlay manifest', MAX_MANIFEST), 'overlay manifest')
    if (not isinstance(doc, dict) or set(doc) != {'schemaVersion','sourceSha256','translations'}
            or type(doc['schemaVersion']) is not int or doc['schemaVersion'] != 1
            or doc['sourceSha256'] != source_hash or not isinstance(doc['translations'], list)):
        raise ValueError('invalid overlay manifest or source hash')
    result, used, seen_ids = {}, set(), set()
    for entry in doc['translations']:
        if not isinstance(entry, dict) or set(entry) != {'id','originalSha256','localizedSha256','file'}:
            raise ValueError('invalid overlay entry')
        cid = entry['id']
        if not isinstance(cid, str) or cid not in candidates:
            raise ValueError('unknown overlay candidate ID')
        if cid in seen_ids:
            raise ValueError(f'duplicate overlay candidate: {cid}')
        seen_ids.add(cid)
        path = relative_path(entry['file'])
        if PurePosixPath(path).name != 'SKILL.md':
            raise ValueError(f'overlay filename must retain SKILL.md: {path}')
        if path.casefold() in used:
            raise ValueError(f'duplicate overlay path: {path}')
        used.add(path.casefold())
        original = candidates[cid]
        original_body = original['body']
        assert_hash(original_body, entry['originalSha256'], 'original overlay')
        localized = read_regular(directory/path, 'localized overlay', MAX_FILE)
        assert_hash(localized, entry['localizedSha256'], 'localized overlay')
        if skill_name(localized) != original['record']['name']:
            raise ValueError(f'localized identity changed: {cid}')
        if fenced_blocks(localized) != fenced_blocks(original_body):
            raise ValueError(f'localized fenced code changed: {cid}')
        if localized != original_body:
            result[cid] = localized
    return result


# Report explicit relative Markdown links which leave the skill root, and
# names of other pinned skills mentioned as qualified skill references.
LINK = re.compile(r'\]\(([^\s)#]+)(?:#[^\s)]*)?\)')
SKILL_REF = re.compile(r'(?:superpowers:|skill:|skills/)([a-z0-9-]+)')


def dependencies(body, names):
    doc = body.decode('utf-8')
    links = sorted({p for p in LINK.findall(doc) if p.startswith('../')})
    references = sorted(set(SKILL_REF.findall(doc)) & names)
    return {'relativeParentLinks':links, 'qualifiedSkillReferences':references,
            'status':'static-hints-only; verify references before runtime'}


def json_bytes(value):
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=2)+'\n').encode('utf-8')


def load_candidates(raw, lock):
    if (not isinstance(lock, dict) or lock.get('schemaVersion') != 1
            or not isinstance(lock.get('archives'), list)):
        raise ValueError('invalid source lock')
    assert_hash(raw, lock.get('sourceSha256'), 'source ZIP')
    outer = archive_entries(raw, 'source')
    candidates = {}
    archive_paths = set()
    all_count = all_bytes = 0
    for archive in lock['archives']:
        path = relative_path(archive['path'])
        if path in archive_paths:
            raise ValueError('duplicate archive path in lock')
        archive_paths.add(path)
        if path not in outer:
            raise ValueError(f'locked source archive missing: {path}')
        nested = outer[path]
        assert_hash(nested, archive['sha256'], f'archive {path}')
        files = archive_entries(nested, path, archive.get('ignoredSymlinks', ()))
        all_count += len(files)
        all_bytes += sum(map(len, files.values()))
        if all_bytes > MAX_UNPACKED:
            raise ValueError('all nested archives exceed decompressed size limit')
        if all_count > MAX_ENTRIES:
            raise ValueError('all nested archives exceed file count limit')
        actual = {p for p in files if PurePosixPath(p).name == 'SKILL.md'}
        expected = {record['sourcePath'] for record in archive['skills']}
        if len(expected) != len(archive['skills']) or actual != expected:
            raise ValueError(f'locked source skill paths differ: {path}')
        for record in archive['skills']:
            cid, sp = record['id'], relative_path(record['sourcePath'])
            if not isinstance(cid, str) or not ID.fullmatch(cid) or cid != cid.casefold() or cid in candidates:
                raise ValueError(f'invalid or duplicate candidate ID: {cid}')
            if type(record.get('reviewPack')) is not bool or (not record['reviewPack'] and not record.get('exclusionReason')):
                raise ValueError(f'invalid pack eligibility: {cid}')
            if record.get('licenseEvidence') == 'restricted-personal-use' and record['reviewPack']:
                raise ValueError(f'restricted source must be excluded: {cid}')
            prefix = sp[:-len('SKILL.md')]
            body = files[sp]
            assert_hash(body, record['sourceSha256'], f'original skill {cid}')
            if skill_name(body) != record['name']:
                raise ValueError(f'locked source identity differs: {cid}')
            subtree = {p[len(prefix):]: b for p,b in files.items() if p.startswith(prefix)}
            # Root control files are not inherited. Only specific pinned license
            # text, outside a skill root and applicable to it, may be copied.
            inherited = {}
            for lp in record.get('licensePaths', []):
                lp = relative_path(lp)
                base = PurePosixPath(lp).name
                ancestor = lp[:-len(base)]
                if (not prefix.startswith(ancestor) or lp not in files
                        or not re.match(r'(?i)^(LICENSE|LICENCE|COPYING|NOTICE|THIRD_PARTY_NOTICES)(?:[._-].*)?$', base)):
                    raise ValueError(f'invalid inherited notice path: {lp}')
                if lp.startswith(prefix):
                    continue
                if base.casefold() in {p.casefold() for p in subtree}:
                    if subtree.get(base) != files[lp]:
                        raise ValueError(f'inherited notice collision: {cid}/{base}')
                else:
                    subtree[base] = files[lp]
                    inherited[base] = lp
            candidates[cid.casefold()] = {'record':record, 'archive':path,
                                         'body':body, 'subtree':subtree,
                                         'inheritedNotices':inherited}
    actual_archives = {p for p in outer if p.startswith('skill/') and p.lower().endswith('.zip')}
    if actual_archives != archive_paths:
        raise ValueError('locked nested archive paths differ')
    return candidates


def pack_entries(candidates, translations):
    manifest = {'format':'loopforge-capability-pack','schemaVersion':1,'skills':[], 'rules':[]}
    entries, inventory = {}, []
    names = {c['record']['name'] for c in candidates.values()}
    for cid, source in sorted(candidates.items()):
        rec = source['record']
        localized = translations.get(cid)
        body = source['body'] if localized is None else localized
        subtree = {**source['subtree'], 'SKILL.md':body}
        # Registry envelope describes the original, not this review snapshot.
        # Keep it in the hash-pinned source ZIP, not the portable derivative.
        envelope = []
        if '_meta.json' in subtree and rec['reviewPack']:
            raw_meta = subtree.pop('_meta.json')
            envelope.append({'path':'_meta.json', 'sha256':sha256(raw_meta), 'bytes':len(raw_meta)})
        item = {**rec, 'sourceArchive':source['archive'],
                'edition':'source-only' if localized is None else 'localized',
                'localizedSha256':None if localized is None else sha256(localized),
                'inheritedNotices':source['inheritedNotices'],
                'archiveMetadata':envelope,
                'fileModePolicy':'review-only 0644; original archive retains modes; no scripts executed',
                'dependencies':dependencies(source['body'], names),
                'runtimeApproved':False,
                'publicationAllowed':False,
                'files':[{ 'path':p, 'sha256':sha256(b), 'bytes':len(b)}
                         for p,b in sorted(subtree.items())]}
        inventory.append(item)
        if not rec['reviewPack']:
            continue
        if len(subtree) > MAX_FILES or sum(map(len, subtree.values())) > MAX_SKILL:
            raise ValueError(f'{cid}: skill size or file count exceeds native limits')
        folded = set()
        for p,b in sorted(subtree.items()):
            relative_path(p)
            full = relative_path(f'skills/{cid}/{p}')
            if p.casefold() in folded:
                raise ValueError(f'duplicate skill output path: {p}')
            folded.add(p.casefold())
            if len(b) > MAX_FILE:
                raise ValueError(f'{cid}: file size exceeds native limit: {p}')
            entries[full] = b
        entry = {'id':cid, 'name':rec['name'],
                 'description':('Việt hóa SKILL.md; tài liệu phụ trợ giữ nguyên. ' if localized is not None else 'Chưa Việt hóa; giữ nguyên SKILL.md nguồn. ') + 'Dự thảo cách ly, không kích hoạt hoặc gắn vai trò.'}
        if rec.get('license'):
            entry['license'] = rec['license']
        manifest['skills'].append(entry)
    if not manifest['skills']:
        return {}, inventory
    if len(manifest['skills']) > MAX_SKILLS:
        raise ValueError('native skill count exceeds limit')
    entries['manifest.json'] = json_bytes(manifest)
    if len(entries['manifest.json']) > MAX_MANIFEST:
        raise ValueError('native manifest size exceeds limit')
    entries['README.md'] = (POLICY+'\n').encode()
    if len(entries) > MAX_ENTRIES or sum(map(len, entries.values())) > MAX_UNPACKED:
        raise ValueError('native review pack limits exceeded')
    return entries, inventory


def build_review_pack(source, overlays, output, *, lock_path=LOCK):
    output = Path(output)
    if output.exists() or output.is_symlink() or any(p.is_symlink() for p in output.parents):
        raise ValueError('output must be a fresh private directory')
    lock = load_json_raw(read_regular(lock_path,'source lock', MAX_MANIFEST), 'source lock')
    raw = read_regular(source, 'source ZIP', MAX_ZIP)
    candidates = load_candidates(raw, lock)
    translations = read_translations(overlays, lock['sourceSha256'], candidates)
    entries, inventory = pack_entries(candidates, translations)
    pack = None
    if entries:
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, 'w', compression=zipfile.ZIP_DEFLATED) as z:
            for name, body in sorted(entries.items()):
                info = zipfile.ZipInfo(name, date_time=(1980,1,1,0,0,0))
                info.compress_type = zipfile.ZIP_DEFLATED
                # Review-only; no executable bit, no symlinks or auto hooks.
                info.external_attr = 0o100644 << 16
                z.writestr(info, body)
        pack = buf.getvalue()
        if len(pack) > MAX_ZIP:
            raise ValueError('native compressed ZIP size exceeds limit')
    review = {'schemaVersion':1, 'format':'loopforge-user-bundle-review',
              'status':'draft', 'certified':False, 'private':True,
              'activationAllowed':False, 'publicationAllowed':False,
              'runtimeApproved':False, 'policy':POLICY,
              'sourceSha256':lock['sourceSha256'],
              'capabilityPackSha256':None if pack is None else sha256(pack),
              'candidates':inventory,
              'counts':{'sourceCandidates':len(inventory), 'localized':len(translations),
                        'sourceOnly':len(inventory)-len(translations),
                        'reviewPackSkills':sum(c['reviewPack'] for c in inventory)}}
    output.mkdir(mode=0o700, parents=True, exist_ok=False)
    if pack is not None:
        with (output/'capability-pack.zip').open('xb') as f:
            f.write(pack)
    with (output/'review-inventory.json').open('xb') as f:
        f.write(json_bytes(review))
    return review


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source',type=Path)
    parser.add_argument('overlays',type=Path)
    parser.add_argument('output',type=Path)
    args = parser.parse_args()
    try:
        review = build_review_pack(args.source,args.overlays,args.output)
    except (ValueError, OSError, zipfile.BadZipFile) as exc:
        parser.error(str(exc))
    print(json.dumps({'status':'draft','certified':False, **review['counts']},ensure_ascii=False))


if __name__ == '__main__':
    main()
