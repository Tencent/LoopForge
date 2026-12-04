import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const workflow = readFileSync(new URL('../../.github/workflows/platform.yml', import.meta.url), 'utf8');

test('route reachability probes cannot inflate the 85% behavioral route coverage gate', () => {
  const suiteStart = workflow.indexOf('node --test --test-concurrency=1 --test-reporter=spec "${api_specs[@]}"');
  const excludeProbe = workflow.indexOf('! -name "95-route-probes.test.mjs"');
  const coverageGate = workflow.indexOf('node e2e/coverage/route-coverage.mjs --routes');
  const independentProbe = workflow.indexOf('node --test --test-concurrency=1 --test-reporter=spec e2e/api/95-route-probes.test.mjs');
  assert.ok(suiteStart > 0, 'behavioral API suite must be selected explicitly');
  assert.ok(excludeProbe > 0 && excludeProbe < suiteStart, 'route probes must be excluded from hit accounting');
  assert.ok(suiteStart < coverageGate && coverageGate < independentProbe, 'coverage must be gated before handler reachability probes run');
  assert.match(workflow, /route-coverage\.mjs[^\n]+--min 85/, 'the original 85% threshold must remain');
  assert.match(workflow, /node --test[^\n]+95-route-probes\.test\.mjs/, 'all-route handler probe remains a mandatory CI job step');
});
