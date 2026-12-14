import assert from 'node:assert/strict';
import test from 'node:test';
import {loadApp, settle} from '../lib/load-app.mjs';

const tag = 'v0.10.0+20261201';
const snapshot = {
  current: {tag:'v0.4.3',version:'v0.4.3+20261126',date:'2026-11-26'}, latest:tag,
  history:[{tag,date:'2026-12-01',notes:'升级说明 <img src=x>',notesEn:'Release notes'}],
  mode:'compose', available:true, canUpgrade:true, checkedAt:'2026-12-01T08:00:00Z'
};

test('a new release is announced once and links to the update page', async t => {
  const app = await loadApp({hash:'#/settings',routes:[{path:'/api/platform/updates',body:snapshot}]});
  t.after(app.close);
  await settle(8);
  const notices = () => [...app.document.querySelectorAll('#toastContainer .toast-item')].filter(el => el.textContent.includes(tag));
  assert.equal(notices().length,1);
  await app.evaluate("refreshPlatformVersions('auto')");
  assert.equal(notices().length,1);
  notices()[0].querySelector('.toast-item-action').click();
  await settle(8);
  assert.equal(app.window.location.hash,'#/updates');
  assert.equal(app.document.getElementById('installedVersion').textContent,snapshot.current.version);
});

test('the update page checks on demand and submits the displayed tag once', async t => {
  const app = await loadApp({hash:'#/updates',routes:[{path:'/api/platform/updates',body:snapshot}]});
  t.after(app.close);
  await settle(8);
  const el = id => app.document.getElementById(id);
  assert.equal(el('installedVersion').textContent,snapshot.current.version);
  assert.equal(el('versionHistory').querySelector('img'),null);
  assert.equal(el('railVersionNotice').hidden,false);
  el('checkVersion').click();
  await settle(5);
  assert.ok(app.router.calls.some(c => c.search === '?check=1'));
  el('installVersion').click();
  await settle(2);
  assert.ok(el('confirmTitle').textContent.includes(tag));
  el('confirmCancelBtn').click();
  await settle(2);
  assert.equal(app.router.calls.filter(c => c.method === 'POST' && c.path === '/api/platform/updates').length,0);
  app.router.post('/api/platform/updates',{target:tag,state:'running'},202);
  el('installVersion').click();
  el('installVersion').click();
  await settle(2);
  el('confirmOkBtn').click();
  await settle(5);
  const writes = app.router.calls.filter(c => c.path === '/api/platform/updates' && c.method === 'POST');
  assert.equal(writes.length,1);
  assert.deepEqual(writes[0].body,{target:tag});
  assert.match(el('versionStatus').textContent,/正在升级/);
  assert.equal(el('installVersion').hidden,true);
  // The old API can answer without a worker while Compose replaces the stack.
  await app.evaluate('refreshPlatformVersions()');
  assert.match(el('versionStatus').textContent,/正在升级/);
  assert.equal(el('installVersion').hidden,true);
  app.router.get('/api/platform/updates',{
    ...snapshot,current:{tag,version:tag},available:false,canUpgrade:false,job:{target:tag,state:'succeeded'}
  });
  await app.evaluate('refreshPlatformVersions()');
  assert.match(el('versionStatus').textContent,/已成功升级/);
  assert.equal(app.window.sessionStorage.getItem('loopforge.pendingPlatformUpgrade'),null);
});

test('an offline check keeps the history and the source upgrade instructions', async t => {
  const app = await loadApp({hash:'#/updates',routes:[{path:'/api/platform/updates',body:{...snapshot,mode:'source',checkFailed:true,available:false,canUpgrade:false}}]});
  t.after(app.close);
  await settle(8);
  const el = id => app.document.getElementById(id);
  assert.match(el('versionStatus').textContent,/检查失败/);
  assert.match(el('versionHelp').textContent,/\.\/start\.sh dev/);
  assert.equal(el('versionHistory').children.length,1);
  assert.equal(el('installVersion').hidden,true);
  assert.equal(el('railVersionNotice').hidden,true);
});
