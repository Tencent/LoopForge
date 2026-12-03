// Opt-in, disposable real-model smoke: verify engine evidence without granting
// certification. Unit-test fixtures are not a source of behavioral evidence.
import {createHash} from 'node:crypto';
import {posix as path} from 'node:path';
import {isDeepStrictEqual} from 'node:util';
import {draftTargetAllowed} from './uec-draft.mjs';

const providers = new Map([
  ['codebuddy','codebuddy'], ['codex','codex'], ['claude','claude-code'],
  ['opencode','opencode'], ['cursor','cursor'], ['agy','agy'], ['kimi','kimi'],
  ['pi','pi'], ['dsh','dsh'], ['zcode','zcode'],
]);
export const roleModelProvider = executor => providers.get(executor);
const validModelID = value => typeof value === 'string' &&
  /^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,255}$/.test(value) &&
  !/^(default|mock|auto|unknown|none|null)$/i.test(value);
// runners.go prefixes randomID(), whose RawURLEncoding permits '-' and '_'.
const validRunnerID = value => typeof value==='string' && /^runner-[A-Za-z0-9_-]+$/.test(value);

export function roleModelTargetAllowed(cfg, env = process.env) {
  if (env.AGENTFLOW_E2E_UEC_ROLE_MODEL !== '1' ||
      env.AGENTFLOW_E2E_UEC_DRAFT !== '1' ||
      env.AGENTFLOW_E2E_PROJECT !== 'e2e-auto' ||
      !env.AGENTFLOW_E2E_BASE ||
      cfg.model !== true || cfg.keep || env.AGENTFLOW_E2E_ALLOW_PROD === '1' ||
      !roleModelProvider(cfg.executor) || cfg.executor !== env.AGENTFLOW_E2E_EXECUTOR ||
      !validRunnerID(cfg.runnerID) || cfg.runnerID!==env.AGENTFLOW_E2E_UEC_RUNNER_ID ||
      !validModelID(cfg.modelID) ||
      cfg.modelID !== env.AGENTFLOW_E2E_MODEL_ID) return false;
  try {
    const url = new URL(cfg.base);
    return draftTargetAllowed(cfg, env) &&
      url.pathname === '/' && !url.username && !url.password && !url.search && !url.hash &&
      new URL(env.AGENTFLOW_E2E_BASE).href === url.href;
  } catch { return false; }
}

// Native bwrap/seatbelt protects writes, not host confidentiality. A private
// project alone is not an isolation boundary. Never dispatch paid smoke on it.
export function roleModelSandboxAllowed(sandbox, cfg) {
  return !!sandbox && typeof cfg.modelSandbox==='string' && !!cfg.modelSandbox &&
    sandbox.id===cfg.modelSandbox && sandbox.projectId===cfg.projectId &&
    sandbox.driver==='docker' && (sandbox.privileged===false || sandbox.privileged===undefined) &&
    (sandbox.shared===false || sandbox.shared===undefined);
}

// Only an explicitly pinned project Runner on the disposable test host is
// eligible. Auto/platform/cloud-pool routing can move a run to another host.
export function roleModelRunnerAllowed(defaults,cfg) {
  return validRunnerID(cfg.runnerID) &&
    defaults?.runnerId===cfg.runnerID && defaults.projectRunnerId===cfg.runnerID &&
    (defaults.projectRunnerMode ?? '')==='' && defaults.online===true &&
    defaults.cloudPool?.configured===false && defaults.runner?.id===cfg.runnerID &&
    defaults.runner?.ownerUserId===900001 && defaults.runner?.status==='online';
}

// Shared with the Docker E2E suite. Accept only a synthetic canary and nonce.
export function roleModelIsolationScript({canary,marker}) {
  if (typeof canary!=='string' || !path.isAbsolute(canary) || path.normalize(canary)!==canary ||
      /[\r\n\x00]/.test(canary) || canary.startsWith('/tmp/') ||
      !/^uec-canary-[0-9a-f]{32}\.txt$/.test(path.basename(canary)) ||
      typeof marker!=='string' || !/^LF_UEC_ISOLATION_[0-9a-f]{16}$/.test(marker))
    throw new Error('invalid synthetic isolation canary or marker');
  const canaryName=path.basename(canary);
  const shellQuote=value=>"'"+value.replaceAll("'",String.fromCharCode(39,34,39,34,39))+"'";
  return [
    'set -eu',
    'test -f /.dockerenv',
    'test ! -e '+shellQuote(canary),
    'test ! -L '+shellQuote(canary),
    'test ! -e /var/run/docker.sock',
    'test ! -L /var/run/docker.sock',
    'test ! -e /run/docker.sock',
    'test ! -L /run/docker.sock',
    'for socket in /run/user/*/docker.sock; do test ! -e "$socket"; test ! -L "$socket"; done',
    'test -z "${DOCKER_HOST:-}"',
    'found=$(find /workspace -name '+shellQuote(canaryName)+' -print -quit)',
    'test -z "$found"',
    `test "$(awk '/^CapEff:/{print $2}' /proc/self/status)" = 0000000000000000`,
    `test "$(awk '/^NoNewPrivs:/{print $2}' /proc/self/status)" = 1`,
    'printf "%s\\n" '+shellQuote(marker),
  ].join('\n');
}

