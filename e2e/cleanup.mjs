// Sweeps what a crashed or interrupted run left behind. Everything the suite
// creates lives in the dedicated e2e project or carries the e2e-auto prefix;
// resources of other projects are never touched.
//
//   AGENTFLOW_E2E_RUN_TAG=<tag> node cleanup.mjs  delete this invocation
//   node cleanup.mjs --all       sweep the dedicated test project (no concurrent suites)
//   node cleanup.mjs --dry-run  only list them
//   --project                    also retire the shared fixtures afterwards:
//                                deactivate business domain e2e-auto-domain and
//                                delete (archive) the test project; the next
//                                run's ensureProject restores it. Skipped, with
//                                a notice, when AGENTFLOW_E2E_PROJECT is not an
//                                e2e-auto* project
// Runs are matched by tag or by belonging to one of the matched issues (a
// schedule-job dispatch runs leftover todo issues on the project default SOP,
// so those runs carry no tag). Issues are deleted (force), not just closed.
// Throwaway accounts e2e-auto-user-* (api/72) cannot be deleted: their
// personal credentials are cleared and their password is reset to a random one.
// Exit code 1 when anything could not be removed.
import { randomBytes } from 'node:crypto';
import { api, get, del, post, put, list } from './lib/api.mjs';
import { cfg, requireToken, suiteOwned } from './lib/env.mjs';

requireToken();
const dry = process.argv.includes('--dry-run');
const all=process.argv.includes('--all');
const retireProject=process.argv.includes('--project');
const tag=process.env.AGENTFLOW_E2E_RUN_TAG;
if(!all&&!tag){console.log('No run tag supplied; nothing deleted. Use AGENTFLOW_E2E_RUN_TAG, or --all for an idle test project.');process.exit(0)}
const ours=item=>!!item&&(all?(item.projectId??item.executionContext?.projectId)===cfg.projectId:[item.id,item.name,item.title,item.input,item.workflowId,item.workflowSnapshot?.id].some(value=>String(value||'').includes(tag)));
const failures = [];
let removed = 0;

async function sweep(label, items, remove) {
  for (const item of items) {
    const id = item.id;
    if (dry) { console.log(`[dry-run] ${label} ${id}`); continue; }
    try {
      await remove(item);
      removed++;
      console.log(`deleted ${label} ${id}`);
    } catch (err) {
      failures.push(`${label} ${id}: ${err.message}`);
    }
  }
}

async function sweepCollection(label, path, filter = ours, deletePath = item => `${path}/${encodeURIComponent(item.id)}`) {
  const items = list(await get(path)).filter(item => item && !item.builtin && filter(item));
  await sweep(label, items, item => del(deletePath(item)));
}

const LIVE = new Set(['queued', 'pending', 'running', 'waiting', 'waiting_approval']);
const issues = list(await get(`/api/issues?projectId=${encodeURIComponent(cfg.projectId)}&limit=500`)).filter(ours);
const issueRuns = new Set();
for (const issue of issues) {
  for (const run of list(await get(`/api/issues/${encodeURIComponent(issue.id)}/runs`, { expect: [200, 404] }))) issueRuns.add(run.id);
}
const runs = list(await get(`/api/runs?projectId=${encodeURIComponent(cfg.projectId)}&limit=500`))
  .filter(run => ours(run) || issueRuns.has(run.id));
await sweep('run', runs, async run => {
  if (LIVE.has(run.status)) await post(`/api/runs/${run.id}/cancel`, {}, { expect: [200, 202, 400, 409] });
  // A just-cancelled run refuses deletion until it has settled.
  for (let attempt = 1; ; attempt++) {
    const res = await api('DELETE', `/api/runs/${run.id}`, undefined, { expect: [200, 204, 400, 404, 409], raw: true });
    if (![400, 409].includes(res.status)) break;
    if (attempt === 15) throw new Error(`DELETE -> HTTP ${res.status}: ${JSON.stringify(res.data).slice(0, 200)}`);
    await new Promise(r => setTimeout(r, 2000));
  }
});

// Open issues keep their LOOP binding and block the workflow delete; with
// their runs gone they can be deleted outright.
await sweep('issue', issues, issue => api('DELETE', `/api/issues/${encodeURIComponent(issue.id)}?force=true`, undefined, { expect: [200, 204, 404] }));

