import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const workflowPath = fileURLToPath(new URL('../../.github/workflows/release.yml', import.meta.url));

// Execute the real release tag-validation shell with disposable compose manifests.
function verificationScript() {
  const lines = readFileSync(workflowPath, 'utf8').split('\n');
  const step = lines.indexOf('      - name: Verify release tag');
  assert.notEqual(step, -1, 'release workflow must retain its tag verification step');
  const start = lines.indexOf('        run: |', step);
  assert.ok(start > step, 'release tag verification must execute a shell script');
  const body = [];
  for (const line of lines.slice(start + 1)) {
    if (line.trim() && !line.startsWith('          ')) break;
    body.push(line.startsWith('          ') ? line.slice(10) : '');
  }
  assert.ok(body.length > 0, 'release tag verification shell must not be empty');
  return body.join('\n');
}

function verifyRelease({ platformImage, isolatedImage, extraLines = [] }) {
  const directory = mkdtempSync(join(tmpdir(), 'loopforge-release-identity-'));
  const outputPath = join(directory, 'github-output');
  try {
    writeFileSync(join(directory, 'compose.yaml'), [
      'services:',
      '  platform:',
      '    image: ${LOOPFORGE_IMAGE:-' + platformImage + '}',
      '    environment:',
      '      AGENTFLOW_ISOLATED_IMAGE: ${LOOPFORGE_IMAGE:-' + isolatedImage + '}',
      ...extraLines,
      '',
    ].join('\n'));
    const standins = [
      'git() {',
      '  case "$1" in',
      '    rev-parse) printf "%s\\n" "fixture-commit" ;;',
      '    merge-base) return 0 ;;',
      '    *) echo "Unexpected git command" >&2; return 98 ;;',
      '  esac',
      '}',
      'gh() { printf "%s\\n" "success"; }',
    ].join('\n');
    const result = spawnSync('bash', ['-euo', 'pipefail', '-c', standins + '\n' + verificationScript()], {
      cwd: directory,
      encoding: 'utf8',
      env: {
        ...process.env,
        TAG: 'v0.4.3',
        GITHUB_REPOSITORY: 'roronoazoroshao/LoopForge',
        GITHUB_OUTPUT: outputPath,
      },
    });
    return { ...result, output: result.status === 0 ? readFileSync(outputPath, 'utf8') : '' };
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
}

const ownImage = 'ghcr.io/roronoazoroshao/loopforge:0.4.3';
const otherImage = 'ghcr.io/tencent/loopforge:0.4.3';

test('release refuses two same-version images owned by another GitHub repository', () => {
  const result = verifyRelease({ platformImage: otherImage, isolatedImage: otherImage });
  assert.notEqual(result.status, 0, 'matching tag numbers must not accept Tencent images for this fork');
  assert.match(result.stderr, /compose.yaml must pin/i, 'owner mismatch must reach and fail the image gate');
});

test('release refuses a fork platform image when the isolated runner still uses another owner', () => {
  const result = verifyRelease({ platformImage: ownImage, isolatedImage: otherImage });
  assert.notEqual(result.status, 0, 'both image defaults must use the same fork registry identity');
  assert.match(result.stderr, /compose.yaml must pin/i, 'mixed registries must fail the image gate');
});

test('release ignores matching image strings hidden in comments when active defaults are foreign', () => {
  const result = verifyRelease({
    platformImage: otherImage,
    isolatedImage: otherImage,
    extraLines: [
      '#    image: ${LOOPFORGE_IMAGE:-' + ownImage + '}',
      '#      AGENTFLOW_ISOLATED_IMAGE: ${LOOPFORGE_IMAGE:-' + ownImage + '}',
    ],
  });
  assert.notEqual(result.status, 0, 'comments cannot satisfy live compose identity checks');
  assert.match(result.stderr, /compose.yaml must pin/i);
});

test('release rejects correct fork owner with a version different from its tag', () => {
  const stale = 'ghcr.io/roronoazoroshao/loopforge:0.4.2';
  const result = verifyRelease({ platformImage: stale, isolatedImage: stale });
  assert.notEqual(result.status, 0, 'the image version must equal v0.4.3 tag');
  assert.match(result.stderr, /compose.yaml must pin/i);
});

test('release rejects a foreign platform even when a sibling service uses the right fork image', () => {
  const result = verifyRelease({
    platformImage: otherImage,
    isolatedImage: ownImage,
    extraLines: [
      '  unrelated:',
      '    image: ${LOOPFORGE_IMAGE:-' + ownImage + '}',
    ],
  });
  assert.notEqual(result.status, 0, 'a sibling image must not substitute the platform image');
  assert.match(result.stderr, /compose.yaml must pin/i);
});

test('release accepts the exact fork owner and version in both compose defaults', () => {
  const result = verifyRelease({ platformImage: ownImage, isolatedImage: ownImage });
  assert.equal(result.status, 0, result.stderr || 'the full tag validation shell should accept a correct fork image');
  assert.match(result.output, /^image=ghcr.io\/roronoazoroshao\/loopforge$/m);
  assert.match(result.output, /^version=0\.4\.3$/m);
});
