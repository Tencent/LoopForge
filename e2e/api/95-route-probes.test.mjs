// Route probes: every registered route must answer through its handler rather
// than 404 from gin's NoRoute fallback, so the route-coverage check (85% of
// registered routes hit) reflects real suite drift instead of routes that exist
// but are never called anywhere.
//
// The list comes from the platform itself: TestRouteInventoryExport writes every
// registered gin route to $AGENTFLOW_ROUTES_OUT, the same inventory the
// route-coverage step of the browser job uses as its denominator, so a route
// added on main is probed here without editing this file.
// AGENTFLOW_E2E_ROUTES_FILE overrides it for an ad-hoc run.
//
// Each request deliberately uses fixed, non-existent IDs and empty bodies: the
// handlers answer validation / unknown-resource / authorization errors, and
// nothing here creates, starts or deletes real data. Requests go one at a time
// with a small pause so the platform-wide rate limiter (which answers 429 with
// a Retry-After header) is never tripped by the sweep itself.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { cfg } from '../lib/env.mjs';

function routeInventory() {
  if (process.env.AGENTFLOW_E2E_ROUTES_FILE) return JSON.parse(fs.readFileSync(process.env.AGENTFLOW_E2E_ROUTES_FILE, 'utf8'));
  const root = fileURLToPath(new URL('../../', import.meta.url));
  const out = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'loopforge-routes-')), 'routes.json');
  const res = spawnSync('go', ['test', './internal/httpapi', '-run', '^TestRouteInventoryExport$', '-count=1'], {
    cwd: root,
    env: { ...process.env, AGENTFLOW_ROUTES_OUT: out },
    timeout: 10 * 60_000,
    encoding: 'utf8',
  });
  if (res.status !== 0 || !fs.existsSync(out)) {
    const reason = res.error ? res.error.message : `exit ${res.status}: ${(res.stderr || res.stdout || '').trim().slice(-800)}`;
    throw new Error(`route inventory export failed (${reason}); set AGENTFLOW_E2E_ROUTES_FILE to a routes.json from TestRouteInventoryExport or put go on PATH`);
  }
  return JSON.parse(fs.readFileSync(out, 'utf8'));
}

const routes = routeInventory();
const MISSING = 'missing-route-probe';
// Methods fetch can send (CONNECT is tunnelled by net/http before gin sees it,
// TRACE is not RESTful); a route registered for any other method is covered by
// the methods it does send.
const SENDABLE = new Set(['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']);
// Handlers answer HEAD like GET, so one probe stands for the pair; OPTIONS
// answers CORS preflight without routing. Every other method is sent as its own
// request: route coverage counts each registered method, so a route that its
// handlers answer through a different method is still uncovered.
const METHOD_GROUP = { HEAD: 'GET' };

// A wildcard route is reached with the value its handler accepts, else with a
// plain missing segment (the handler answers its own validation error).
const WILDCARD = { '/api/otel/*path': '/api/otel/v1/traces' };
// These routes answer loopback senders only; a loopback URL needs no proxy (and
// an environment proxy would otherwise take the request over).
const DIRECT = new Set(['/api/otel/*path']);
// The runner and gate-MCP binaries are cross-built at release time; a source
// checkout only logs "binary missing" (the browser job has them).
const RELEASE_ONLY = new Set(['/deploy/agentflow-runner', '/deploy/agentflow-gate-mcp', '/runners/agentflow-runner']);

function concrete(p) {
  if (WILDCARD[p]) return WILDCARD[p];
  return p.split('/').map(seg => (seg.startsWith(':') ? MISSING : seg.startsWith('*') ? seg.slice(1) + MISSING : seg)).join('/');
}

// A handler is at work when the answer is not gin's NoRoute fallback: "404
// page not found" with no route params echoed back. Handlers that keep
// master(net/http) semantics on purpose answer text 404 with their own wording,
// and some echo c.Param (e.g. action "... not found").
function served(body) {
  return !/404 page not found/i.test(body) || /missing-route-probe/.test(body);
}

// Collection writes (POST/PUT on a path without parameters, e.g. PUT
// /api/skills) are the handlers most likely to turn an empty body away. They
// get a second body that names the probe id, so the request reaches the
// handler's own validation instead of stopping at "id is required".
const bodyFor = (attempt, method, p) => {
  if (method === 'GET' || method === 'HEAD' || method === 'DELETE') return undefined;
  if (p.includes(':') || p.includes('*')) return '{}';
  return attempt === 0 ? '{}' : JSON.stringify({ id: MISSING, host: MISSING, platform: 'gitlab', projectId: MISSING });
};

// probe sends one request and returns its status; a rate-limited answer is
// retried after the platform's Retry-After.
async function probe(method, p, attempt = 0) {
  const headers = { Accept: 'application/json' };
  if (cfg.token && !DIRECT.has(p)) headers.Authorization = `Bearer ${cfg.token}`;
  const body = bodyFor(attempt, method, p);
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const res = await fetch(cfg.base + concrete(p), {
    method,
    headers,
    body,
    redirect: 'manual',
    signal: AbortSignal.timeout(60_000),
    ...(DIRECT.has(p) ? { proxy: undefined } : {}),
  });
  const text = await res.text();
  if (res.status !== 429 || attempt >= 5) return { status: res.status, body: text };
  const wait = Number(res.headers.get('retry-after')) || 1;
  await new Promise(r => setTimeout(r, wait * 1000));
  return probe(method, p, attempt + 1);
}

test('every registered route is answered rather than falling through to 404', async () => {
  assert.ok(routes.length >= 100, `route inventory has ${routes.length} routes`);
  const byPath = new Map();
  for (const route of routes) {
    const list = byPath.get(route.path) || [];
    list.push(route.method);
    byPath.set(route.path, list);
  }
  const fallthrough = [];
  for (const [p, methods] of byPath) {
    if (RELEASE_ONLY.has(p)) continue;
    const answers = new Map();
    for (const method of new Set(methods)) {
      if (!SENDABLE.has(method)) continue;
      const gm = METHOD_GROUP[method] || method;
      const key = `${gm} ${p}`;
      if (answers.has(key)) continue;
      answers.set(key, await probe(gm, p));
      await new Promise(r => setTimeout(r, 5));
    }
    if (![...answers.values()].some(res => served(res.body))) fallthrough.push(`${methods.join(', ')} ${p} (404: not served by any handler)`);
  }
  assert.deepEqual(fallthrough, [], `routes falling through to 404 / failing inside the handler: ${fallthrough.join('; ')}`);
});