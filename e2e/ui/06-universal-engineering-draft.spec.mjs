// Real HTTP + Chromium discovery/import of the upstream draft candidate.
// Not evidence of behavioral certification, SkillHub/MCP installation, or seed readiness.
// Stable IDs are written only in a clean disposable loopback test deployment.
import path from 'node:path';
import assert from 'node:assert/strict';
import { test, expect, watchErrors, openView } from './fixtures.mjs';
import { get, put, del, list } from '../lib/api.mjs';
import { cfg } from '../lib/env.mjs';
import { draftTargetAllowed, exportDraftCatalog } from '../lib/uec-draft.mjs';

const endpoints = [
  ['workflows', '/api/workflows', id=>'/api/workflows/'+id],
  ['roles', '/api/agents', id=>'/api/agents/'+id],
  ['skills', '/api/skills', id=>'/api/skills?id='+encodeURIComponent(id)],
  ['rules', '/api/rules', id=>'/api/rules?id='+encodeURIComponent(id)],
];

async function present(endpoint, definitions) {
  const wanted = new Set(definitions.map(a=>a.id));
  return list(await get(endpoint)).filter(a=>wanted.has(a.id));
}

function assertPrivate(items, definitions, kind) {
  expect(items.map(a=>a.id).sort()).toEqual(definitions.map(a=>a.id).sort());
  for (const item of items) {
    expect(item.projectId, kind+' '+item.id).toBe(cfg.projectId);
    expect(item.shared || false, kind+' '+item.id).toBe(false);
    expect(item.generic || false, kind+' '+item.id).toBe(false);
  }
}

// The initial absence check plus an exclusive disposable instance avoids
// overwrite. Cleanup deletes only exact persisted snapshots captured after
// successful writes. Unknown partial imports remain for disposal of this
// test-only database; never guess ownership of a row on a shared server.
async function removeCreated(definitions, snapshots) {
  const failures=[];
  for (const [kind, endpoint, deletePath] of endpoints) {
    try {
      const found = new Map((await present(endpoint,definitions[kind])).map(a=>[a.id,a]));
      for (const expected of [...definitions[kind]].reverse()) {
        const item=found.get(expected.id);
        if (!item) continue; // import may have been stopped by a validation error
        if (item.projectId!==cfg.projectId || item.name!==expected.name ||
            item.shared || item.generic || (kind==='workflows' && item.status!=='draft')) {
          failures.push('refused cleanup of modified or non-private '+item.id);
          continue;
        }
        try {
          const snapshot=snapshots.get(kind+'/'+item.id);
          assert.ok(snapshot,'no persisted snapshot captured; refuse cleanup');
          assert.deepEqual(item,snapshot,'persisted asset or revision changed; refuse cleanup');
          await del(deletePath(item.id));
        } catch (error) { failures.push(item.id+': '+error.message); }
      }
      const leftovers=await present(endpoint,definitions[kind]);
      if (leftovers.length) failures.push(kind+' remaining: '+leftovers.map(a=>a.id).join(', '));
    } catch(error) { failures.push(kind+': '+error.message); }
  }
  expect(failures, 'draft staging cleanup must succeed without altering existing resources').toEqual([]);
}

