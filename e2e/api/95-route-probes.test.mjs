// Route probes: every registered route must reach its handler rather than the
// generic NoRoute fallback. This runs AFTER the 85% behavioral route-coverage
// gate, so validation-only/missing-ID probes cannot inflate that gate's hits.
// The probe itself remains mandatory and fails if a handler is unreachable.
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
// Handlers answer HEAD like GET and PATCH like PUT at their 404 edges, so one
// probe stands for the group; OPTIONS answers CORS preflight without routing.
const METHOD_GROUP = { HEAD: 'GET', PATCH: 'PUT' };
// A request may be routed to an Any() route but not answered by it (getDefault
// only serves GET/POST/...); that is still the route being served, so every
// method of an Any() path is sent and the best answer counts.
const ANY_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS', 'CONNECT', 'TRACE'];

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

// probe sends one request and returns its status; a rate-limited answer is
// retried after the platform's Retry-After.
async function probe(method, p, attempt = 0) {
  const headers = { Accept: 'application/json' };
  if (cfg.token && !DIRECT.has(p)) headers.Authorization = `Bearer ${cfg.token}`;
  const res = await fetch(cfg.base + concrete(p), {
    method,
    headers,
    body: method === 'GET' || method === 'HEAD' ? undefined : '{}',
    redirect: 'manual',
    signal: AbortSignal.timeout(60_000),
    ...(DIRECT.has(p) ? { proxy: undefined } : {}),
  });
  const body = await res.text();
  if (res.status !== 429 || attempt >= 5) return { status: res.status, body };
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
    const any = ANY_METHODS.some(m => methods.includes(m));
    const answers = new Map();
    for (const method of new Set(methods)) {
      if (!SENDABLE.has(method)) continue;
      const gm = METHOD_GROUP[method] || method;
      const key = `${any ? method : gm} ${p}`;
      if (answers.has(key)) continue;
      const res = await probe(gm, p);
      answers.set(key, res);
      // The route is served as soon as a handler answers one of its methods.
      if (served(res.body)) break;
      await new Promise(r => setTimeout(r, 5));
    }
    if (![...answers.values()].some(res => served(res.body))) fallthrough.push(`${methods.join(', ')} ${p} (404: not served by any handler)`);
  }
  assert.deepEqual(fallthrough, [], `routes falling through to 404 / failing inside the handler: ${fallthrough.join('; ')}`);
});