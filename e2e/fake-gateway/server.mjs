#!/usr/bin/env node
// Fake model gateway for e2e tests. Zero dependencies (Node 20+ stdlib only).
//
// It answers the requests LoopForge sends to a personal Base URL when it lists
// models (internal/httpapi/assistant_engines.go discoverAssistantEngineModels,
// used by GET /api/executor-models, the assistant model list and
// POST /api/users/:id/cli-models/probe):
//   OpenAI style  (Codex, OpenAI-protocol agent CLIs): GET {baseUrl}/models,
//                 Authorization: Bearer <key>. A Base URL normally ends in /v1,
//                 so the request is GET /v1/models.
//   Anthropic style (Claude Code, Messages-protocol CLIs): GET {baseUrl}/v1/models,
//                 anthropic-version: 2023-06-01, first Authorization: Bearer
//                 <key>; on 401/403 the platform retries with x-api-key: <key>.
// The platform reads {"data":[{"id", "display_name"|"name",
// "reasoningEfforts"|"supported_reasoning_efforts"}]} and treats 401/403 as a
// rejected key, any other non-200 as an error, and gives up after 4 s
// (discovery) or 10 s (probe).
//
// See README.md for options. Use as a CLI or import startFakeGateway().
import http from 'node:http';
import { pathToFileURL } from 'node:url';

const DEFAULT_MODELS = 'fake-model-a=Fake Model A,fake-model-b=Fake Model B';

// parseModels turns "id[=Display Name],..." into [{id, name}].
export function parseModels(spec) {
  if (Array.isArray(spec)) return spec.map(m => (typeof m === 'string' ? { id: m, name: '' } : m));
  return String(spec ?? '').split(',').map(s => s.trim()).filter(Boolean).map(item => {
    const at = item.indexOf('=');
    return at < 0 ? { id: item, name: '' } : { id: item.slice(0, at).trim(), name: item.slice(at + 1).trim() };
  });
}

// normalize reads only the options object: a library caller (an e2e case)
// must not be changed by FAKE_GATEWAY_* in its environment. The CLI entry
// below maps the environment and flags onto these options.
function normalize(options = {}) {
  const pick = (key, fallback) => options[key] ?? fallback;
  const auth = String(pick('auth', 'any'));
  if (!['any', 'bearer', 'x-api-key'].includes(auth)) throw new Error(`auth must be any, bearer or x-api-key, not ${auth}`);
  const status = Number(pick('status', 200));
  if (!Number.isInteger(status) || status < 100 || status > 599) throw new Error(`invalid status ${status}`);
  return {
    host: String(pick('host', '127.0.0.1')),
    port: Number(pick('port', 0)),
    models: parseModels(pick('models', DEFAULT_MODELS)),
    key: String(pick('key', '')),
    auth,
    status,
    delayMs: Number(pick('delayMs', 0)),
  };
}

// Options from FAKE_GATEWAY_* (CLI only; flags override them).
export function envOptions(env = process.env) {
  const names = { host: 'FAKE_GATEWAY_HOST', port: 'FAKE_GATEWAY_PORT', models: 'FAKE_GATEWAY_MODELS', key: 'FAKE_GATEWAY_KEY', auth: 'FAKE_GATEWAY_AUTH', status: 'FAKE_GATEWAY_STATUS', delayMs: 'FAKE_GATEWAY_DELAY_MS' };
  return Object.fromEntries(Object.entries(names).filter(([, name]) => env[name] !== undefined).map(([key, name]) => [key, env[name]]));
}

// Which credential the request carries, and through which header.
function credential(req) {
  const bearer = /^Bearer\s+(.+)$/i.exec(req.headers.authorization || '');
  if (bearer) return { scheme: 'bearer', key: bearer[1].trim() };
  if (req.headers['x-api-key']) return { scheme: 'x-api-key', key: String(req.headers['x-api-key']).trim() };
  return { scheme: '', key: '' };
}

function errorBody(anthropic, status, message) {
  const type = status === 401 ? 'authentication_error' : status === 403 ? 'permission_error' : 'api_error';
  return anthropic
    ? { type: 'error', error: { type, message } }
    : { error: { message, type: status === 401 ? 'invalid_request_error' : type, code: status === 401 ? 'invalid_api_key' : null } };
}