test('private Universal Engineering Catalog: exported candidates discoverable as 64 draft assets, never auto-seeded', async({page,identity}, testInfo)=>{
  test.skip(!draftTargetAllowed(cfg),
    'UEC stable-ID staging is limited to disposable e2e-auto loopback CI or AGENTFLOW_E2E_UEC_DRAFT=1.');
  test.setTimeout(480_000);
  // Outside CI, additionally require the temporary local.sh acceptance
  // login. A normal server on localhost is not a disposable staging target.
  if (!(process.env.CI==='true' && process.env.GITHUB_ACTIONS==='true')) {
    const local=await get('/api/auth/local',{auth:false});
    expect(local?.enabled,'use an exclusive disposable e2e/local.sh installation').toBe(true);
    expect(identity.user.loginName).toBe('e2e-local');
    expect(identity.user.id).toBe(900001);
  }
  expect(identity.user.isPlatformAdmin,'this isolated test requires the administrative fixture').toBe(true);
  const bundle=exportDraftCatalog(cfg);
  const definitions={
    workflows:[...bundle.sops,...bundle.pipelines],
    roles:bundle.roles, skills:bundle.skills, rules:bundle.rules,
  };
  const snapshots=new Map();
  const remember=(kind,items)=>items.forEach(item=>snapshots.set(kind+'/'+item.id,structuredClone(item)));
  let canCleanup=false;
  try {
    // No write and no cleanup before confirming every stable ID is free.
    for (const [kind,endpoint] of endpoints) {
      expect(await present(endpoint,definitions[kind]), kind+' must not be automatically installed or overwrite existing IDs').toEqual([]);
    }
    canCleanup=true;
    const errors=watchErrors(page);
    await page.addInitScript(()=>localStorage.setItem('loopforge.lang','vi'));

    // Real Capability Pack preflight and explicit consent.
    await openView(page,'skills');
    await expect.poll(()=>page.evaluate(()=>typeof state==='object'?state.projectFilter:null)).toBe(cfg.projectId);
    await expect(page.locator('#capabilityPackImport')).toBeVisible();
    await page.locator('#capabilityPackPick').setInputFiles(path.join(bundle.directory,'capability-pack.zip'));
    const cap=page.locator('#capabilityPackModal');
    await expect(cap).toBeVisible();
    await expect(cap.locator('#capabilityPackItems input:checked')).toHaveCount(42);
    await expect(cap.locator('#capabilityPackItems input:disabled')).toHaveCount(0);
    await expect(cap.locator('#capabilityPackApply')).toBeDisabled();
    expect(await present('/api/skills',bundle.skills)).toHaveLength(0);
    expect(await present('/api/rules',bundle.rules)).toHaveLength(0);
    await cap.locator('#capabilityPackConsent').check();
    await cap.locator('#capabilityPackApply').click();
    await expect(cap.locator('#capabilityPackStatus')).toHaveText('Đã tạo 42, bỏ qua 0, lỗi 0.');
    await expect(page.locator('#capabilityPackImport')).toBeEnabled();
    await cap.locator('#capabilityPackClose').click();
    await expect(cap).not.toBeVisible();
    const skills=await present('/api/skills',bundle.skills), rules=await present('/api/rules',bundle.rules);
    assertPrivate(skills,bundle.skills,'skill');
    assertPrivate(rules,bundle.rules,'rule');
    remember('skills',skills);
    remember('rules',rules);
    for (const skill of skills) expect(skill.source,skill.id+' is a local capability, not a verified SkillHub binding').toBeFalsy();
    for (const rule of rules) expect(rule.global || false).toBe(false);
    await expect(page.locator('#assetList [data-asset-id^="lf-"]')).toHaveCount(18);

    // Real portable role UI import, not a direct database seed.
    await openView(page,'agents');
    await expect.poll(()=>page.evaluate(()=>typeof state==='object'?state.projectFilter:null)).toBe(cfg.projectId);
    await expect(page.locator('#rolePackImport')).toBeVisible();
    await page.locator('#rolePackPick').setInputFiles(path.join(bundle.directory,'role-pack.json'));
    const role=page.locator('#rolePackModal');
    await expect(role).toBeVisible();
    await expect(role.locator('#rolePackPreview li')).toHaveCount(32);
    await expect(role.locator('#rolePackProblems li')).toHaveCount(0);
    await expect(role.locator('#rolePackApply')).toBeDisabled();
    await expect(role.locator('#rolePackHelp')).toContainText('không ghi đè');
    expect(await present('/api/agents',bundle.roles)).toHaveLength(0);
    await role.locator('#rolePackAcknowledge').check();
    await role.locator('#rolePackApply').click();
    await expect(role).not.toBeVisible({timeout:60_000});
    const roles=await present('/api/agents',bundle.roles);
    assertPrivate(roles,bundle.roles,'role');
    remember('roles',roles);
    const sourceRoles=new Map(bundle.roles.map(a=>[a.id,a]));
    for (const a of roles) {
      const source=sourceRoles.get(a.id);
      expect((a.skills||[]).sort(),a.id+' skills').toEqual([...(source.skills||[])].sort());
      expect((a.rules||[]).sort(),a.id+' rules').toEqual([...(source.rules||[])].sort());
      expect(a.mcpServers||[]).toEqual([]);
      expect(a.platformMcp||false).toBe(false);
    }
    await expect(page.locator('#agentList [data-agent-id^="lf-role-"]')).toHaveCount(32);
    for (const a of bundle.roles)
      await expect(page.locator('#agentList [data-agent-id="'+a.id+'"] .agent-row-who b')).toHaveText(a.name);
    await page.screenshot({path:testInfo.outputPath('uec-draft-roles-vi.png')});

    // The existing contract exposes the workflow import via API only. Insert
    // in dependency order, never publish/share/run or substitute fake evidence.
    for (const w of definitions.workflows) {
      const saved=await put('/api/workflows',w);
      expect(saved.id).toBe(w.id);
      expect(saved.status).toBe('draft');
      expect(saved.publishedRevision||0).toBe(0);
      remember('workflows',[saved]);
    }
    const saved=await present('/api/workflows',definitions.workflows);
    assertPrivate(saved,definitions.workflows,'workflow');
    remember('workflows',saved);
    for (const w of saved) {
      expect(w.status).toBe('draft');
      expect(w.publishedRevision||0).toBe(0);
      const source=definitions.workflows.find(a=>a.id===w.id);
      for (const n of source.nodes) {
        const stored=w.nodes.find(x=>x.id===n.id);
        expect(stored,n.id).toBeTruthy();
        if(n.type==='sop') {
          expect(stored.sopWorkflowId).toBe(n.sopWorkflowId);
          expect(stored.sopArtifactInputs||[]).toEqual(n.sopArtifactInputs||[]);
        }
        if(n.type==='agent') expect(stored.agentId).toBe(n.agentId);
      }
    }
    expect(saved.filter(w=>w.tags?.includes('sop'))).toHaveLength(24);
    expect(saved.filter(w=>w.tags?.includes('pipeline'))).toHaveLength(8);

    // Staging via API is reflected by actual browser catalog after reload.
    await page.goto('/#/sops');
    await page.reload();
    await expect(page.locator('#sopCatalog [data-sop^="lf-sop-"]')).toHaveCount(24);
    await expect(page.locator('#sopCatalog [data-sop^="lf-pipeline-"]')).toHaveCount(8);
    for (const w of definitions.workflows) {
      const card=page.locator('#sopCatalog [data-sop="'+w.id+'"]');
      await expect(card.locator('h3')).toHaveText(w.name);
      await expect(card.locator('.sop-badge-label').last()).toHaveText('Bản nháp');
    }
    await page.screenshot({path:testInfo.outputPath('uec-draft-workflows-vi.png')});
    // Every candidate opens its real designer, with its saved nodes.
    for (const w of definitions.workflows) {
      await page.goto('/#/flow/'+w.id);
      await expect(page.locator('#flowCommandTitle')).toHaveText(w.name);
      await expect(page.locator('#nodes .flow-node')).toHaveCount(w.nodes.length);
      for (const n of w.nodes) {
        await expect(page.locator('#nodes .flow-node[data-id="'+n.id+'"] .node-title')).toHaveText(n.name);
      }
    }
    const s=bundle.sops.find(w=>w.id==='lf-sop-frontend-delivery');
    await page.goto('/#/flow/'+s.id);
    const firstRole=s.nodes.find(n=>n.type==='agent');
    await page.locator('#nodes .flow-node[data-id="'+firstRole.id+'"]').click();
    await expect(page.locator('#properties select[data-p="agentId"]')).toHaveValue(firstRole.agentId);
    await page.screenshot({path:testInfo.outputPath('uec-draft-sop-designer-vi.png')});

    const p=bundle.pipelines.find(w=>w.id==='lf-pipeline-feature');
    await page.goto('/#/flow/'+p.id);
    const firstStage=p.nodes.find(n=>n.type==='sop');
    await page.locator('#nodes .flow-node[data-id="'+firstStage.id+'"]').click();
    await expect(page.locator('#properties select[data-p="sopWorkflowId"]')).toHaveValue(firstStage.sopWorkflowId);
    await page.screenshot({path:testInfo.outputPath('uec-draft-pipeline-designer-vi.png')});

    // Responsive discovery only, on test data (no real user's workspace).
    await page.setViewportSize({width:390,height:844});
    await page.goto('/#/sops');
    await expect(page.locator('#sopCatalog [data-sop="'+p.id+'"]')).toBeVisible();
    await page.screenshot({path:testInfo.outputPath('uec-draft-mobile-vi.png')});
    const candidateIds=new Set(definitions.workflows.map(w=>w.id));
    expect(list(await get('/api/runs')).filter(run=>candidateIds.has(run.workflowId)),
      'import must not execute any candidate').toEqual([]);
    expect(errors).toEqual([]);
  } finally {
    try { if (canCleanup) await removeCreated(definitions,snapshots); }
    finally { bundle.dispose(); }
  }
});
