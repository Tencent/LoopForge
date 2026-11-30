# SkillHub curation — quarantine ledger

Source docs: https://github.com/Tencent/skillhub/blob/main/docs/api/README.md and https://github.com/Tencent/skillhub/blob/main/README_EN.md. Public listing evidence is a lead, not a snapshot. Each target has a search query; 18 have indexed public leads, 4 have observed version labels (not verified byte pins); other targets need search. Some leads are adjacent/specialized and must be replaced if scope mismatch. All 50 remain pending; 0 verified downloads, hashes, licenses or installations.

## Per-target procedure on a network-enabled isolated workstation
1. Query official SkillHub API (list, detail, versions), choose namespace + slug + exact immutable version; inspect latest vs selected, reject ambiguous namespace and license gaps. Preserve author and original URL.
2. Download official ZIP for chosen version only; do not execute anything. Record SHA256 and platform signature verification if available. Inventory all entries; reject path traversal, symlink, suspicious binaries, oversized/duplicate files. Read every file, dependency and script; analyze prompt injection, secret access, egress and permissions. Signature does not establish safety.
3. Review relevance to capability, scope overlap, license redistribution/translation permission, and behavioral tests on synthetic fixtures. Use independent reviewer evidence. No auto-update or run.
4. Only after approval, use actual LoopForge POST /api/skillhub/install in staging with explicit namespace, slug, version, projectId, id. Compare installed snapshot to reviewed snapshot, record provenance, and run negative cases; share only after cross-project authorization test. Never overwrite existing ID. Role binding is separate after approval.

Container DNS failed for api.skillhub.cn and github.com; web API fetch failed too. No credentials/instance provided. No binary files redistributed. Registry keeps observedVersion separate from version (verified pin), and installed=false.

## Offline integrity gate
Save the independently authenticated exact-version `/api/v1/skills/{slug}/files` response and ZIP. Run `python3 audit_zip.py package.zip files.json --version 1.0.0` from this directory (replace 1.0.0 with actual selected version). This is intentionally strict: root SKILL.md, regular entries, no ambiguous paths, bounded sizes, full file SHA256/size equality and explicit version. A valid result remains quarantined; the tool does not authenticate the API response, verify licensing, inspect semantic behavior, download, extract or install. Run `python3 -m unittest -v test_audit_zip.py` in this directory. 13 synthetic fixture tests executed locally; no real package bytes tested.

## 2026-11-30: signed registry envelope assessment (wave 1)

Official [signature protocol](https://skillhub.cn/docs/verify-signature?namespace=mbpz&slug=akshare-stock&version=1.0.1) distinguishes the publisher-file fingerprint from registry-generated `_meta.json`. The existing strict `audit_zip.py` is unchanged. `audit_signed_archive.py` is an optional offline audit for the observed v1 format, not an installation path: verify Ed25519 over the original payload string, bind slug/version/registry owner and namespace, verify the signed content SHA-256 against the exact file inventory, compare signed archive MD5 as supplemental evidence, and validate only the small root metadata envelope (expected keys/identity, no executable, symlink, duplicate or other unlisted files). SHA-256 of the original ZIP and the local envelope are recorded separately. The key is supplied from an authenticated registry response; this is not independent publisher trust. Other signature formats fail closed.

Run on an isolated audit workstation with Python and a separately reviewed Ed25519-capable `cryptography` environment (local check used Python 3.14 / cryptography 46.0.5). Do not install dependencies or run code from a candidate ZIP. `python3 -m unittest -v test_audit_zip.py test_audit_signed_archive.py` passed 29 cases. To audit saved official API responses and original ZIP bytes:

```sh
python3 audit_signed_archive.py package.zip files.json signature.json keys.json detail.json \
  --namespace verified-namespace --slug verified-slug --version 1.0.0
```

The four real ZIPs in [wave 1 evidence](../reviews/skillhub-signed-wave1-2026-11-30.json) verified signatures and 21 publisher files. All four show the published key activation timestamp later than signature issuance; this requires provider key-history clarification, not a security conclusion by itself. No installation or certification. Full-file semantic review, attribution/license, controlled execution, and independent acceptance are still outstanding. Earlier network failures and strict ZIP rejection evidence are retained as historical observations.

## Wave 3 — environment and relevance gates

The separate `catalog-skillhub-audit.yml` workflow runs offline synthetic checks without invoking the public ranking collector or downloading/executing SkillHub packages. The audit-only CPython 3.12 Linux x86_64 wheel lock pins cryptography 50.0.2, cffi 2.0.0 and pycparser 3.0; verify hashes on PyPI and install only binary wheels in a disposable venv. The prior system cryptography 46.0.5 has later upstream security fixes; it is retained as historical evidence only, not the recommended audit environment. See https://cryptography.io/en/latest/changelog/ and https://pypi.org/project/cryptography/50.0.2/.

Wave 3 evidence: two replacement candidates passed cryptographic/inventory checks but were rejected for capability relevance after complete text self-review. DevExpert's 31 hook/support scripts were statically triaged, 28 registered by the primary hook template. No hook enabled. All nine archives remain quarantined; seven full signed-archive audits passed, two rejected on metadata identity. No independent approval or behavioral certification.
