// cleanup.mjs --project may only archive or deactivate suite-owned fixtures.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { suiteOwned } from '../lib/env.mjs';

test('only e2e-auto and e2e-auto-* count as suite-owned', () => {
  for (const id of ['e2e-auto', 'e2e-auto-domain', 'e2e-auto-user-1-x']) assert.equal(suiteOwned(id), true, id);
  for (const id of ['welcome', 'payments', 'e2e-autopilot', 'my-e2e-auto', '', undefined]) assert.equal(suiteOwned(id), false, String(id));
});