const sandboxSnapshot = run => run?.workflowSnapshot?.sandboxSnapshot;
function executionIdentity(run, cfg) {
  const ctx=run?.executionContext;
  if (ctx?.projectId!==cfg.projectId || ctx.executionPool) return null;
  if (ctx.executionMode==='runner' && validRunnerID(cfg.runnerID) && ctx.executionRunnerId===cfg.runnerID)
    return ['runner',ctx.executionRunnerId];
  return null;
}

// Compare the immutable recipe and profile, not the per-node provider
// requirements (which legitimately differ between scripts and model nodes).
export function roleModelIsolationMatches(probe, run, cfg) {
  const a=sandboxSnapshot(probe), b=sandboxSnapshot(run);
  const identity=executionIdentity(probe,cfg);
  return !!identity && isDeepStrictEqual(identity,executionIdentity(run,cfg)) &&
    roleModelSandboxAllowed(a?.profile,cfg) && roleModelSandboxAllowed(b?.profile,cfg) &&
    isDeepStrictEqual(a.profile,b.profile) && typeof a.dockerfile?.content==='string' && !!a.dockerfile.content.trim() &&
    isDeepStrictEqual(a.dockerfile,b.dockerfile);
}

// A script result and nonce-bearing output from the real Engine must agree.
export function validateRoleModelIsolationProbe({run,runId,workflowId,cfg,logs,marker}) {
  const errors=[];
  if (run?.id!==runId || run?.workflowId!==workflowId) errors.push('isolation probe identity mismatch');
  if (run?.status!=='succeeded' || run?.nodes?.isolation?.status!=='succeeded' ||
      run?.nodes?.isolation?.attempt!==1) errors.push('isolation script did not succeed');
  const nodes=run?.workflowSnapshot?.nodes;
  if (!Array.isArray(nodes) || nodes.length!==1 || nodes[0]?.id!=='isolation' || nodes[0]?.type!=='script')
    errors.push('isolation probe is not the expected script-only workflow');
  if (!roleModelIsolationMatches(run,run,cfg)) errors.push('unverified Docker snapshot or execution machine');
  if (typeof marker!=='string' || !/^LF_UEC_ISOLATION_[0-9a-f]{16}$/.test(marker) ||
      typeof logs!=='string' || !logs.split(/\r?\n/).includes(marker))
    errors.push('missing exact isolation proof marker');
  return errors;
}

// Match the e2e/local.sh acceptance fixture and the authenticated token
// owner, not merely any administrator who has enabled local login.
export function roleModelProjectAllowed(project, localUser, tokenUser, projectId) {
  return projectId === 'e2e-auto' && project?.id === projectId &&
    localUser?.id === 900001 && localUser.loginName === 'e2e-local' &&
    localUser.isPlatformAdmin === true && !localUser.isGuest &&
    tokenUser?.id === localUser.id && tokenUser.loginName === localUser.loginName &&
    tokenUser.isPlatformAdmin === true && !tokenUser.isGuest &&
    project.ownerId === tokenUser.id && !project.restricted && !project.archivedAt &&
    Array.isArray(project.members ?? []) &&
    (project.members ?? []).every(member=>member?.userId === tokenUser.id);
}

// Any unknown or changed persisted row must be retained. This includes
// metadata/revisions and nested execution or permission contract fields.
export function roleModelCleanupMatches(current, snapshot, projectId) {
  return !!current && !!snapshot && projectId === 'e2e-auto' &&
    typeof current.id === 'string' && !!current.id &&
    current.projectId === projectId && !current.shared && !current.generic &&
    !current.global && !current.source && isDeepStrictEqual(current,snapshot);
}

const sha256 = value => createHash('sha256').update(value).digest('hex');
const text = value => typeof value === 'string' && value.trim().length > 0;

const terminalStatuses = new Set(['succeeded','failed','cancelled','rejected']);
const humanStatuses = new Set(['waiting','waiting_approval','paused']);
function humanBoundary(run) {
  return run?.pauseRequested === true || humanStatuses.has(run?.status) ||
    Object.values(run?.nodes ?? {}).some(node=>humanStatuses.has(node?.status) || node?.gateResult?.decision==='human');
}

// A boundary stops polling, not validation. Human decisions are never
// automatically approved and failed/paused runs remain failed smoke tests.
export function roleModelBoundary(run) {
  return terminalStatuses.has(run?.status) || humanBoundary(run);
}

const safeStatus = value => terminalStatuses.has(value) || humanStatuses.has(value) ||
  ['queued','pending','running','cancelling','skipped'].includes(value) ? value : 'unavailable';
