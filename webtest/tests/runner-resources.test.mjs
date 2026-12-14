import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('resource inventory distinguishes queued work and releases a whole sampled sandbox only after confirmation', async t => {
  const app = await loadApp();
  t.after(app.close);
  const endpoint = '/api/runners/mine/resources';
  const { document, router } = app;
  router.get('/api/runners', [{id:'mine',name:'Own',ownerUserId:1,status:'online'}, {id:'other',name:'Shared',ownerUserId:2,status:'online'}]);
  router.get('/api/runners/default', {platformRunner:{name:'Platform',status:'online'}});
  router.post('/api/runners/bind-codes',{code:'BIND',expiresAt:'2099-01-01T00:00:00Z'});
  router.get(endpoint, {
    machine:{at:'2026-01-01T10:00:00Z',cores:4,workspaces:[
      {runId:'run-a',exists:true,containers:[{id:'a',name:'<img onerror=bad>',state:'running',memory:1024},{id:'b',name:'browser',state:'exited'}]},
      {runId:'run-b',busy:true,containers:[{id:'c',name:'busy',state:'running'}]},
      {runId:'run-c',exists:true,containers:[]},
    ]},
    runs:{'run-a':{revision:3,task:'queued',release:true,lastUsed:'2026-01-01T08:00:00Z'},'run-b':{task:'running'},'run-c':{failure:'limit'}},
    tasks:{queued:1,running:1},limit:8
  });
  router.post(endpoint,{outcome:'completed'});
  await app.evaluate('state.currentUser={id:1};refreshRunners()');
  const find=s=>document.querySelector(s);
  assert.equal(find('[data-resources="other"]'),null);
  find('[data-resources="mine"]').click();
  await settle(5);
  assert.match(find('#runnerResources').textContent,/1 \/ 8/);
  assert.equal(find('#runnerResources img'),null);
  assert.equal(find('[data-pick="run-b"]').disabled,true);
  find('[data-rc="select"]').click();
  assert.equal(find('[data-pick="run-a"]').checked,true);
  find('[data-rc="bulk"] [data-rc="release"]').click();
  await settle(3);
  const posts=()=>router.calls.filter(c=>c.method==='POST'&&c.path===endpoint);
  assert.equal(posts().length,0);
  find('#confirmOkBtn').click();
  await settle(6);
  assert.deepEqual(posts().map(c=>c.body),[{action:'release',runId:'run-a',revision:3,ids:['a','b'],confirm:''}]);
  find('[data-rc="workspaces"]').click();
  assert.match(find('#runnerResources').textContent,/归档超限/);
  find('[data-rc="close"]').click();
  assert.equal(find('#runnerResources').hidden,true);
});
