// Exercise the settings APIs against the signed browser session prepared by
// global setup. The synthetic hosts are used only for metadata and never cloned.
import { test, expect } from './fixtures.mjs';
import { api, asB, cleanup, del, get, post, tokenOwner, track, withProjectMember } from '../lib/api.mjs';
import { cfg, uid } from '../lib/env.mjs';

const headers = { Origin: new URL(cfg.base).origin };

test.afterAll(cleanup);

async function credentialMetadata(response, secrets) {
  expect(response.status()).toBe(200);
  expect(response.headers()['cache-control']).toBe('no-store');
  const text = await response.text();
  for (const secret of secrets) {
    expect(text.includes(secret), 'credential responses keep tokens write-only').toBe(false);
  }
  return JSON.parse(text);
}

test('personal Git accounts can switch the active account on one host', async ({ request, identity }) => {
  const path = `/api/users/${identity.user.id}/git-http-credentials`;
  const host = `${uid('git-personal')}.example.test:8443`;
  const secrets = [uid('git-account-a'), uid('git-account-b')];
  const forHost = rows => rows.filter(row => row.host === host);
  const active = rows => forHost(rows).filter(account => account.active).map(account => account.id);
  const body = (username, token) => ({ host, name: username, platform: 'other', username, token });

  try {
    const first = await credentialMetadata(await request.put(path, {
      headers, data: body('first-account', secrets[0]),
    }), secrets);
    const [original] = forHost(first);
    expect(original?.active).toBe(true);

    const added = await credentialMetadata(await request.put(path, {
      headers, data: body('second-account', secrets[1]),
    }), secrets);
    const alternate = forHost(added).find(account => account.username === 'second-account');
    expect(alternate?.id).toBeTruthy();
    expect(alternate.id).not.toBe(original.id);
    expect(forHost(added)).toHaveLength(2);
    expect(active(added)).toEqual([original.id]);

    const activate = `${path}/${encodeURIComponent(alternate.id)}/activate`;
    if (cfg.tokenB) await api('POST', activate, {}, asB({ expect: 403, headers }));
    const switched = await credentialMetadata(await request.post(activate, { headers, data: {} }), secrets);
    expect(active(switched)).toEqual([alternate.id]);
    expect(active(await credentialMetadata(await request.get(path), secrets))).toEqual([alternate.id]);

    const removed = await credentialMetadata(await request.delete(`${path}/${encodeURIComponent(alternate.id)}`, { headers }), secrets);
    expect(forHost(removed).map(account => account.id)).toEqual([original.id]);
    expect(active(removed)).toEqual([original.id]);
  } finally {
    const remaining = await request.get(path).then(response => response.json());
    for (const { id } of forHost(remaining)) {
      expect((await request.delete(`${path}/${encodeURIComponent(id)}`, { headers })).status()).toBe(200);
    }
  }
});

test('shared project Git credentials require a bound host and keep the token private', async ({ request, identity }) => {
  const projectId = identity.projectId;
  const path = `/api/projects/${encodeURIComponent(projectId)}/git-http-credentials`;
  const host = `${uid('git-project')}.example.test`;
  const repoId = uid('git-credential-repo');
  const secret = uid('git-shared-token');
  const input = { host, username: 'project-account', token: secret };
  const member = cfg.tokenB ? await tokenOwner(cfg.tokenB) : null;

  expect((await request.put(path, { headers, data: input })).status()).toBe(400);
  track(`repository ${repoId}`, () => del(`/api/repositories?id=${encodeURIComponent(repoId)}`));
  await post('/api/repositories', { id: repoId, projectId, repoUrl: `https://${host}/team/e2e.git` });

  try {
    const before = await credentialMetadata(await request.get(path), [secret]);
    expect(before.hosts).toContain(host);
    expect(before.canManage).toBe(true);
    const saved = await credentialMetadata(await request.put(path, { headers, data: input }), [secret]);
    expect(saved.id).toBeTruthy();
    expect(saved.host).toBe(host);
    expect(saved.username).toBe(input.username);
    const itemPath = `${path}/${encodeURIComponent(saved.id)}`;

    if (member) {
      expect(member.id).not.toBe(identity.user.id);
      expect(member.isPlatformAdmin).toBe(false);
      const restore = await withProjectMember(member.id, 'member');
      try {
        const read = await get(path, asB({ expect: 200, raw: true }));
        expect(read.headers.get('cache-control')).toBe('no-store');
        expect(read.text.includes(secret), 'members receive only credential metadata').toBe(false);
        expect(read.data.canManage).toBe(false);
        expect(read.data.credentials).toContainEqual(expect.objectContaining({
          id: saved.id, host, username: input.username,
        }));
        await api('PUT', path, input, asB({ expect: 403, headers }));
        await api('DELETE', itemPath, undefined, asB({ expect: 403, headers }));
      } finally {
        await restore();
      }
    }

    const removed = await request.delete(itemPath, { headers });
    expect(removed.status()).toBe(204);
    expect(removed.headers()['cache-control']).toBe('no-store');
    const after = await credentialMetadata(await request.get(path), [secret]);
    expect(after.credentials.some(item => item.id === saved.id)).toBe(false);
  } finally {
    const remaining = await request.get(path).then(response => response.json());
    for (const { id } of remaining.credentials.filter(item => item.host === host)) {
      expect((await request.delete(`${path}/${encodeURIComponent(id)}`, { headers })).status()).toBe(204);
    }
  }
});
