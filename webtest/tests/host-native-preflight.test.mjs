import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { chmodSync, mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const preflight = path.join(root, 'scripts/deploy/host-native-preflight.sh');
const head = execFileSync('git', ['-C', root, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();

function fixture(t) {
  const dir = mkdtempSync(path.join(tmpdir(), 'lf-host-preflight-test-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const mock = path.join(dir, 'mock-bin');
  mkdirSync(mock);
  writeFileSync(path.join(mock, 'go'), `#!/usr/bin/env bash
if [[ "$1" != version || "$2" != -m ]]; then exit 90; fi
if [[ "$3" == *rollback* ]]; then rev=8bfe4e2ff965d1929bf39d2546715285c52d97a7; else rev="\${TEST_CANDIDATE_REV}"; fi
printf '  build\\tvcs.revision=%s\\n' "$rev"
`);
  writeFileSync(path.join(mock, 'systemctl'), `#!/usr/bin/env bash
if [[ "$1" != --user || "$2" != is-active ]]; then exit 91; fi
if [[ "$3" == "\${TEST_INACTIVE_SERVICE}" ]]; then echo inactive; exit 3; fi
echo active
`);
  chmodSync(path.join(mock, 'go'), 0o755);
  chmodSync(path.join(mock, 'systemctl'), 0o755);
  for (const f of ['candidate-bin', 'rollback-bin', 'db-backup.sql', 'docker.sock']) {
    const fp = path.join(dir, f);
    writeFileSync(fp, f === 'db-backup.sql' ? 'FAKE TEST BACKUP DATA' : '');
    chmodSync(fp, 0o700);
  }
  const proc = path.join(dir, 'proc');
  for (const pid of ['101', '202']) {
    mkdirSync(path.join(proc, pid), { recursive: true });
    writeFileSync(path.join(proc, pid, 'status'), `Name:\tfixture\nGroups:\t${process.getgid()} 9999\n`);
  }
  const backup = path.join(dir, 'db-backup.sql');
  const sha = execFileSync('sha256sum', [backup], { encoding: 'utf8' }).split(/\s+/)[0];
  writeFileSync(path.join(dir, 'restore.receipt'), `backup_sha256=${sha}\nrestore_ok=true\n`);
  writeFileSync(path.join(dir, 'drain.receipt'), `drained_at_epoch=${Math.floor(Date.now()/1000)}\nactive_runs=0\n`);
  const args = [
    '--repo', root,
    '--candidate', path.join(dir, 'candidate-bin'),
    '--rollback', path.join(dir, 'rollback-bin'),
    '--backend-pid', '101',
    '--runner-pid', '202',
    '--backend-service', 'lf-backend',
    '--proxy-service', 'lf-proxy',
    '--socket', path.join(dir, 'docker.sock'),
    '--proc-root', proc,
    '--backup', backup,
    '--restore-receipt', path.join(dir, 'restore.receipt'),
    '--drain-receipt', path.join(dir, 'drain.receipt'),
  ];
  const run = (extraArgs = [], env = {}) => spawnSync('bash', [preflight, ...args, ...extraArgs], {
    encoding: 'utf8',
    env: {
      ...process.env,
      PATH: `${mock}:${process.env.PATH}`,
      LOOPFORGE_PREFLIGHT_TEST_MODE: '1',
      TEST_CANDIDATE_REV: head,
      ...env,
    },
  });
  return { dir, args, run, proc };
}

test('blocks a host-native cutover without explicit verified inputs', () => {
  const r = spawnSync('bash', [preflight], { encoding: 'utf8' });
  assert.equal(r.status, 2);
  assert.match(r.stderr, /BLOCKED/);
});

test('rejects a candidate binary built from the wrong main commit', t => {
  const f = fixture(t);
  const r = f.run([], { TEST_CANDIDATE_REV: 'deadbeefdeadbeefdeadbeefdeadbeefdeadbeef' });
  assert.equal(r.status, 2, r.stderr);
  assert.match(r.stderr, /revision/i);
});

test('rejects an inactive ingress service despite valid file receipts', t => {
  const f = fixture(t);
  const r = f.run([], { TEST_INACTIVE_SERVICE: 'lf-proxy' });
  assert.equal(r.status, 2, r.stderr);
  assert.match(r.stderr, /(proxy|ingress)/i);
});

test('rejects stale Docker socket process groups', t => {
  const f = fixture(t);
  writeFileSync(path.join(f.proc, '202', 'status'), 'Name:\tfixture\nGroups:\t9999\n');
  const r = f.run();
  assert.equal(r.status, 2, r.stderr);
  assert.match(r.stderr, /docker group/i);
});

test('rejects missing backup restore attestation', t => {
  const f = fixture(t);
  writeFileSync(path.join(f.dir, 'restore.receipt'), 'restore_ok=false\n');
  const r = f.run();
  assert.equal(r.status, 2, r.stderr);
  assert.match(r.stderr, /(restore|backup)/i);
});

test('requires a managed backend service rather than a direct live PID', t => {
  const f = fixture(t);
  const r = f.run(['--backend-service', '']);
  assert.equal(r.status, 2, r.stderr);
  assert.match(r.stderr, /(managed backend|service)/i);
});

test('rejects stale drain receipt despite zero declared active runs', t => {
  const f = fixture(t);
  writeFileSync(path.join(f.dir, 'drain.receipt'), 'drained_at_epoch=1\nactive_runs=0\n');
  const r = f.run();
  assert.equal(r.status, 2, r.stderr);
  assert.match(r.stderr, /drain receipt too old/i);
});

test('fresh fixture passes read-only precheck without changing evidence files', t => {
  const f = fixture(t);
  const before = readFileSync(path.join(f.dir, 'drain.receipt'));
  const r = f.run();
  assert.equal(r.status, 0, r.stderr);
  assert.match(r.stdout, /PRECHECK PASS/);
  assert.match(r.stdout, /fixture|test/i);
  assert.deepEqual(readFileSync(path.join(f.dir, 'drain.receipt')), before);
  assert.doesNotMatch(r.stdout + r.stderr, /(secret|token|password)=/i);
});