await sweepCollection('schedule job', '/api/schedule-jobs');
await sweepCollection('assistant task', '/api/assistant/tasks');
await sweepCollection('workflow', '/api/workflows');
await sweepCollection('agent', '/api/agents', item => ours(item) && !item.shared);
await sweepCollection('rule', '/api/rules', item => ours(item) && !item.shared);
await sweepCollection('skill', '/api/skills', item => ours(item) && !item.shared);
// mcp-<n>-project-<p> are the platform defaults, re-provisioned for every project.
await sweepCollection('mcp server', '/api/mcp-servers', item => ours(item) && !item.shared && !/^mcp-\d+-project-/.test(item.id));
await sweepCollection('sandbox', '/api/sandboxes');
await sweepCollection('knowledge connector', '/api/knowledge/connectors', item => ours(item) || (all && String(item.name || '').startsWith(cfg.prefix)));
// Repositories are deleted by query (DELETE /api/repositories?id=…).
await sweepCollection('repository', '/api/repositories', ours, item => `/api/repositories?id=${encodeURIComponent(item.id)}`);
// Runner-mode scenarios bind throwaway machines; a killed daemon cannot
// deregister itself, so its offline record is removed here.
const staleRunners = list(await get('/api/runners?mine=1')).filter(r => ours(r) && r.status !== 'online');
await sweep('runner', staleRunners, r => api('DELETE', `/api/runners/${encodeURIComponent(r.id)}`, undefined, { expect: [200, 404, 409] }));

// Throwaway accounts: no delete API, so neutralise them.
const accountPrefix = `${cfg.prefix}-user-`;
const accounts = (await get('/api/platform/accounts', { expect: [200, 403] })).accounts || [];
const users = new Map(list(await get('/api/users')).map(u => [u.id, u]));
const credentialsSet = u => u && (u.codexApiKeyConfigured || u.claudeCodeApiKeyConfigured || u.codexBaseUrl || u.claudeCodeBaseUrl || u.codexModels?.length || u.claudeCodeModels?.length);
const staleAccounts = accounts.filter(a => a.loginName.startsWith(accountPrefix) && (all || a.loginName.includes(tag)) && credentialsSet(users.get(a.userId)))
  .map(a => ({ ...a, id: a.loginName }));
const secret = () => randomBytes(18).toString('base64url');
await sweep('account credentials', staleAccounts, async account => {
  const password = secret();
  await put(`/api/platform/accounts/${account.userId}/password`, { password });
  const res = await api('POST', '/api/auth/password', { login: account.loginName, password }, { auth: false, headers: { Origin: cfg.base }, raw: true });
  const cookie = res.headers.getSetCookie().map(c => c.split(';')[0]).find(c => c.startsWith('agentflow_user=') && c !== 'agentflow_user=');
  if (!cookie) throw new Error('password login set no session cookie');
  const session = { cookie, headers: { Origin: cfg.base } };
  await put(`/api/users/${account.userId}/credentials`, { codexApiKeyClear: true, claudeCodeApiKeyClear: true, codexBaseUrl: '', claudeCodeBaseUrl: '', codexModels: [], claudeCodeModels: [] }, session);
  await api('POST', '/api/auth/logout', {}, { ...session, expect: [200, 204] });
  await put(`/api/platform/accounts/${account.userId}/password`, { password: secret() });
});

// Only suite-owned fixtures (e2e-auto prefix) are retired: AGENTFLOW_E2E_PROJECT
// may name a real project, which must never be archived by a sweep.
if (retireProject && !suiteOwned(cfg.projectId)) {
  console.log(`--project: ${cfg.projectId} is not an ${cfg.prefix}* project; leaving it and the business domain as they are`);
} else if (retireProject) {
  const domainId = `${cfg.prefix}-domain`;
  const domain = (await get('/api/business-domains', { expect: [200, 403] })).items?.find(i => i.domain?.id === domainId && suiteOwned(i.domain.id))?.domain;
  await sweep('business domain (deactivate)', domain?.active ? [domain] : [], d => put('/api/business-domains', { ...d, active: false }));
  const project = await get(`/api/projects/${encodeURIComponent(cfg.projectId)}`, { expect: [200, 404] });
  await sweep('project (archive)', project?.id === cfg.projectId ? [project] : [], p => api('DELETE', `/api/projects/${encodeURIComponent(p.id)}`, undefined, { expect: [200, 204, 404] }));
}

console.log(dry ? 'dry run finished' : `removed ${removed} item(s)`);
if (failures.length) {
  console.error(`could not remove:\n  ${failures.join('\n  ')}`);
  process.exitCode = 1;
}