const hexDigest = (value,length) => typeof value==='string' && value.length===length && /^[0-9a-f]+$/.test(value);

// Only bounded status, identifiers, digests and validator-generated errors.
// Never persist raw provider messages, gate reasons, artifacts or tool payloads.
export function roleModelEvidenceSummary({
  role, run, runId, workflowId, caseId, expectedModel, pins, telemetry, validationErrors,
}) {
  const node=run?.nodes?.role;
  const completion=(Array.isArray(telemetry)?telemetry:[]).filter(event=>
    event?.runId===runId && event.nodeId==='role' && event.category==='lifecycle' &&
    event.name==='agent.completed' && event.phase==='finish' && event.context?.attempt===node?.attempt);
  const pin=(Array.isArray(pins)?pins:[]).find(p=>
    p?.runId===runId && p.assetKind==='agent' && p.assetId===role.id && hexDigest(p.hash,16));
  return {
    scope:'role-model-smoke-not-certification',roleId:role.id,runId,workflowId,caseId,
    runStatus:safeStatus(run?.status),nodeStatus:safeStatus(node?.status),humanBoundary:humanBoundary(run),
    attempt:Number.isSafeInteger(node?.attempt) && node.attempt>0?node.attempt:'unavailable',
    provider:[...providers.values()].includes(node?.provider)?node.provider:'mismatch-or-unavailable',
    // Configured runtime metadata, not a provider-attested model identity.
    configuredModel:validModelID(expectedModel) && node?.model===expectedModel?node.model:'mismatch-or-unavailable',
    promptPin:pin?.hash ?? 'unavailable',
    usage:Number.isSafeInteger(node?.usage?.totalTokens) && node.usage.totalTokens>0?node.usage.totalTokens:'unavailable',
    artifactSha256:(Array.isArray(run?.artifacts)?run.artifacts:[]).filter(a=>
      a?.runId===runId && a.nodeId==='role' && a.attempt===node?.attempt &&
      role.artifactOutputs?.some(out=>out.name===a.name) && hexDigest(a.sha256,64)).map(a=>a.sha256),
    completionEvents:completion.length,
    completionWarnings:completion.filter(e=>e.level==='warn').length,
    completionErrors:completion.filter(e=>e.level==='error').length,
    validationErrors,
  };
}

export function validateRoleModelEvidence({
  role, run, runId, workflowId, projectId, expectedProvider, expectedModel,
  pins, artifactBodies, telemetry, isolation,
}) {
  const errors = [];
  const check = (ok, reason) => { if (!ok) errors.push(reason); };
  check(run?.id === runId && run?.workflowId === workflowId, 'run/workflow identity mismatch');
  check(run?.executionContext?.projectId === projectId, 'run project mismatch');
  check(run?.status === 'succeeded', 'run status not succeeded');
  check(!humanBoundary(run), 'human approval or pause boundary requires manual resolution; smoke stopped');
  const nodes = run?.workflowSnapshot?.nodes;
  let definition = null;
  check(!!isolation,'missing required isolation gate evidence');
  if (isolation) {
    const edges=run?.workflowSnapshot?.edges;
    const gate=Array.isArray(nodes) && nodes.length===2 && nodes.find(n=>n?.id==='isolation');
    definition=Array.isArray(nodes) && nodes.length===2 ? nodes.find(n=>n?.id==='role') : null;
    check(gate?.type==='script' && Array.isArray(edges) && edges.length===1 &&
      edges[0]?.source==='isolation' && edges[0]?.target==='role' && edges[0]?.when==='success' &&
      run?.nodes?.isolation?.status==='succeeded' && run?.nodes?.isolation?.attempt===1 &&
      /^LF_UEC_ISOLATION_[0-9a-f]{16}$/.test(isolation.marker ?? '') &&
      typeof isolation.logs==='string' && isolation.logs.split(/\r?\n/).includes(isolation.marker) &&
      !!isolation.probe && validateRoleModelIsolationProbe(isolation.probe).length===0 &&
      roleModelIsolationMatches(isolation.probe.run,run,isolation.cfg),
    'missing or failed isolation gate on the verified execution machine');
  }
  check(definition?.id === 'role' && definition?.type === 'agent' && definition?.agentId === role.id, 'role identity mismatch');
  check(isDeepStrictEqual(definition?.artifactOutputs, role.artifactOutputs), 'role artifact contract mismatch');
  const node = run?.nodes?.role;
  check(node?.status === 'succeeded', 'node status not succeeded');
  check(Number.isInteger(node?.attempt) && node.attempt > 0, 'invalid node attempt');
  check([...providers.values()].includes(expectedProvider) && node?.provider === expectedProvider, 'provider mismatch or not a real provider');
  check(roleModelProvider(role.executorId) === expectedProvider && definition?.executorId === role.executorId,
    'staged role/workflow provider mismatch');
  check(validModelID(expectedModel) && role.model === expectedModel && node?.model === expectedModel,
    'explicit staged model and runtime model identity mismatch');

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
