import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const migration = '003_public_catalog_vi_upgrade.sql';

test('historical public catalog translation requires manual operator opt-in', () => {
  const install = readFileSync(path.join(root, 'scripts/install-schema-extensions.sh'), 'utf8');
  assert.match(install, /migrations\/seed\/\*\.sql/, 'installer must continue loading new starter seeds');
  assert.ok(!readdirSync(path.join(root, 'migrations/seed')).includes(migration),
    'historical upgrade must never be replayed on install or pull');
  assert.ok(existsSync(path.join(root, 'migrations/manual', migration)),
    'historical upgrade must remain available explicitly to the operator');
  assert.doesNotMatch(install, /003_public_catalog_vi_upgrade\.sql/,
    'installer must not invoke the manual upgrade');
});
