import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {roleModelTargetAllowed, validateRoleModelEvidence} from '../lib/uec-role-model.mjs';

const env = {
  AGENTFLOW_E2E_UEC_DRAFT: '1',
  AGENTFLOW_E2E_UEC_ROLE_MODEL: '1',
  AGENTFLOW_E2E_BASE: 'http://127.0.0.1:18090',
  AGENTFLOW_E2E_PROJECT: 'e2e-auto',
};
const cfg = {base: env.AGENTFLOW_E2E_BASE, projectId: 'e2e-auto', executor: 'codex', model: true};
const hash = value => createHash('sha256').update(value).digest('hex');

test('paid role model smoke requires an explicit local disposable target and real provider', () => {
  assert.equal(roleModelTargetAllowed(cfg, env), true);
  for (const override of [
    {base:'https://production.example.com'}, {base:'http://127.0.0.1:18090/path'},
    {projectId:'other'}, {executor:'mock'}, {model:false},
  ]) assert.equal(roleModelTargetAllowed({...cfg,...override}, env), false);
  for (const key of Object.keys(env))
    assert.equal(roleModelTargetAllowed(cfg, {...env,[key]:''}), false, key);
});

const role={id:'lf-role-fixture',prompt:'Synthetic prompt',artifactOutputs:[{name:'report',path:'report.md',mediaType:'text/markdown',required:true}]};
const runId='run-fixture';
const workflowId='workflow-fixture';
const body='Synthetic artifact for unit test only.\n';
function fixture() {
  return {
    role,runId,workflowId,projectId:cfg.projectId,expectedProvider:'codex',
    run:{id:runId,workflowId,status:'succeeded',executionContext:{projectId:cfg.projectId},
      workflowSnapshot:{nodes:[{id:'role',type:'agent',agentId:role.id,artifactOutputs:role.artifactOutputs}]},
      nodes:{role:{status:'succeeded',attempt:1,provider:'codex',model:'model-fixture',usage:{totalTokens:5}}},
      artifacts:[{id:'artifact-id',runId,nodeId:'role',attempt:1,name:'report',path:'report.md',mediaType:'text/markdown',size:Buffer.byteLength(body),sha256:hash(body)}]},
    pins:[{runId,assetKind:'agent',assetId:role.id,hash:hash(role.prompt).slice(0,16)}],
    artifactBodies:{'artifact-id':body},
    telemetry:[{runId,nodeId:'role',category:'lifecycle',name:'agent.completed',phase:'finish',provider:'codex',context:{attempt:1}}],
  };
}
function detects(data,field) {
  assert.ok(validateRoleModelEvidence(data).some(error=>error.includes(field)), field);
}

test('checks model completion, actual role pin and artifact digest without granting certification', () => {
  assert.deepEqual(validateRoleModelEvidence(fixture()), []);
});

test('rejects a failed, mocked, wrong-project or unrelated model node', () => {
  let data=fixture();
  data.run.status='failed';
  detects(data,'run status');
  data=fixture();
  data.run.executionContext.projectId='foreign';
  detects(data,'project');
  data=fixture();
  data.run.nodes.role.status='skipped';
  detects(data,'node status');
  data=fixture();
  data.run.nodes.role.provider='mock';
  detects(data,'provider');
  data=fixture();
  data.run.workflowSnapshot.nodes=[{id:'role',type:'agent',agentId:'wrong'}];
  detects(data,'role identity');
});

test('rejects uncaptured prompt pin, missing model completion and stale/tampered artifacts', () => {
  let data=fixture();
  data.pins[0].hash='not-current';
  detects(data,'role pin');
  data=fixture();
  data.telemetry=[];
  detects(data,'completion telemetry');
  data=fixture();
  data.run.artifacts[0].attempt=2;
  detects(data,'required artifact');
  data=fixture();
  data.run.artifacts[0].runId='foreign';
  detects(data,'required artifact');
  data=fixture();
  data.telemetry[0].context.attempt=2;
  detects(data,'completion telemetry');
  data=fixture();
  data.telemetry[0].level='warn';
  detects(data,'completion telemetry');
  data=fixture();
  data.artifactBodies['artifact-id']='tampered';
  detects(data,'digest');
});

test('usage may be unavailable, but a genuine provider/model and completion telemetry remain required', () => {
  const data=fixture();
  delete data.run.nodes.role.usage;
  assert.deepEqual(validateRoleModelEvidence(data), []);
  data.run.nodes.role.model='';
  detects(data,'model');
});
