import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { api, cleanup, del, ensureProject, get, post, put, track } from '../lib/api.mjs';
import { cfg, uid } from '../lib/env.mjs';

after(cleanup);

test('project credential creation, renaming, and deletion expose only metadata', async () => {
  await ensureProject();
  const path = `/api/projects/${encodeURIComponent(cfg.projectId)}/credentials`;
  const secret = `test-only-${randomUUID()}`;
  const input = {
    name: uid('credential'),
    kind: 'token',
    fields: [{ name: 'ARTIFACT_TOKEN', value: secret }],
  };
  const created = await post(path, input, { expect: 201, raw: true });
  const { id } = created.data;
  assert.ok(id);
  const itemPath = `${path}/${encodeURIComponent(id)}`;
  track(`credential ${id}`, () => del(itemPath));
  assert.equal(created.data.projectId, cfg.projectId);
  assert.deepEqual(created.data.variables, ['ARTIFACT_TOKEN']);

  const renamed = await put(itemPath, {
    name: input.name,
    kind: input.kind,
    disabled: true,
    fields: [{ name: 'RELEASE_TOKEN', previousName: 'ARTIFACT_TOKEN' }],
  }, { expect: 200, raw: true });
  assert.deepEqual(renamed.data.variables, ['RELEASE_TOKEN']);
  assert.equal(renamed.data.disabled, true);

  const listed = await get(path, { expect: 200, raw: true });
  assert.equal(listed.data.canManage, true);
  const metadata = listed.data.credentials.find(item => item.id === id);
  assert.equal(metadata?.name, input.name);
  assert.equal(metadata.kind, input.kind);
  assert.deepEqual(metadata.variables, ['RELEASE_TOKEN']);
  assert.equal(metadata.disabled, true);
  for (const response of [created, renamed, listed]) {
    assert.equal(response.headers.get('cache-control'), 'no-store');
    assert.ok(!response.text.includes(secret), 'credential values must stay write-only');
  }

  await del(itemPath, { expect: 204 });
  assert.ok(!(await get(path)).credentials.some(item => item.id === id));
});

// The repository-level GitHub account selection is personal: it is read and
// written for the caller only, and a repository id the caller cannot use is
// rejected instead of silently saved. The route ships with the backend ticket,
// so the suite skips it until that deployment is live.
test('per-repository GitHub accounts are personal and validate the repository', async (t) => {
  const current = await get('/api/auth/current');
  const userId = current.user?.id;
  assert.ok(userId, 'the suite token must belong to a user');
  const path = `/api/users/${encodeURIComponent(userId)}/git-repository-accounts`;
  const probe = await api('GET', path, undefined, { expect: [200, 404], raw: true });
  if (probe.status === 404) return t.skip('GET /api/users/{id}/git-repository-accounts is not deployed yet');
  assert.ok(Array.isArray(probe.data), 'the list is a bare array');
  assert.equal(probe.headers.get('cache-control'), 'no-store');
  for (const row of probe.data) {
    assert.equal(row.host, 'github.com');
    assert.match(row.repoPath, /^[a-z0-9._-]+\/[a-z0-9._-]+$/);
    assert.equal(typeof row.credentialId, 'string');
    assert.ok(!Number.isNaN(Date.parse(row.updatedAt)), 'updatedAt is a timestamp');
  }

  const missing = await api('PUT', path, { repositoryId: uid('missing-repo'), credentialId: '' }, { expect: [400, 403, 404], raw: true });
  assert.equal(missing.status, 404, JSON.stringify(missing.data));
  assert.equal(missing.data.code, 'repository_not_found');
});
