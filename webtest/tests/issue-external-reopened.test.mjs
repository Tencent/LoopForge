import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// Only a synced tracker item can be reopened in the tracker. A requirement
// created in LoopForge (source "local"/"json"/empty) keeps its own close, so
// it must not be read as "the external state changed, reopen it here".
test('a local requirement closed without a tracker is reopened locally, not mistaken for a stale tracker state', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    const local={id:'l1',projectId:'p1',kind:'requirement',source:'local',status:'closed',closeSource:'external',title:'本地需求',externalRef:null};
    const localEmpty={...local,id:'l2',externalRef:{}};
    const github={...local,id:'g1',source:'github',externalRef:{source:'github',externalState:'open'}};
    const githubClosed={...local,id:'g2',source:'github',externalRef:{source:'github',externalState:'closed'}};
    return {
      localReopened:issueExternalReopened(local),
      localEmptyReopened:issueExternalReopened(localEmpty),
      githubReopened:issueExternalReopened(github),
      githubClosedReopened:issueExternalReopened(githubClosed),
      localCanReopen:issueCanReopen(local),
      localBlocked:issueExecutionBlocked(local),
      githubReopenedHint:issueExecutionBlocked(github),
    };
  })()`);
  assert.equal(result.localReopened, false, 'a local requirement is not an externally reopened item');
  assert.equal(result.localEmptyReopened, false, 'an empty externalRef is not tracker state');
  assert.equal(result.githubReopened, true, 'a tracker item whose state is no longer closed was reopened');
  assert.equal(result.githubClosedReopened, false);
  assert.equal(result.localCanReopen, false, 'a closed local requirement is not offered the tracker reopen');
  assert.match(result.localBlocked, /重新打开/, 'the hint tells the user to reopen it on the platform');
  assert.match(result.githubReopenedHint, /平台/, 'the tracker item points at the platform, which stays closed');
});
