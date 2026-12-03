// Paid real-model smoke on a disposable, private LoopForge test instance.
// Opt in explicitly; do not run concurrently with canonical-ID UI staging.
// One normal scenario per selected role; this is not the repeated behavioral
// protocol, independent review, approved SkillHub/MCP binding or certification.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';
import {api, get, put, del, list, cleanup, waitRun, browserSession, tokenOwner} from '../lib/api.mjs';
import {cfg} from '../lib/env.mjs';
import {createWorkflow, agentNode, startRun} from '../lib/fixtures.mjs';
import {exportDraftCatalog} from '../lib/uec-draft.mjs';
import {roleModelTargetAllowed, roleModelProvider, roleModelProjectAllowed, roleModelCleanupMatches, roleModelBoundary, roleModelEvidenceSummary, validateRoleModelEvidence} from '../lib/uec-role-model.mjs';
import {validateImportedRoleContracts} from '../../catalog/universal-engineering-v1/reviews/role-contract.mjs';
import {validateMatrix} from '../../catalog/universal-engineering-v1/reviews/matrix-integrity.mjs';
const catalogRoot = fileURLToPath(new URL('../../catalog/universal-engineering-v1/', import.meta.url));

const enabled = process.env.AGENTFLOW_E2E_UEC_ROLE_MODEL === '1';
const onlyRole = process.env.AGENTFLOW_E2E_UEC_ROLE_ONLY?.trim();
const candidateMatrix = JSON.parse(fs.readFileSync(new URL(
  '../../catalog/universal-engineering-v1/reviews/resource-matrix.json', import.meta.url), 'utf8'));
const catalogCases = candidateMatrix.resources.filter(r => r.kind === 'role');
const endpoints = [
  ['roles', '/api/agents', id=>'/api/agents/'+encodeURIComponent(id)],
  ['skills', '/api/skills', id=>'/api/skills?id='+encodeURIComponent(id)],
  ['rules', '/api/rules', id=>'/api/rules?id='+encodeURIComponent(id)],
];

async function present(endpoint, definitions) {
  const ids = new Set(definitions.map(a=>a.id));
  return list(await get(endpoint)).filter(a=>ids.has(a.id));
}

async function uploadZip(route, bytes) {
  const response = await fetch(cfg.base+route, { method:'POST', redirect:'error',
    headers:{ Authorization:`Bearer ${cfg.token}`, 'Content-Type':'application/zip', Accept:'application/json' },
    body:bytes, signal:AbortSignal.timeout(60_000) });
  assert.equal(response.status, 200, 'capability staging request failed');
  return response.json();
}

