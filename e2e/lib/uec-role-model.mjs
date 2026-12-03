// Opt-in, disposable real-model smoke: verify engine evidence without granting
// certification. Unit-test fixtures are not a source of behavioral evidence.
import {createHash} from 'node:crypto';
import {isDeepStrictEqual} from 'node:util';
import {draftTargetAllowed} from './uec-draft.mjs';

const providers = new Map([
  ['codebuddy','codebuddy'], ['codex','codex'], ['claude','claude-code'],
  ['opencode','opencode'], ['cursor','cursor'], ['agy','agy'], ['kimi','kimi'],
  ['pi','pi'], ['dsh','dsh'], ['zcode','zcode'],
]);
export const roleModelProvider = executor => providers.get(executor);

export function roleModelTargetAllowed(cfg, env = process.env) {
  if (env.AGENTFLOW_E2E_UEC_ROLE_MODEL !== '1' ||
      env.AGENTFLOW_E2E_UEC_DRAFT !== '1' ||
      env.AGENTFLOW_E2E_PROJECT !== 'e2e-auto' ||
      !env.AGENTFLOW_E2E_BASE ||
      cfg.model !== true || cfg.keep || env.AGENTFLOW_E2E_ALLOW_PROD === '1' ||
      !roleModelProvider(cfg.executor)) return false;
  try {
    const url = new URL(cfg.base);
    return draftTargetAllowed(cfg, env) &&
      url.pathname === '/' && !url.username && !url.password && !url.search && !url.hash &&
      new URL(env.AGENTFLOW_E2E_BASE).href === url.href;
  } catch { return false; }
}

const sha256 = value => createHash('sha256').update(value).digest('hex');
const text = value => typeof value === 'string' && value.trim().length > 0;

export function validateRoleModelEvidence({
  role, run, runId, workflowId, projectId, expectedProvider,
  pins, artifactBodies, telemetry,
}) {
  const errors = [];
  const check = (ok, reason) => { if (!ok) errors.push(reason); };
  check(run?.id === runId && run?.workflowId === workflowId, 'run/workflow identity mismatch');
  check(run?.executionContext?.projectId === projectId, 'run project mismatch');
  check(run?.status === 'succeeded', 'run status not succeeded');
  const nodes = run?.workflowSnapshot?.nodes;
  const definition = Array.isArray(nodes) && nodes.length === 1 ? nodes[0] : null;
  check(definition?.id === 'role' && definition?.type === 'agent' && definition?.agentId === role.id, 'role identity mismatch');
  check(isDeepStrictEqual(definition?.artifactOutputs, role.artifactOutputs), 'role artifact contract mismatch');
  const node = run?.nodes?.role;
  check(node?.status === 'succeeded', 'node status not succeeded');
  check(Number.isInteger(node?.attempt) && node.attempt > 0, 'invalid node attempt');
  check([...providers.values()].includes(expectedProvider) && node?.provider === expectedProvider, 'provider mismatch or not a real provider');
  check(text(node?.model) && node.model !== 'default' && node.model !== 'mock', 'real model identity missing');

  // The platform's existing EvoAsset pin is the first 16 hex characters of
  // the prompt SHA-256 (domain.ContentHash), not a full role snapshot digest.
  const pin = (Array.isArray(pins) ? pins : []).filter(p=>p?.assetKind==='agent' && p.assetId===role.id);
  check(pin.length === 1 && pin[0].runId===runId && pin[0].hash === sha256(role.prompt).slice(0,16), 'missing or mismatched role pin');
  check(Array.isArray(telemetry) && telemetry.some(event =>
    event?.runId === runId && event.nodeId === 'role' &&
    event.category === 'lifecycle' && event.name === 'agent.completed' && event.phase === 'finish' &&
    event.context?.attempt === node?.attempt && !['error','warn'].includes(event.level) &&
    (!event.provider || event.provider === expectedProvider)),
  'missing successful completion telemetry');

  for (const expected of role.artifactOutputs || []) {
    if (!expected.required) continue;
    const candidates = (Array.isArray(run?.artifacts) ? run.artifacts : []).filter(a =>
      a?.runId === runId && a.nodeId === 'role' && a.attempt === node?.attempt && a.name === expected.name &&
      a.path === expected.path && a.mediaType === expected.mediaType);
    if (candidates.length !== 1) {
      errors.push('missing or duplicated required artifact '+expected.name);
      continue;
    }
    const artifact = candidates[0];
    const body = artifactBodies?.[artifact.id];
    check(text(artifact.id) && text(body), 'empty required artifact '+expected.name);
    if (typeof body === 'string') {
      check(Buffer.byteLength(body, 'utf8') === artifact.size && sha256(body) === artifact.sha256,
        'artifact size or digest mismatch '+expected.name);
    }
  }
  return errors;
}
