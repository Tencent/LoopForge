// Deliberately test private draft staging, never certification or production seed.
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const catalogRoot = fileURLToPath(new URL('../../catalog/universal-engineering-v1/', import.meta.url));
const readJSON = file => JSON.parse(fs.readFileSync(file, 'utf8'));
const assetID = /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/;

export function draftTargetAllowed(cfg, env = process.env) {
  const url = new URL(cfg.base);
  const isolatedCI = env.CI === 'true' && env.GITHUB_ACTIONS === 'true';
  return url.protocol === 'http:' &&
    ['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname) &&
    cfg.projectId === 'e2e-auto' &&
    (isolatedCI || env.AGENTFLOW_E2E_UEC_DRAFT === '1');
}

export function exportDraftCatalog(cfg) {
  const parent = fs.mkdtempSync(path.join(os.tmpdir(), 'lf-e2e-uec-'));
  const directory = path.join(parent, 'bundle');
  const dispose = () => fs.rmSync(parent, {recursive:true, force:true});
  try {
    execFileSync('python3', [path.join(catalogRoot, 'export.py'), directory,
      '--project-id', cfg.projectId, '--sandbox-id', cfg.sandbox], {stdio:'pipe'});
    return {...verifyDraftCatalog(directory, cfg), dispose};
  } catch (error) {
    dispose();
    throw error;
  }
}

export function verifyDraftCatalog(directory, cfg) {
  const plan = readJSON(path.join(directory, 'install-plan.json'));
  assert.equal(plan.format, 'loopforge-sdlc-install-plan');
  assert.equal(plan.schemaVersion, 1);
  assert.equal(plan.status, 'draft');
  assert.equal(plan.certified, false);
  assert.equal(plan.projectId, cfg.projectId);
  assert.equal(plan.sandboxProfileId, cfg.sandbox);
  assert.deepEqual(plan.steps.map(s => s.kind), ['capabilities','roles','sops','pipelines']);
  const [cap, roleStep, sopStep, pipelineStep] = plan.steps;
  assert.equal(cap.file, 'capability-pack.zip');
  assert.equal(roleStep.file, 'role-pack.json');
  assert.equal(sopStep.directory, 'workflows/sops');
  assert.equal(pipelineStep.directory, 'workflows/pipelines');
  for (const step of plan.steps) {
    assert.ok(step.ids.every(id => assetID.test(id)), 'unsafe asset ID in export');
    assert.equal(new Set(step.ids).size, step.ids.length, 'duplicate exported ID');
  }
  const expectedFiles=['capability-pack.zip','role-pack.json','integration-plan.json',
    ...[sopStep,pipelineStep].flatMap(step => step.ids.map(id => step.directory+'/'+id+'.json'))];
  assert.deepEqual(Object.keys(plan.sha256).sort(), expectedFiles.sort(), 'incomplete checksum manifest');
  for (const [rel, digest] of Object.entries(plan.sha256)) {
    const full = path.join(directory, rel);
    assert.ok(fs.lstatSync(full).isFile() && !fs.lstatSync(full).isSymbolicLink(), 'unsafe export file');
    assert.equal(crypto.createHash('sha256').update(fs.readFileSync(full)).digest('hex'), digest,
      'checksum mismatch: '+rel);
  }

  const roles=readJSON(path.join(directory, roleStep.file)).roles;
  assert.deepEqual(roles.map(r=>r.id),roleStep.ids);
  const capability=readJSON(path.join(catalogRoot,'capability','manifest.json'));
  const {rules, skills}=capability;
  assert.deepEqual([...rules,...skills].map(r=>r.id),cap.ids);
  const workflows=step=>step.ids.map(id=>readJSON(path.join(directory,step.directory,id+'.json')));
  const sops=workflows(sopStep), pipelines=workflows(pipelineStep);
  assert.deepEqual([roles.length,sops.length,pipelines.length,rules.length,skills.length],[32,24,8,24,18]);
  assert.equal(new Set([...roles,...sops,...pipelines].map(r=>r.id)).size,64);
  const installedRoles = new Set(roles.map(r=>r.id));
  const currentWorkflows = new Set();
  for (const role of roles) {
    assert.ok(!role.shared && !role.projectId && !role.platformMcp && !role.knowledgeBase &&
      !(role.mcpServers||[]).length && !(role.hooks||[]).length && !role.executorId && !role.model,
      'unsafe role staging contract: '+role.id);
  }
  for (const w of [...sops,...pipelines]) {
    assert.equal(w.status,'draft');
    assert.equal(w.revision,0);
    assert.equal(w.projectId,cfg.projectId);
    assert.equal(w.sandboxProfileId,cfg.sandbox);
    assert.ok(!w.shared && !w.generic && !w.publishedRevision, 'unsafe draft workflow '+w.id);
    for (const n of w.nodes) {
      if (n.type==='agent') assert.ok(installedRoles.has(n.agentId),'missing role '+n.agentId);
      if (n.type==='sop') assert.ok(currentWorkflows.has(n.sopWorkflowId),'unresolved child '+n.sopWorkflowId);
    }
    currentWorkflows.add(w.id);
  }
  assert.deepEqual(sops.map(w=>w.id),sopStep.ids);
  assert.deepEqual(pipelines.map(w=>w.id),pipelineStep.ids);
  return {directory,plan,roles,rules,skills,sops,pipelines};
}