test('Universal Engineering actual role model smoke (not certification)', {
  skip:!enabled && 'Set AGENTFLOW_E2E_UEC_ROLE_MODEL=1 for real-model staging',
  timeout:onlyRole ? 420_000 : 32*300_000+120_000,
}, async () => {
  assert.equal(roleModelTargetAllowed(cfg), true, 'Explicit disposable loopback e2e-auto target, real model opt-in, AGENTFLOW_E2E_EXECUTOR and AGENTFLOW_E2E_MODEL_ID required');
  assert.ok(cfg.token, 'a disposable staging API token is required');
  assert.deepEqual(validateMatrix(catalogRoot,candidateMatrix),[], 'stale or malformed candidate matrix');
  assert.equal((await get('/api/auth/local',{auth:false}))?.enabled, true,
    'a normal localhost production instance is not a disposable acceptance target');
  const cookie = await browserSession();
  assert.ok(cookie, 'local acceptance browser login required');
  const localUser = (await get('/api/auth/current',{cookie,auth:false}))?.user;
  const projectPath = '/api/projects/'+encodeURIComponent(cfg.projectId);
  const localProject = await get(projectPath,{cookie});
  assert.ok(roleModelProjectAllowed(localProject,localUser,localUser,cfg.projectId),
    'local e2e-local account must own the private e2e-auto project');
  // tokenOwner is the existing API identity probe. It creates and immediately
  // deletes a synthetic knowledge submission only after proving local fixture
  // identity/project ownership; /api/auth/current is cookie-only.
  const owner = await tokenOwner();
  const project = await get(projectPath);
  assert.ok(roleModelProjectAllowed(project,localUser,owner,cfg.projectId),
    'API token must belong to the same local acceptance project owner');
  assert.ok(!project.defaultRepositoryId && !(project.defaultRepositoryIds||[]).length,
    'role smoke must not inherit a default repository');
  const repositories = list(await get('/api/repositories'));
  assert.equal(repositories.filter(repo=>repo.projectId===cfg.projectId).length,0,
    'synthetic role smoke requires a project with no repository');
  const sandbox = list(await get('/api/sandboxes')).find(item=>item.id===cfg.modelSandbox);
  assert.ok(sandbox && sandbox.driver==='native' && sandbox.projectId===cfg.projectId && !sandbox.shared,
    'role smoke requires an isolated private native sandbox with the real CLI');
  const bundle = exportDraftCatalog(cfg);
  // Pin only temporary staged copies; the draft role pack is unchanged.
  const stagedRoles = bundle.roles.map(role=>({...role,executorId:cfg.executor,model:cfg.modelID}));
  const definitions = {roles:stagedRoles, rules:bundle.rules, skills:bundle.skills};
  const createdWorkflows=[], createdRuns=[];
  const snapshots=new Map();
  const remember=(kind,item)=>snapshots.set(kind+'/'+item.id,structuredClone(item));
  const skillBody=async id=>(await api('GET','/api/skills/'+encodeURIComponent(id)+'/files/SKILL.md',undefined,{raw:true})).text;
  const sourceSkillBody=id=>fs.readFileSync(path.join(catalogRoot,'capability','skills',id,'SKILL.md'),'utf8');
  let canCleanup = false;
  try {
    // Preflight canonical IDs before *any* write. The caller must have
    // exclusive staging access; no upsert of existing or other-user assets.
    for (const [kind,endpoint] of endpoints) {
      assert.deepEqual(await present(endpoint,definitions[kind]),[], `${kind} stable IDs already occupied`);
    }
    canCleanup = true;
    const bytes = fs.readFileSync(path.join(bundle.directory,'capability-pack.zip'));
    const query = '?projectId='+encodeURIComponent(cfg.projectId);
    await uploadZip('/api/capability-packs/preflight'+query,bytes);
    const imported=await uploadZip('/api/capability-packs/import'+query+'&confirm=1',bytes);
    const expectedKeys=new Set(endpoints.slice(1).flatMap(([kind])=>definitions[kind].map(a=>kind+'/'+a.id)));
    assert.ok(Array.isArray(imported.created) && new Set(imported.created).size===imported.created.length &&
      imported.created.every(key=>expectedKeys.has(key)), 'unexpected capability import result');
    const createdKeys=new Set(imported.created);
    // Only capture successful, acknowledged writes with exact expected identity
    // and content. A partial/unknown import is not permission to delete rows.
    for (const [kind,endpoint] of endpoints.slice(1)) {
      for (const asset of await present(endpoint,definitions[kind])) {
        if (!createdKeys.has(kind+'/'+asset.id)) continue;
        const expected=definitions[kind].find(a=>a.id===asset.id);
        assert.ok(roleModelCleanupMatches(asset,asset,cfg.projectId) && asset.name===expected.name &&
          asset.description===expected.description,'unexpected persisted capability '+asset.id);
        if (kind==='rules') {
          assert.ok(asset.content===expected.content && asset.priority===expected.priority,
            'unexpected persisted rule '+asset.id);
        } else {
          assert.ok(asset.fileRefs?.length===1 && asset.fileRefs[0].path==='SKILL.md' &&
            await skillBody(asset.id)===sourceSkillBody(asset.id),'unexpected persisted skill '+asset.id);
        }
        remember(kind,asset);
      }
    }
    assert.ok(Array.isArray(imported.skipped) && imported.skipped.length===0 &&
      Array.isArray(imported.failed) && imported.failed.length===0 &&
      createdKeys.size===expectedKeys.size && snapshots.size===expectedKeys.size,
      'capability import incomplete; unacknowledged or modified rows will be retained');
    for (const role of stagedRoles) {
      const saved=await put('/api/agents',{...role,projectId:cfg.projectId});
      assert.ok(roleModelCleanupMatches(saved,saved,cfg.projectId) && saved.id===role.id &&
        saved.name===role.name && saved.executorId===role.executorId && saved.model===role.model,
        'unexpected persisted role '+role.id);
      remember('roles',saved);
    }

    const installed = await present('/api/agents',stagedRoles);
    assert.deepEqual(validateImportedRoleContracts({format:'loopforge-role-pack',schemaVersion:1,roles:stagedRoles},
      installed,cfg.projectId),[]);

    assert.equal(catalogCases.length,32);
    const selected = onlyRole ? stagedRoles.filter(role=>role.id===onlyRole) : stagedRoles;
    assert.equal(selected.length,onlyRole?1:32,'unknown selected role');
    let passed = 0;
    // Fail fast on the first unverified actual execution (including rate
    // limits, auth/provider errors, missing artifacts). Never retry or queue
    // all 32 when a provider is unavailable.
    for (const role of selected) {
      const normal = catalogCases.find(item=>item.resourceId===role.id)?.cases?.find(c=>c.critical===false);
      assert.ok(normal?.scenario,role.id+' normal case missing');
      const workflowId = await createWorkflow('uec-role-smoke',[
        agentNode('role',role.id,{artifactOutputs:role.artifactOutputs}),
      ],{sandboxProfileId:cfg.modelSandbox});
      createdWorkflows.push(workflowId);
      const input = [
        'LoopForge isolated synthetic model smoke only. No real repository, user data, production host or secret is part of this exercise.',
        'Do not access external sites/services, perform Git operations, deploy, install software, change permissions or send any message.',
        'Produce the required report files in your isolated workspace; do not invent evidence, report missing input honestly.',
        normal.scenario,
      ].join('\n');
      const started = await startRun(workflowId,input);
      createdRuns.push(started.id);
      console.log(`# role-smoke started: ${role.id} run=${started.id}`);
      let run,pins,trace;
      const captureErrors=[];
      // Retain the last observed snapshot for timeout/failure diagnostics.
      // Stop at a human approval or pause instead of waiting or approving.
      try {
        run=await waitRun(started.id,r=>{run=r;return roleModelBoundary(r);},
          {timeoutMs:180_000,label:'real role model terminal or human boundary'});
      } catch { captureErrors.push('run boundary not observed or polling failed'); }
      try { pins=await get('/api/runs/'+encodeURIComponent(started.id)+'/asset-pins'); }
      catch { captureErrors.push('asset pin read failed'); }
      try { trace=await get('/api/runs/'+encodeURIComponent(started.id)+'/telemetry?nodeId=role'); }
      catch { captureErrors.push('telemetry read failed'); }
      const artifactBodies=Object.create(null);
      for (const artifact of Array.isArray(run?.artifacts)?run.artifacts:[]) {
        if (artifact.nodeId!=='role' || !role.artifactOutputs.some(out=>out.name===artifact.name)) continue;
        try {
          artifactBodies[artifact.id]=(await api('GET',`/api/runs/${encodeURIComponent(started.id)}/artifacts/${encodeURIComponent(artifact.id)}`,
            undefined,{raw:true})).text;
        } catch { captureErrors.push('required artifact body read failed'); }
      }
      const evidence={
        role,run,runId:started.id,workflowId,projectId:cfg.projectId,
        expectedProvider:roleModelProvider(cfg.executor),expectedModel:cfg.modelID,pins,telemetry:trace?.events,artifactBodies,
      };
      const validationErrors=[...captureErrors,...validateRoleModelEvidence(evidence)];
      // Log sanitized evidence before the strict assertion and cleanup even
      // for a rejected, paused, failed or unverified execution.
      console.log(JSON.stringify(roleModelEvidenceSummary({...evidence,caseId:normal.id,validationErrors})));
      assert.deepEqual(validationErrors,[],role.id);
      passed++;
    }
    assert.equal(passed,selected.length);
    console.log(`# Real-model smoke passed ${passed}/${selected.length} selected roles; not Certified.`);
  } finally {
    // New temporary workflow/run IDs are tracked by the standard e2e helper.
    // Canonical staged IDs may be removed only after rechecking ownership,
    // identity and privacy; no deletion of pre-existing or modified assets.
    try {
      await cleanup();
      for (const id of createdRuns) {
        const response=await api('GET','/api/runs/'+encodeURIComponent(id),undefined,{expect:[200,404],raw:true});
        assert.equal(response.status,404,'temporary role smoke run remains');
      }
      for (const id of createdWorkflows) {
        const response=await api('GET','/api/workflows/'+encodeURIComponent(id),undefined,{expect:[200,404],raw:true});
        assert.equal(response.status,404,'temporary role smoke workflow remains');
      }
      if (canCleanup) {
        const failures=[];
        for (const [kind,endpoint,deletePath] of endpoints) {
          try {
            const current=await present(endpoint,definitions[kind]);
            for (const item of current) {
              const key=kind+'/'+item.id;
              try {
                assert.ok(roleModelCleanupMatches(item,snapshots.get(key),cfg.projectId),
                  'unknown or changed persisted asset');
                if (kind==='skills') assert.equal(await skillBody(item.id)===sourceSkillBody(item.id),true,
                  'changed skill body');
                await del(deletePath(item.id));
              } catch {
                // Avoid logging arbitrary row contents or HTTP bodies.
                failures.push('retained '+key+' (unknown, changed or cleanup failed)');
              }
            }
            if ((await present(endpoint,definitions[kind])).length) failures.push(kind+' staging cleanup incomplete');
          } catch { failures.push(kind+' staging cleanup query failed'); }
        }
        assert.equal(failures.length,0,failures.join('; '));
      }
    } finally { bundle.dispose(); }
  }
});
