// Paid real-model smoke on a disposable, private LoopForge test instance.
// Opt in explicitly; do not run concurrently with canonical-ID UI staging.
// One normal scenario per selected role; this is not the repeated behavioral
// protocol, independent review, approved SkillHub/MCP binding or certification.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {isDeepStrictEqual} from 'node:util';
import {test} from 'node:test';
import {api, get, put, del, list, cleanup, waitRun} from '../lib/api.mjs';
import {cfg} from '../lib/env.mjs';
import {createWorkflow, agentNode, startRun} from '../lib/fixtures.mjs';
import {exportDraftCatalog} from '../lib/uec-draft.mjs';
import {roleModelTargetAllowed, roleModelProvider, validateRoleModelEvidence} from '../lib/uec-role-model.mjs';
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
  assert.equal(roleModelTargetAllowed(cfg), true, 'Explicit disposable loopback e2e-auto target and real model opt-in required');
  assert.ok(cfg.token, 'a disposable staging API token is required');
  assert.deepEqual(validateMatrix(catalogRoot,candidateMatrix),[], 'stale or malformed candidate matrix');
  assert.equal((await get('/api/auth/local',{auth:false}))?.enabled, true,
    'a normal localhost production instance is not a disposable acceptance target');
  const project = await get('/api/projects/'+encodeURIComponent(cfg.projectId));
  assert.equal(project.id, cfg.projectId);
  assert.ok(!project.defaultRepositoryId && !(project.defaultRepositoryIds||[]).length,
    'role smoke must not inherit a default repository');
  const repositories = list(await get('/api/repositories'));
  assert.equal(repositories.filter(repo=>repo.projectId===cfg.projectId).length,0,
    'synthetic role smoke requires a project with no repository');
  const sandbox = list(await get('/api/sandboxes')).find(item=>item.id===cfg.modelSandbox);
  assert.ok(sandbox && sandbox.driver==='native' && sandbox.projectId===cfg.projectId && !sandbox.shared,
    'role smoke requires an isolated private native sandbox with the real CLI');
  const bundle = exportDraftCatalog(cfg);
  const definitions = {roles:bundle.roles, rules:bundle.rules, skills:bundle.skills};
  const createdWorkflows=[], createdRuns=[];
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
    await uploadZip('/api/capability-packs/import'+query+'&confirm=1',bytes);
    for (const role of bundle.roles) await put('/api/agents',{...role,projectId:cfg.projectId});

    const installed = await present('/api/agents',bundle.roles);
    assert.deepEqual(validateImportedRoleContracts({format:'loopforge-role-pack',schemaVersion:1,roles:bundle.roles},
      installed,cfg.projectId),[]);
    for (const [kind,endpoint] of endpoints.slice(1)) {
      const assets = await present(endpoint,definitions[kind]);
      assert.equal(assets.length,definitions[kind].length,`missing installed ${kind}`);
      for (const asset of assets) assert.ok(asset.projectId===cfg.projectId && !asset.shared && !asset.source && !asset.global,
        'unexpected privileged or external capability '+asset.id);
    }

    assert.equal(catalogCases.length,32);
    const selected = onlyRole ? bundle.roles.filter(role=>role.id===onlyRole) : bundle.roles;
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
      const run = await waitRun(started.id, r=>r.status==='succeeded',
        {timeoutMs:180_000,label:'real role model completion'});
      const pins=await get('/api/runs/'+encodeURIComponent(started.id)+'/asset-pins');
      const trace=await get('/api/runs/'+encodeURIComponent(started.id)+'/telemetry?nodeId=role');
      const artifactBodies={};
      for (const artifact of run.artifacts||[]) {
        if (artifact.nodeId!=='role' || !role.artifactOutputs.some(out=>out.name===artifact.name)) continue;
        artifactBodies[artifact.id]=(await api('GET',`/api/runs/${encodeURIComponent(started.id)}/artifacts/${encodeURIComponent(artifact.id)}`,
          undefined,{raw:true})).text;
      }
      assert.deepEqual(validateRoleModelEvidence({
        role,run,runId:started.id,workflowId,projectId:cfg.projectId,
        expectedProvider:roleModelProvider(cfg.executor),pins,telemetry:trace.events,artifactBodies,
      }),[],role.id);
      passed++;
      const node=run.nodes.role;
      // Compact evidence references only: never print artifact bodies or tool
      // payloads that could accidentally contain provider/private data.
      console.log(JSON.stringify({scope:'role-model-smoke-not-certification',roleId:role.id,
        runId:run.id,workflowId,caseId:normal.id,provider:node.provider,model:node.model,
        promptPin:pins.find(p=>p.assetId===role.id&&p.assetKind==='agent')?.hash,
        usage:node.usage?.totalTokens>0?node.usage.totalTokens:'unavailable',
        artifactSha256:(run.artifacts||[]).map(a=>a.sha256),
        completionEvents:trace.events.length}));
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
      if (canCleanup) for (const [kind,endpoint,deletePath] of endpoints) {
        const current=await present(endpoint,definitions[kind]);
        const available=new Map(current.map(a=>[a.id,a]));
        for (const expected of [...definitions[kind]].reverse()) {
          const got=available.get(expected.id);
          if (!got) continue;
          assert.ok(got.name===expected.name && got.description===expected.description &&
            got.projectId===cfg.projectId && !got.shared,'refusing cleanup of changed asset '+expected.id);
          if (kind==='roles') {
            assert.ok(got.prompt===expected.prompt && got.version===(expected.version||1) &&
              isDeepStrictEqual(got.skills,expected.skills) && isDeepStrictEqual(got.rules,expected.rules) &&
              !got.executorId && !got.model && !got.platformMcp && !got.knowledgeBase &&
              !(got.mcpServers||[]).length && !(got.hooks||[]).length,
            'refusing cleanup of changed role '+expected.id);
          } else if (kind==='rules') {
            assert.ok(got.content===expected.content && got.priority===expected.priority && !got.global,
              'refusing cleanup of changed rule '+expected.id);
          } else {
            const expectedBody=fs.readFileSync(path.join(catalogRoot,'capability','skills',expected.id,'SKILL.md'),'utf8');
            const fetched=await api('GET','/api/skills/'+encodeURIComponent(expected.id)+'/files/SKILL.md',undefined,{raw:true});
            assert.ok(!got.source && got.fileRefs?.length===1 && fetched.text===expectedBody,
              'refusing cleanup of changed skill '+expected.id);
          }
          await del(deletePath(got.id));
        }
        assert.deepEqual(await present(endpoint,definitions[kind]),[],`${kind} staging cleanup incomplete`);
      }
    } finally { bundle.dispose(); }
  }
});
