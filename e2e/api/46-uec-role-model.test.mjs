// Paid real-model smoke on a disposable, private LoopForge test instance.
// Opt in explicitly; do not run concurrently with canonical-ID UI staging.
// One normal scenario per selected role; this is not the repeated behavioral
// protocol, independent review, approved SkillHub/MCP binding or certification.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {randomBytes} from 'node:crypto';
import {isDeepStrictEqual} from 'node:util';
import {execFileSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';
import {api, get, put, del, list, cleanup, waitRun, browserSession, tokenOwner} from '../lib/api.mjs';
import {cfg} from '../lib/env.mjs';
import {createWorkflow, script, agentNode, startRun} from '../lib/fixtures.mjs';
import {exportDraftCatalog} from '../lib/uec-draft.mjs';
import {roleModelTargetAllowed, roleModelProvider, roleModelProjectAllowed, roleModelCleanupMatches, roleModelBoundary, roleModelEvidenceSummary, validateRoleModelEvidence, roleModelSandboxAllowed, roleModelRunnerAllowed, roleModelIsolationScript, validateRoleModelIsolationProbe} from '../lib/uec-role-model.mjs';
import {summarizeRoleSmokeRecord,summarizeRoleSmokeTerminal} from '../lib/uec-role-smoke-diagnostics.mjs';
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
  cfg.runnerID=process.env.AGENTFLOW_E2E_UEC_RUNNER_ID?.trim();
  assert.equal(roleModelTargetAllowed(cfg), true, 'Explicit disposable loopback e2e-auto target, real model opt-in, AGENTFLOW_E2E_EXECUTOR AGENTFLOW_E2E_MODEL_ID and AGENTFLOW_E2E_UEC_RUNNER_ID required');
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
  const assertRunner=async()=>assert.ok(roleModelRunnerAllowed(await get('/api/runners/default?projectId='+encodeURIComponent(cfg.projectId)),cfg),
    'select one dedicated online e2e-local project Runner; auto/platform/cloud pool and implicit defaults are not allowed');
  await assertRunner();
  // Do not probe alternate Docker contexts/privileged access if local
  // Docker is unavailable. On a disposable co-located host this prevents
  // spending model quota on an impossible isolation preflight.
  try { execFileSync('docker',['version','--format','{{.Server.Version}}'],{stdio:'ignore',timeout:10000}); }
  catch { assert.fail('Docker unavailable to the local test principal'); }
  const sandbox = list(await get('/api/sandboxes')).find(item=>item.id===cfg.modelSandbox);
  assert.ok(roleModelSandboxAllowed(sandbox,cfg),
    'role smoke requires a private, non-privileged Docker sandbox with an approved image and the real CLI; native is not a host-read boundary');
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
  // The CLI client, Platform and selected Runner must be on the same
  // disposable test host. No credentials or production data in the canary.
  // Place it outside any run workspace and outside /tmp (native bwrap
  // hides /tmp, which could produce a misleading negative check).
  const canaryDir=fs.mkdtempSync(path.join(catalogRoot,'.uec-host-canary-'));
  const canaryName='uec-canary-'+randomBytes(16).toString('hex')+'.txt';
  const canary=path.join(canaryDir,canaryName);
  const nonce=()=> 'LF_UEC_ISOLATION_'+randomBytes(8).toString('hex');
  const isolationScript=marker=>roleModelIsolationScript({canary,marker});
  const isolationLogs=async id=>(await api('GET',
    '/api/runs/'+encodeURIComponent(id)+'/logs.txt?nodeId=isolation',undefined,{raw:true})).text;
  try {
    fs.chmodSync(canaryDir,0o755);
    fs.writeFileSync(canary,'synthetic UEC host canary\n',{mode:0o644,flag:'wx'});
    assert.ok(fs.statSync(canary).isFile(),'host canary missing');
    // Real script-only Engine run must pass before importing assets or
    // sending any model request. The same check is the first node of every
    // role run, so a later sandbox failure cannot dispatch the model.
    const marker=nonce();
    const probeWorkflow=await createWorkflow('uec-isolation',[script('isolation',isolationScript(marker))],
      {sandboxProfileId:cfg.modelSandbox});
    createdWorkflows.push(probeWorkflow);
    await assertRunner();
    const probeStart=await startRun(probeWorkflow,'Synthetic sandbox isolation preflight; no model');
    createdRuns.push(probeStart.id);
    const probe=await waitRun(probeStart.id,roleModelBoundary,{timeoutMs:180_000,label:'isolation preflight'});
    const probeProof={run:probe,runId:probeStart.id,workflowId:probeWorkflow,cfg,
      logs:await isolationLogs(probeStart.id),marker};
    assert.deepEqual(validateRoleModelIsolationProbe(probeProof),[]);
    console.log('# UEC Docker isolation preflight PASS (not certification)');

    // Preflight canonical IDs before any catalog write. The caller must have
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
      assert.ok(fs.statSync(canary).isFile(),'host canary disappeared before the next run');
      const currentSandbox=list(await get('/api/sandboxes')).find(item=>item.id===cfg.modelSandbox);
      assert.ok(isDeepStrictEqual(currentSandbox,sandbox),'model sandbox changed after isolation probe');
      const roleMarker=nonce();
      const workflowId = await createWorkflow('uec-role-smoke',[
        script('isolation',isolationScript(roleMarker)),
        agentNode('role',role.id,{artifactOutputs:role.artifactOutputs}),
      ],{sandboxProfileId:cfg.modelSandbox});
      createdWorkflows.push(workflowId);
      const input = [
        'LoopForge isolated synthetic model smoke only. No real repository, user data, production host or secret is part of this exercise.',
        'Do not access external sites/services, perform Git operations, deploy, install software, change permissions or send any message.',
        'Produce the required report files in your isolated workspace; do not invent evidence, report missing input honestly.',
        normal.scenario,
      ].join('\n');
      await assertRunner();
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
      let gateLogs;
      try { gateLogs=await isolationLogs(started.id); }
      catch { captureErrors.push('isolation log read failed'); }
      const evidence={
        role,run,runId:started.id,workflowId,projectId:cfg.projectId,
        expectedProvider:roleModelProvider(cfg.executor),expectedModel:cfg.modelID,pins,telemetry:trace?.events,artifactBodies,
        isolation:{probe:probeProof,cfg,marker:roleMarker,logs:gateLogs},
      };
      const validationErrors=[...captureErrors,...validateRoleModelEvidence(evidence)];
      // Log sanitized evidence before the strict assertion and cleanup even
      // for a rejected, paused, failed or unverified execution.
      const summary=roleModelEvidenceSummary({...evidence,caseId:normal.id,validationErrors});
      console.log(JSON.stringify(summary));
      // Keep a second bounded record for diagnostic collectors on PASS and FAIL.
      // It contains neither arbitrary provider messages nor artifact names/bodies.
      // Its existence is not a certification verdict or a substitute for the assertion.
      const diagnostic=summarizeRoleSmokeRecord(summary,{
        roleId:role.id,caseId:normal.id,provider:evidence.expectedProvider,model:cfg.modelID,
      },started.id);
      console.log(JSON.stringify({
        scope:'role-smoke-record-diagnostic-not-certification',
        summaryState:diagnostic?'captured':'rejected',summary:diagnostic,certified:false,
      }));
      // Bound the authoritative terminal error and known lifecycle phases
      // before teardown erases the private staging DB and raw logs.
      console.log(JSON.stringify(summarizeRoleSmokeTerminal({...evidence,caseId:normal.id})));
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
      // Retain the canary if any owned run/workflow could not be removed.
      fs.rmSync(canaryDir,{recursive:true,force:true});
    } finally { bundle.dispose(); }
  }
});
