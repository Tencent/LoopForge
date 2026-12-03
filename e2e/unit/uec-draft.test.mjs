import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { draftTargetAllowed, exportDraftCatalog, verifyDraftCatalog } from '../lib/uec-draft.mjs';

test('UEC staging writes require opt-in disposable loopback or official CI loopback', () => {
  const local = {base:'http://127.0.0.1:18090', projectId:'e2e-auto'};
  assert.equal(draftTargetAllowed(local, {}), false);
  assert.equal(draftTargetAllowed(local, {AGENTFLOW_E2E_UEC_DRAFT:'1'}), true);
  assert.equal(draftTargetAllowed(local, {CI:'true', GITHUB_ACTIONS:'true'}), true);
  assert.equal(draftTargetAllowed({...local, base:'http://100.68.214.32:8090'}, {AGENTFLOW_E2E_UEC_DRAFT:'1'}), false);
  assert.equal(draftTargetAllowed({...local, projectId:'welcome'}, {CI:'true', GITHUB_ACTIONS:'true'}), false);
});

test('offline export verifies all 64 draft assets and rejects tampered bytes', () => {
  const bundle = exportDraftCatalog({projectId:'e2e-auto', sandbox:'e2e-native'});
  try {
    assert.equal(bundle.plan.status, 'draft');
    assert.equal(bundle.plan.certified, false);
    assert.equal(bundle.roles.length, 32);
    assert.equal(bundle.sops.length, 24);
    assert.equal(bundle.pipelines.length, 8);
    assert.equal(bundle.rules.length, 24);
    assert.equal(bundle.skills.length, 18);
    const roleFile = path.join(bundle.directory, 'role-pack.json');
    fs.appendFileSync(roleFile, ' ');
    assert.throws(() => verifyDraftCatalog(bundle.directory, {projectId:'e2e-auto', sandbox:'e2e-native'}), /checksum/i);
  } finally { bundle.dispose(); }
});