function modelsBody(anthropic, models) {
  const created = 1767225600; // 2026-01-01T00:00:00Z, fixed so responses are stable.
  const data = models.map(m => {
    const item = anthropic
      ? { type: 'model', id: m.id, display_name: m.name || m.id, created_at: new Date(created * 1000).toISOString() }
      : { id: m.id, object: 'model', created, owned_by: 'fake-gateway', ...(m.name ? { name: m.name } : {}) };
    if (m.efforts) item.supported_reasoning_efforts = m.efforts;
    return item;
  });
  return anthropic
    ? { data, has_more: false, first_id: data[0]?.id ?? null, last_id: data.at(-1)?.id ?? null }
    : { object: 'list', data };
}

// startFakeGateway listens and resolves to a handle; see README.md for the
// options. It never reads the environment.
export async function startFakeGateway(options = {}) {
  const cfg = normalize(options);
  const requests = [];
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://fake');
    const send = (status, body) => {
      if (res.destroyed) return;
      res.writeHead(status, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(body));
    };
    if (url.pathname === '/_fake/health') return send(200, { ok: true });
    if (url.pathname === '/_fake/requests') return send(200, requests);
    const anthropic = Boolean(req.headers['anthropic-version']);
    const { scheme, key } = credential(req);
    // The key itself is never recorded, only whether it matched.
    const entry = { method: req.method, path: url.pathname, scheme, anthropicVersion: req.headers['anthropic-version'] || '', keyMatched: false, status: 0 };
    requests.push(entry);
    const answer = (status, body) => { entry.status = status; send(status, body); };
    const respond = () => {
      if (req.method !== 'GET' || !/^(\/v1)?\/models\/?$/.test(url.pathname)) {
        return answer(404, errorBody(anthropic, 404, `fake gateway serves only GET /models and /v1/models, not ${req.method} ${url.pathname}`));
      }
      entry.keyMatched = Boolean(key) && (!cfg.key || key === cfg.key);
      if (!entry.keyMatched || (cfg.auth !== 'any' && scheme !== cfg.auth)) {
        return answer(401, errorBody(anthropic, 401, 'invalid api key'));
      }
      if (cfg.status !== 200) return answer(cfg.status, errorBody(anthropic, cfg.status, `fake gateway configured to answer HTTP ${cfg.status}`));
      answer(200, modelsBody(anthropic, cfg.models));
    };
    if (cfg.delayMs > 0) {
      const timer = setTimeout(respond, cfg.delayMs);
      req.on('close', () => clearTimeout(timer));
    } else respond();
  });
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(cfg.port, cfg.host, resolve);
  });
  const { port } = server.address();
  const host = cfg.host.includes(':') ? `[${cfg.host}]` : cfg.host;
  return {
    port,
    url: `http://${host === '0.0.0.0' ? '127.0.0.1' : host}:${port}`,
    requests,
    close: () => new Promise(resolve => { server.closeAllConnections?.(); server.close(() => resolve()); }),
  };
}

function parseArgs(argv) {
  const names = { '--host': 'host', '--port': 'port', '--models': 'models', '--key': 'key', '--auth': 'auth', '--status': 'status', '--delay-ms': 'delayMs' };
  const out = {};
  for (let i = 0; i < argv.length; i++) {
    const [flag, inline] = argv[i].split(/=(.*)/s, 2);
    if (flag === '-h' || flag === '--help') {
      console.log('usage: node server.mjs [--host 127.0.0.1] [--port 0] [--models id=Name,...] [--key K] [--auth any|bearer|x-api-key] [--status 200] [--delay-ms 0]');
      process.exit(0);
    }
    if (!names[flag]) throw new Error(`unknown option ${flag}`);
    out[names[flag]] = inline ?? argv[++i];
  }
  return out;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const gateway = await startFakeGateway({ ...envOptions(), ...parseArgs(process.argv.slice(2)) });
  // One machine-readable line so scripts can read the address.
  console.log(`fake-gateway listening ${gateway.url}`);
  const stop = () => gateway.close().then(() => process.exit(0));
  process.on('SIGINT', stop);
  process.on('SIGTERM', stop);
}
