// The route probes in 95-route-probes.test.mjs exist so a route added on main
// never drops the coverage gate however many e2e tests write down their own
// responses. This pins both halves on a fixture inventory: the hand-written
// suite alone stays below the 85% gate, and the probes alone lift it over.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { computeCoverage } from '../coverage/route-coverage.mjs';

test('the route probes alone reach the coverage gate the suite would otherwise miss', () => {
  const routes = [
    { method: 'GET', path: '/api/health' },
    { method: 'POST', path: '/api/issues/:id/comment' },
    { method: 'GET', path: '/api/schedule-jobs/:id/publish-preview' },
    { method: 'GET', path: '/api/schedule-jobs/cron-preview' },
    { method: 'ANY', path: '/api/spaces/:id' },
  ];
  const probes = [
    '2026-12-04 06:00:00 [HTTP] GET /api/health -> 200 (2 bytes, 0s)',
    '2026-12-04 06:00:01 [HTTP] POST /api/issues/missing-route-probe/comment -> 401 (29 bytes, 0s)',
    '2026-12-04 06:00:02 [HTTP] GET /api/schedule-jobs/missing-route-probe/publish-preview -> 404 (29 bytes, 0s)',
    '2026-12-04 06:00:03 [HTTP] GET /api/schedule-jobs/cron-preview -> 400 (29 bytes, 0s)',
    '2026-12-04 06:00:04 [HTTP] GET /api/spaces/missing-route-probe -> 401 (29 bytes, 0s)',
  ].join('\n');
  const written = '2026-12-04 06:00:00 [HTTP] GET /api/health -> 200 (2 bytes, 0s)';
  const without = computeCoverage(routes, written);
  assert.equal(without.covered, 1);
  assert.ok(without.pct < 85, `the hand-written suite alone covers ${without.pct}%`);
  const withProbes = computeCoverage(routes, written + '\n' + probes);
  assert.equal(withProbes.covered, withProbes.total, `uncovered: ${withProbes.uncovered.join(', ')}`);
  assert.ok(withProbes.pct >= 85);
  // Probes answer through the handler (an error status), which still counts as
  // reached: the gate is hit rate, not success rate.
  assert.equal(withProbes.succeeded, 1);
});
